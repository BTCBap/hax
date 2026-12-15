package backend

import (
	"bufio"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/logsafe"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
	"golang.org/x/net/proxy"
)

// debugEnabled is set once at startup based on DEBUG env var
var debugEnabled = len(os.Getenv("DEBUG")) > 0

// debugLog logs only when DEBUG env var is set
func debugLog(format string, args ...interface{}) {
	if debugEnabled {
		log.Print(logsafe.Redact(fmt.Sprintf(format, args...)))
	}
}

// isHexTxID reports whether s is a 64-character hexadecimal transaction id.
func isHexTxID(s string) bool {
	if len(s) != 64 {
		return false
	}
	for _, c := range s {
		isHexChar := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHexChar {
			return false
		}
	}
	return true
}

// ScripthashNotification is sent when a subscribed scripthash's history changes
type ScripthashNotification struct {
	Scripthash string
	Status     string // Status hash of the address history
}

// HeaderNotification is sent when a new block is found
type HeaderNotification struct {
	Height int64
	Hex    string
}

// electrumResponse is used to pass both result and error from readLoop to request
type electrumResponse struct {
	Result json.RawMessage
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	Err error // transport failure (connection lost before a reply)
}

// ErrConnectionLost is returned to requests in flight when the server
// connection drops.
var ErrConnectionLost = errors.New("connection to server lost")

// defaultIdleTimeout is how long the reader waits in silence before it
// pings the server to check the connection is still alive.
const defaultIdleTimeout = 60 * time.Second

// ElectrumBackend implements BitcoinBackend using the Electrum protocol
type ElectrumBackend struct {
	config    *BackendConfig
	conn      net.Conn
	reader    *bufio.Reader
	connected bool
	mu        sync.RWMutex
	requestID uint64

	// Server info captured during handshake
	serverSoftware  string
	protocolVersion string
	certFingerprint string

	// Subscription support
	scripthashChan   chan ScripthashNotification
	headerChan       chan HeaderNotification
	pendingResponses map[uint64]chan electrumResponse
	pendingMu        sync.Mutex
	readerDone       chan struct{}
	subscriptions    map[string]bool // scripthash -> subscribed
	subMu            sync.RWMutex

	// Resilience: subscriptions are per connection, so they are replayed
	// after a reconnect, and changes missed while offline are reported.
	subStatus         map[string]string // scripthash -> last known status
	headersSubscribed bool
	lastTip           int64
	hadSession        bool // a previous connection existed (reconnects replay subscriptions)

	drops       chan error // unexpected connection loss, see Drops
	pinging     atomic.Bool
	idleTimeout time.Duration

	// Immutable data from this backend's server: raw transaction hex by
	// txid and settled block header timestamps by height. The cache lives
	// on the backend instance, which is bound to one server and network.
	cacheMu         sync.Mutex
	txHexCache      map[string]string
	headerTimeCache map[int64]int64
}

const (
	maxTxCacheEntries     = 20000
	maxHeaderCacheEntries = 20000
	settledHeaderDepth    = 6
)

// NewElectrumBackend creates a new Electrum backend
func NewElectrumBackend(config *BackendConfig) (*ElectrumBackend, error) {
	if config.Type != BackendTypeElectrum {
		return nil, fmt.Errorf("invalid backend type for ElectrumBackend: %s", config.Type)
	}

	if config.Electrum == nil {
		return nil, fmt.Errorf("electrum configuration is required")
	}

	return &ElectrumBackend{
		config:           config,
		connected:        false,
		scripthashChan:   make(chan ScripthashNotification, 100),
		headerChan:       make(chan HeaderNotification, 10),
		pendingResponses: make(map[uint64]chan electrumResponse),
		subscriptions:    make(map[string]bool),
		subStatus:        make(map[string]string),
		drops:            make(chan error, 1),
		txHexCache:       make(map[string]string),
		headerTimeCache:  make(map[int64]int64),
	}, nil
}

// Drops reports unexpected connection losses (not Disconnect calls), so
// the sync loop can show the outage and reconnect right away.
func (b *ElectrumBackend) Drops() <-chan error {
	return b.drops
}

// ScripthashNotifications returns the channel for scripthash notifications
func (b *ElectrumBackend) ScripthashNotifications() <-chan ScripthashNotification {
	return b.scripthashChan
}

// HeaderNotifications returns the channel for header notifications
func (b *ElectrumBackend) HeaderNotifications() <-chan HeaderNotification {
	return b.headerChan
}

// checkElectrumTransport refuses plain TCP to hosts that are not on the
// local network or behind Tor.
func checkElectrumTransport(host string, useSSL bool) error {
	if useSSL || HostIsPrivate(host) || HostIsOnion(host) {
		return nil
	}
	return fmt.Errorf("plain TCP to public host %s requires SSL", host)
}

// Connect establishes connection to the Electrum server
func (b *ElectrumBackend) Connect() error {
	b.mu.Lock()

	if b.connected {
		b.mu.Unlock()
		return nil
	}

	// Bridge Tor → proxy settings (UI sets UseTor but Connect checks UseProxy)
	if b.config.Electrum.UseTor && !b.config.Electrum.UseProxy {
		b.config.Electrum.UseProxy = true
		b.config.Electrum.ProxyHost = "127.0.0.1"
		port, _ := strconv.Atoi(b.config.Electrum.TorSOCKS5Port)
		if port == 0 {
			port = 9050
		}
		b.config.Electrum.ProxyPort = port
	}

	addr := net.JoinHostPort(b.config.Electrum.Host, strconv.Itoa(b.config.Electrum.Port))

	// Plain TCP exposes every query and response to the network. It is
	// allowed for local-network and Tor onion servers; public hosts need TLS.
	if err := checkElectrumTransport(b.config.Electrum.Host, b.config.Electrum.UseSSL); err != nil {
		b.mu.Unlock()
		return err
	}

	var conn net.Conn
	var err error

	// Set connection timeout
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
	}

	// Use SOCKS5 proxy if configured (for Tor)
	if b.config.Electrum.UseProxy {
		proxyAddr := net.JoinHostPort(b.config.Electrum.ProxyHost, strconv.Itoa(b.config.Electrum.ProxyPort))
		socksDialer, err := proxy.SOCKS5("tcp", proxyAddr, nil, dialer)
		if err != nil {
			b.mu.Unlock()
			return fmt.Errorf("failed to create SOCKS5 proxy on %s: %w", proxyAddr, err)
		}

		conn, err = socksDialer.Dial("tcp", addr)
		if err != nil {
			b.mu.Unlock()
			return fmt.Errorf("failed to connect via proxy: %w", err)
		}

		// Wrap with TLS if using SSL
		if b.config.Electrum.UseSSL {
			tlsConn := tls.Client(conn, &tls.Config{
				ServerName:       b.config.Electrum.Host,
				MinVersion:       tls.VersionTLS12,
				VerifyConnection: verifyConnection(addr),
			})
			if err := tlsConn.Handshake(); err != nil {
				_ = conn.Close()
				b.mu.Unlock()
				return fmt.Errorf("TLS handshake failed: %w", err)
			}
			b.captureCertFingerprint(tlsConn)
			conn = tlsConn
		}
	} else if b.config.Electrum.UseSSL {
		// Direct TLS connection
		tlsConfig := &tls.Config{
			ServerName:       b.config.Electrum.Host,
			MinVersion:       tls.VersionTLS12,
			VerifyConnection: verifyConnection(addr),
		}
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
		if err != nil {
			b.mu.Unlock()
			return fmt.Errorf("failed to connect with TLS: %w", err)
		}
		if tlsConn, ok := conn.(*tls.Conn); ok {
			b.captureCertFingerprint(tlsConn)
		}
	} else {
		// Plain TCP connection
		conn, err = dialer.Dial("tcp", addr)
		if err != nil {
			b.mu.Unlock()
			return fmt.Errorf("failed to connect: %w", err)
		}
	}

	// Store connection and mark as connected
	b.conn = conn
	b.reader = bufio.NewReader(conn)
	b.connected = true
	b.readerDone = make(chan struct{})
	b.mu.Unlock()

	// Start background reader for subscriptions
	go b.readLoop()

	// Perform protocol handshake (outside lock - it uses its own read/write)
	if err := b.handshake(); err != nil {
		b.mu.Lock()
		if b.conn != nil {
			_ = b.conn.Close()
		}
		b.conn = nil
		b.reader = nil
		b.connected = false
		if b.readerDone != nil {
			close(b.readerDone)
		}
		b.mu.Unlock()
		return fmt.Errorf("handshake failed: %w", err)
	}

	b.mu.Lock()
	replay := b.hadSession
	b.hadSession = true
	b.mu.Unlock()
	if replay {
		go b.resubscribe()
	}

	return nil
}

// resubscribe replays header and address subscriptions on a fresh
// connection and reports anything that changed while we were offline.
func (b *ElectrumBackend) resubscribe() {
	b.subMu.RLock()
	// Headers are always replayed: the UI listens for blocks whenever a
	// wallet is open, even if the first subscribe failed while offline.
	headers := true
	hashes := make([]string, 0, len(b.subscriptions))
	for sh := range b.subscriptions {
		hashes = append(hashes, sh)
	}
	b.subMu.RUnlock()

	if headers {
		if res, err := b.request("blockchain.headers.subscribe", []interface{}{}); err == nil {
			var h struct {
				Height int64  `json:"height"`
				Hex    string `json:"hex"`
			}
			if json.Unmarshal(res, &h) == nil {
				b.subMu.Lock()
				// Only report blocks we missed, not the first tip we learn.
				newer := b.lastTip > 0 && h.Height > b.lastTip
				if h.Height > b.lastTip {
					b.lastTip = h.Height
				}
				b.headersSubscribed = true
				b.subMu.Unlock()
				if newer {
					select {
					case b.headerChan <- HeaderNotification{Height: h.Height, Hex: h.Hex}:
					default:
					}
				}
			}
		} else {
			return // dropped again; the next reconnect retries
		}
	}

	for _, sh := range hashes {
		res, err := b.request("blockchain.scripthash.subscribe", []interface{}{sh})
		if err != nil {
			return
		}
		var status *string
		if json.Unmarshal(res, &status) != nil {
			continue
		}
		s := ""
		if status != nil {
			s = *status
		}
		if b.recordStatus(sh, s) {
			select {
			case b.scripthashChan <- ScripthashNotification{Scripthash: sh, Status: s}:
			default:
			}
		}
	}
}

// recordStatus stores an address status and reports whether it changed
// from a previously known value.
func (b *ElectrumBackend) recordStatus(scripthash, status string) (changed bool) {
	b.subMu.Lock()
	defer b.subMu.Unlock()
	if b.subStatus == nil {
		b.subStatus = make(map[string]string)
	}
	old, known := b.subStatus[scripthash]
	b.subStatus[scripthash] = status
	return known && old != status
}

// markBroken closes a connection that stopped working. The reader then
// exits and reports the drop; the next request reconnects.
func (b *ElectrumBackend) markBroken(conn net.Conn) {
	_ = conn.Close()
	b.mu.Lock()
	if b.conn == conn {
		b.connected = false
	}
	b.mu.Unlock()
}

// handleDrop cleans up after the connection owned by a reader ends. If it
// ended unexpectedly, requests in flight fail now (instead of waiting for
// their timeout) and the loss is reported on Drops.
func (b *ElectrumBackend) handleDrop(conn net.Conn, err error) {
	b.mu.Lock()
	if b.conn != conn {
		// A newer connection replaced ours; leave it alone.
		b.mu.Unlock()
		return
	}
	if conn != nil {
		_ = conn.Close()
	}
	b.conn = nil
	b.reader = nil
	b.connected = false
	b.mu.Unlock()

	b.pendingMu.Lock()
	for id, ch := range b.pendingResponses {
		select {
		case ch <- electrumResponse{Err: ErrConnectionLost}:
		default:
		}
		delete(b.pendingResponses, id)
	}
	b.pendingMu.Unlock()

	if err != nil {
		debugLog("[ELECTRUM] connection lost: %v", err)
		select {
		case b.drops <- fmt.Errorf("%w: %v", ErrConnectionLost, err):
		default:
		}
	}
}

// maxElectrumLineSize bounds one JSON-RPC line. A server that sends a
// longer line (or dribbles bytes to grow a partial line) is disconnected
// instead of exhausting memory.
const maxElectrumLineSize = 1 << 20

// maxPlausibleBlockHeight bounds heights from untrusted header notifications.
const maxPlausibleBlockHeight = 10_000_000

// isHex reports whether s is non-empty lowercase or uppercase hex.
func isHex(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// readLoop runs in background reading all server messages. It owns the
// connection that was current when it started. After a quiet period it
// pings the server; a failed ping closes the connection, which ends the
// loop and reports the drop.
func (b *ElectrumBackend) readLoop() {
	b.mu.RLock()
	conn, reader, done := b.conn, b.reader, b.readerDone
	idle := b.idleTimeout
	b.mu.RUnlock()
	if idle <= 0 {
		idle = defaultIdleTimeout
	}

	var dropErr error
	defer func() {
		if r := recover(); r != nil {
			debugLog("[ELECTRUM] readLoop panic recovered: %v", r)
			dropErr = fmt.Errorf("reader panic: %v", r)
		}
		select {
		case <-done:
			dropErr = nil // Disconnect() was called; not a drop
		default:
		}
		b.handleDrop(conn, dropErr)
	}()

	if conn == nil || reader == nil {
		return
	}

	var partial []byte
	for {
		_ = conn.SetReadDeadline(time.Now().Add(idle))

		frag, err := reader.ReadSlice('\n')
		if err != nil {
			select {
			case <-done:
				return
			default:
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				// Quiet, not necessarily dead: keep what we have and ping.
				if len(partial)+len(frag) > maxElectrumLineSize {
					dropErr = fmt.Errorf("server response exceeds %d bytes", maxElectrumLineSize)
					return
				}
				partial = append(partial, frag...)
				if b.pinging.CompareAndSwap(false, true) {
					go func() {
						defer b.pinging.Store(false)
						_, _ = b.request("server.ping", []interface{}{})
					}()
				}
				continue
			}
			if errors.Is(err, bufio.ErrBufferFull) {
				if len(partial)+len(frag) > maxElectrumLineSize {
					dropErr = fmt.Errorf("server response exceeds %d bytes", maxElectrumLineSize)
					return
				}
				partial = append(partial, frag...)
				continue
			}
			dropErr = err
			return
		}
		if len(partial)+len(frag) > maxElectrumLineSize {
			dropErr = fmt.Errorf("server response exceeds %d bytes", maxElectrumLineSize)
			return
		}
		line := frag
		if len(partial) > 0 {
			line = append(partial, frag...)
			partial = nil
		}

		var msg struct {
			JSONRPC string          `json:"jsonrpc"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
			Result  json.RawMessage `json:"result"`
			Error   *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
			ID *uint64 `json:"id"`
		}

		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}

		if msg.ID == nil {
			b.handleNotification(msg.Method, msg.Params)
		} else {
			b.pendingMu.Lock()
			if ch, ok := b.pendingResponses[*msg.ID]; ok {
				ch <- electrumResponse{
					Result: msg.Result,
					Error:  msg.Error,
				}
				delete(b.pendingResponses, *msg.ID)
			}
			b.pendingMu.Unlock()
		}
	}
}

// handleNotification processes incoming subscription notifications
func (b *ElectrumBackend) handleNotification(method string, params json.RawMessage) {
	switch method {
	case "blockchain.scripthash.subscribe":
		// Params: [scripthash, status]
		var p []interface{}
		if err := json.Unmarshal(params, &p); err != nil || len(p) != 2 {
			return
		}
		scripthash, _ := p[0].(string)
		status, _ := p[1].(string)
		if len(scripthash) != 64 || !isHex(scripthash) || len(status) > 128 {
			debugLog("[ELECTRUM] Invalid scripthash notification, skipping")
			return
		}
		debugLog("[ELECTRUM] Scripthash notification: %s", scripthash[:16])
		b.recordStatus(scripthash, status)
		select {
		case b.scripthashChan <- ScripthashNotification{Scripthash: scripthash, Status: status}:
			debugLog("[ELECTRUM] Sent scripthash notification to channel")
		default:
			debugLog("[ELECTRUM] Channel full, dropped scripthash notification")
		}

	case "blockchain.headers.subscribe":
		// Params: [{"height": N, "hex": "..."}]
		var p []struct {
			Height int64  `json:"height"`
			Hex    string `json:"hex"`
		}
		if err := json.Unmarshal(params, &p); err != nil || len(p) != 1 {
			return
		}
		if p[0].Height <= 0 || p[0].Height > maxPlausibleBlockHeight ||
			(p[0].Hex != "" && (len(p[0].Hex) != 160 || !isHex(p[0].Hex))) {
			debugLog("[ELECTRUM] Invalid header notification, skipping")
			return
		}
		debugLog("[ELECTRUM] Header notification: block %d", p[0].Height)
		b.subMu.Lock()
		if p[0].Height > b.lastTip {
			b.lastTip = p[0].Height
		}
		b.subMu.Unlock()
		select {
		case b.headerChan <- HeaderNotification{Height: p[0].Height, Hex: p[0].Hex}:
			debugLog("[ELECTRUM] Sent header notification to channel")
		default:
			debugLog("[ELECTRUM] Channel full, dropped header notification")
		}
	}
}

// Disconnect closes the connection to the Electrum server
func (b *ElectrumBackend) Disconnect() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	// Signal reader to stop
	if b.readerDone != nil {
		select {
		case <-b.readerDone:
			// Already closed
		default:
			close(b.readerDone)
		}
	}

	return b.disconnectLocked()
}

// disconnectLocked closes the connection when the lock is already held
func (b *ElectrumBackend) disconnectLocked() error {
	if !b.connected {
		return nil
	}

	if b.conn != nil {
		_ = b.conn.Close()
		b.conn = nil
		b.reader = nil
	}

	b.connected = false
	return nil
}

// IsConnected returns the connection status
func (b *ElectrumBackend) IsConnected() bool {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.connected
}

// TestConnection verifies the Electrum server is responsive
func (b *ElectrumBackend) TestConnection() error {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return err
		}
	}

	// Send server.ping request
	_, err := b.request("server.ping", []interface{}{})
	return err
}

// Type returns the backend type
func (b *ElectrumBackend) Type() BackendType {
	return BackendTypeElectrum
}

// handshake performs the Electrum protocol handshake
func (b *ElectrumBackend) handshake() error {
	// server.version "client_name" "protocol_version"
	result, err := b.request("server.version", []interface{}{"hax-wallet", "1.4"})
	if err != nil {
		return fmt.Errorf("version handshake failed: %w", err)
	}

	// Result should be ["server_software", "protocol_version"]
	var version []string
	if err := json.Unmarshal(result, &version); err != nil {
		return fmt.Errorf("failed to parse version response: %w", err)
	}

	if len(version) >= 2 {
		b.mu.Lock()
		b.serverSoftware = version[0]
		b.protocolVersion = version[1]
		b.mu.Unlock()
	}

	return nil
}

// captureCertFingerprint extracts the SHA256 fingerprint of the server's TLS certificate
func (b *ElectrumBackend) captureCertFingerprint(conn *tls.Conn) {
	state := conn.ConnectionState()
	if len(state.PeerCertificates) > 0 {
		hash := sha256.Sum256(state.PeerCertificates[0].Raw)
		// Format as colon-separated hex pairs
		parts := make([]string, len(hash))
		for i, v := range hash {
			parts[i] = fmt.Sprintf("%02X", v)
		}
		b.certFingerprint = strings.Join(parts, ":")
	}
}

// Endpoint returns the configured Electrum server host and port.
func (b *ElectrumBackend) Endpoint() (string, int) {
	if b.config == nil || b.config.Electrum == nil {
		return "", 0
	}
	return b.config.Electrum.Host, b.config.Electrum.Port
}

// ServerInfo returns the server software and protocol version from the handshake
func (b *ElectrumBackend) ServerInfo() (software, protocol string) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.serverSoftware, b.protocolVersion
}

// CertFingerprint returns the SHA256 fingerprint of the server's TLS certificate
func (b *ElectrumBackend) CertFingerprint() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.certFingerprint
}

// request sends a JSON-RPC request to the Electrum server and waits for response
func (b *ElectrumBackend) request(method string, params []interface{}) (json.RawMessage, error) {
	b.mu.Lock()
	if b.conn == nil || !b.connected {
		b.mu.Unlock()
		// Try to reconnect
		if err := b.Connect(); err != nil {
			return nil, fmt.Errorf("not connected and reconnect failed: %w", err)
		}
		b.mu.Lock()
	}

	id := b.requestID
	b.requestID++
	conn := b.conn
	b.mu.Unlock()

	// Create response channel
	respChan := make(chan electrumResponse, 1)

	// Register pending response
	b.pendingMu.Lock()
	b.pendingResponses[id] = respChan
	b.pendingMu.Unlock()

	// Clean up on return
	defer func() {
		b.pendingMu.Lock()
		delete(b.pendingResponses, id)
		b.pendingMu.Unlock()
	}()

	req := map[string]interface{}{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
		"id":      id,
	}

	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Set write deadline
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))

	// Send request (newline-delimited JSON)
	_, err = conn.Write(append(data, '\n'))
	if err != nil {
		// Closing the connection ends the reader, which reports the drop
		// and lets the next request reconnect.
		b.markBroken(conn)
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	// Wait for response with timeout
	select {
	case resp := <-respChan:
		if resp.Err != nil {
			return nil, resp.Err
		}
		if resp.Error != nil {
			return nil, fmt.Errorf("electrum error [%d]: %s", resp.Error.Code, resp.Error.Message)
		}
		return resp.Result, nil
	case <-time.After(30 * time.Second):
		// A server that stops answering is treated as gone: close the
		// connection so the drop is reported and the next request reconnects.
		b.markBroken(conn)
		return nil, fmt.Errorf("request timeout - connection may be stale")
	}
}

// SubscribeHeaders subscribes to new block headers
// Returns the current tip on first call, subsequent updates come via HeaderNotifications()
func (b *ElectrumBackend) SubscribeHeaders() (int64, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return 0, err
		}
	}

	result, err := b.request("blockchain.headers.subscribe", []interface{}{})
	if err != nil {
		return 0, err
	}

	var header struct {
		Height int64  `json:"height"`
		Hex    string `json:"hex"`
	}

	if err := json.Unmarshal(result, &header); err != nil {
		return 0, fmt.Errorf("failed to parse header: %w", err)
	}

	b.subMu.Lock()
	b.headersSubscribed = true
	if header.Height > b.lastTip {
		b.lastTip = header.Height
	}
	b.subMu.Unlock()

	return header.Height, nil
}

// SubscribeAddress subscribes to an address for transaction notifications
// Returns the current status hash (or null if no history)
func (b *ElectrumBackend) SubscribeAddress(address string) (string, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return "", err
		}
	}

	scriptHash, err := b.addressToScriptHash(address)
	if err != nil {
		return "", err
	}

	// Track subscription
	b.subMu.Lock()
	b.subscriptions[scriptHash] = true
	b.subMu.Unlock()

	result, err := b.request("blockchain.scripthash.subscribe", []interface{}{scriptHash})
	if err != nil {
		return "", err
	}

	// Result is the status hash (or null if no history)
	var status *string
	if err := json.Unmarshal(result, &status); err != nil {
		return "", fmt.Errorf("failed to parse status: %w", err)
	}

	if status == nil {
		b.recordStatus(scriptHash, "")
		return "", nil // No transaction history
	}
	b.recordStatus(scriptHash, *status)
	return *status, nil
}

// GetAddressHistory returns whether an address has any transaction history
// This is used to determine if an address has been "used"
func (b *ElectrumBackend) GetAddressHistory(address string) (bool, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return false, err
		}
	}

	scriptHash, err := b.addressToScriptHash(address)
	if err != nil {
		return false, err
	}

	result, err := b.request("blockchain.scripthash.get_history", []interface{}{scriptHash})
	if err != nil {
		return false, err
	}

	var history []interface{}
	if err := json.Unmarshal(result, &history); err != nil {
		return false, fmt.Errorf("failed to parse history: %w", err)
	}

	return len(history) > 0, nil
}

// ScripthashToAddress returns the address for a scripthash (for notification handling)
// Note: This requires maintaining a reverse mapping
func (b *ElectrumBackend) AddressToScripthash(address string) (string, error) {
	return b.addressToScriptHash(address)
}

// addressToScriptHash converts a Bitcoin address to Electrum script hash
// Electrum uses reversed SHA256 of the scriptPubKey
func (b *ElectrumBackend) addressToScriptHash(address string) (string, error) {
	// Determine network params
	var params *chaincfg.Params
	if b.config.Network == "testnet" {
		params = &chaincfg.TestNet3Params // btcutil uses TestNet3Params for testnet
	} else {
		params = &chaincfg.MainNetParams
	}

	// Decode the address
	addr, err := btcutil.DecodeAddress(address, params)
	if err != nil {
		return "", fmt.Errorf("failed to decode address: %w", err)
	}
	if !addr.IsForNet(params) {
		return "", fmt.Errorf("address %s is not valid for network %s", address, b.config.Network)
	}

	script, err := txscript.PayToAddrScript(addr)
	if err != nil {
		return "", fmt.Errorf("failed to create script: %w", err)
	}

	hash := sha256.Sum256(script)

	// Electrum uses reversed byte order
	reversed := make([]byte, 32)
	for i := 0; i < 32; i++ {
		reversed[i] = hash[31-i]
	}

	return hex.EncodeToString(reversed), nil
}

// Blockchain data methods

// GetAddressInfo retrieves information about an address
func (b *ElectrumBackend) GetAddressInfo(address string) (*api.AddressInfo, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return nil, err
		}
	}

	scriptHash, err := b.addressToScriptHash(address)
	if err != nil {
		return nil, err
	}

	// Get balance
	balanceResult, err := b.request("blockchain.scripthash.get_balance", []interface{}{scriptHash})
	if err != nil {
		return nil, fmt.Errorf("failed to get balance: %w", err)
	}

	var balance struct {
		Confirmed   int64 `json:"confirmed"`
		Unconfirmed int64 `json:"unconfirmed"`
	}
	if err := json.Unmarshal(balanceResult, &balance); err != nil {
		return nil, fmt.Errorf("failed to parse balance: %w", err)
	}

	// Get transaction history to count transactions
	historyResult, err := b.request("blockchain.scripthash.get_history", []interface{}{scriptHash})
	if err != nil {
		return nil, fmt.Errorf("failed to get history: %w", err)
	}

	var history []struct {
		TxHash string `json:"tx_hash"`
		Height int64  `json:"height"`
	}
	if err := json.Unmarshal(historyResult, &history); err != nil {
		return nil, fmt.Errorf("failed to parse history: %w", err)
	}

	// Build AddressInfo (simplified - Electrum doesn't provide exact funded/spent counts)
	info := &api.AddressInfo{
		Address: address,
		ChainStats: api.ChainStats{
			FundedTxoSum: api.Satoshi(balance.Confirmed),
			TxCount:      int64(len(history)),
		},
		MempoolStats: api.MempoolStats{
			FundedTxoSum: api.Satoshi(balance.Unconfirmed),
		},
	}

	// If there's any history, mark as having funded txos
	if len(history) > 0 {
		info.ChainStats.FundedTxoCount = 1
	}

	return info, nil
}

// GetAddressBalance returns the balance for an address in satoshis
func (b *ElectrumBackend) GetAddressBalance(address string) (api.Satoshi, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return 0, err
		}
	}

	scriptHash, err := b.addressToScriptHash(address)
	if err != nil {
		return 0, err
	}

	result, err := b.request("blockchain.scripthash.get_balance", []interface{}{scriptHash})
	if err != nil {
		return 0, err
	}

	var balance struct {
		Confirmed   int64 `json:"confirmed"`
		Unconfirmed int64 `json:"unconfirmed"`
	}

	if err := json.Unmarshal(result, &balance); err != nil {
		return 0, fmt.Errorf("failed to parse balance: %w", err)
	}

	return api.Satoshi(balance.Confirmed + balance.Unconfirmed), nil
}

// GetAddressUTXOs retrieves all unspent transaction outputs for an address
func (b *ElectrumBackend) GetAddressUTXOs(address string) ([]api.UTXO, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return nil, err
		}
	}

	scriptHash, err := b.addressToScriptHash(address)
	if err != nil {
		return nil, err
	}

	result, err := b.request("blockchain.scripthash.listunspent", []interface{}{scriptHash})
	if err != nil {
		return nil, err
	}

	var electrumUTXOs []struct {
		TxHash string `json:"tx_hash"`
		TxPos  uint32 `json:"tx_pos"`
		Value  int64  `json:"value"`
		Height int64  `json:"height"`
	}

	if err := json.Unmarshal(result, &electrumUTXOs); err != nil {
		return nil, fmt.Errorf("failed to parse UTXOs: %w", err)
	}

	// Convert to api.UTXO format
	utxos := make([]api.UTXO, len(electrumUTXOs))
	for i, u := range electrumUTXOs {
		if !isHexTxID(u.TxHash) {
			return nil, fmt.Errorf("server returned an invalid transaction id")
		}
		utxos[i] = api.UTXO{
			TxID:  u.TxHash,
			Vout:  u.TxPos,
			Value: api.Satoshi(u.Value),
			Status: api.Status{
				Confirmed:   u.Height > 0,
				BlockHeight: u.Height,
			},
		}
	}

	return utxos, nil
}

// GetAddressTransactions retrieves transaction history for an address
func (b *ElectrumBackend) GetAddressTransactions(address string) ([]api.Transaction, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return nil, err
		}
	}

	scriptHash, err := b.addressToScriptHash(address)
	if err != nil {
		return nil, err
	}

	// Get transaction history
	historyResult, err := b.request("blockchain.scripthash.get_history", []interface{}{scriptHash})
	if err != nil {
		return nil, err
	}

	var history []struct {
		TxHash string `json:"tx_hash"`
		Height int64  `json:"height"`
	}

	if err := json.Unmarshal(historyResult, &history); err != nil {
		return nil, fmt.Errorf("failed to parse history: %w", err)
	}

	// Fetch full transaction details for each
	transactions := make([]api.Transaction, 0, len(history))
	for _, h := range history {
		if !isHexTxID(h.TxHash) {
			continue
		}
		tx, err := b.GetTransaction(h.TxHash)
		if err != nil {
			// Skip transactions we can't fetch
			continue
		}

		// Set confirmation status from history response
		// Height <= 0 means unconfirmed (0 = mempool, -1 = unconfirmed with unconfirmed parents)
		tx.Status.Confirmed = h.Height > 0
		tx.Status.BlockHeight = h.Height

		// Get block timestamp if confirmed
		if h.Height > 0 {
			blockTime, err := b.getBlockTimestamp(h.Height)
			if err == nil {
				tx.Status.BlockTime = blockTime
			}
		}

		// Populate input values and calculate fee
		// This is done per-transaction to avoid slowing down initial load too much
		_ = b.populateInputValues(tx)

		transactions = append(transactions, *tx)
	}

	return transactions, nil
}

func (b *ElectrumBackend) cachedTxHex(txid string) (string, bool) {
	key := strings.ToLower(txid)
	b.cacheMu.Lock()
	defer b.cacheMu.Unlock()
	rawHex, ok := b.txHexCache[key]
	return rawHex, ok
}

func (b *ElectrumBackend) storeTxHex(txid, rawHex string) {
	key := strings.ToLower(txid)
	if key == "" || rawHex == "" {
		return
	}
	b.cacheMu.Lock()
	defer b.cacheMu.Unlock()
	if b.txHexCache == nil {
		b.txHexCache = make(map[string]string)
	}
	if _, exists := b.txHexCache[key]; !exists && len(b.txHexCache) >= maxTxCacheEntries {
		b.txHexCache = make(map[string]string)
	}
	b.txHexCache[key] = rawHex
}

// settledHeader reports whether height is at least 6 blocks below the
// current known tip, so its timestamp will not change in a reorg.
func (b *ElectrumBackend) settledHeader(height int64) bool {
	if height <= 0 {
		return false
	}
	b.subMu.RLock()
	tip := b.lastTip
	b.subMu.RUnlock()
	return tip > 0 && height+settledHeaderDepth <= tip
}

func (b *ElectrumBackend) cachedHeaderTime(height int64) (int64, bool) {
	b.cacheMu.Lock()
	defer b.cacheMu.Unlock()
	ts, ok := b.headerTimeCache[height]
	return ts, ok
}

func (b *ElectrumBackend) storeHeaderTime(height, timestamp int64) {
	if !b.settledHeader(height) {
		return
	}
	b.cacheMu.Lock()
	defer b.cacheMu.Unlock()
	if b.headerTimeCache == nil {
		b.headerTimeCache = make(map[int64]int64)
	}
	if _, exists := b.headerTimeCache[height]; !exists && len(b.headerTimeCache) >= maxHeaderCacheEntries {
		b.headerTimeCache = make(map[int64]int64)
	}
	b.headerTimeCache[height] = timestamp
}

// fetchRawTransaction returns the decoded transaction and its raw hex,
// reusing the cached raw hex for a txid when available.
func (b *ElectrumBackend) fetchRawTransaction(txid string) (*wire.MsgTx, string, error) {
	if rawHex, ok := b.cachedTxHex(txid); ok {
		if msgTx, err := decodeRawTx(txid, rawHex); err == nil {
			return msgTx, rawHex, nil
		}
	}
	result, err := b.request("blockchain.transaction.get", []interface{}{txid})
	if err != nil {
		return nil, "", err
	}
	var rawHex string
	if err := json.Unmarshal(result, &rawHex); err != nil {
		return nil, "", fmt.Errorf("failed to parse transaction hex: %w", err)
	}
	msgTx, err := decodeRawTx(txid, rawHex)
	if err != nil {
		return nil, "", err
	}
	b.storeTxHex(txid, rawHex)
	return msgTx, rawHex, nil
}

// getBlockTimestamp retrieves the timestamp for a block at given height
func (b *ElectrumBackend) getBlockTimestamp(height int64) (int64, error) {
	if ts, ok := b.cachedHeaderTime(height); ok {
		return ts, nil
	}

	// Get block header at height
	result, err := b.request("blockchain.block.header", []interface{}{height})
	if err != nil {
		return 0, err
	}

	var headerHex string
	if err := json.Unmarshal(result, &headerHex); err != nil {
		return 0, err
	}

	// Decode header hex
	headerBytes, err := hex.DecodeString(headerHex)
	if err != nil {
		return 0, err
	}

	// Bitcoin block header is 80 bytes:
	// - Version: 4 bytes (little-endian)
	// - Previous block hash: 32 bytes
	// - Merkle root: 32 bytes
	// - Timestamp: 4 bytes (little-endian) at offset 68
	// - Bits: 4 bytes
	// - Nonce: 4 bytes
	if len(headerBytes) < 80 {
		return 0, fmt.Errorf("invalid header length: %d", len(headerBytes))
	}

	// Extract timestamp (bytes 68-71, little-endian uint32)
	timestamp := int64(headerBytes[68]) |
		int64(headerBytes[69])<<8 |
		int64(headerBytes[70])<<16 |
		int64(headerBytes[71])<<24

	// Header time is server-supplied until the header chain is verified.
	// Reject values outside Bitcoin's plausible range (H3-25).
	const bitcoinGenesisTime = 1231006505 // 2009-01-03
	if timestamp < bitcoinGenesisTime || timestamp > time.Now().Add(2*time.Hour).Unix() {
		return 0, fmt.Errorf("implausible block timestamp %d", timestamp)
	}

	b.storeHeaderTime(height, timestamp)
	return timestamp, nil
}

// GetTransaction retrieves details of a specific transaction
func (b *ElectrumBackend) GetTransaction(txid string) (*api.Transaction, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return nil, err
		}
	}

	// Get raw transaction hex (mempool-electrs doesn't support verbose mode)
	msgTx, rawHex, err := b.fetchRawTransaction(txid)
	if err != nil {
		return nil, err
	}
	rawBytes, err := hex.DecodeString(rawHex)
	if err != nil {
		return nil, fmt.Errorf("failed to decode transaction hex: %w", err)
	}

	var params *chaincfg.Params
	if b.config.Network == "testnet" {
		params = &chaincfg.TestNet3Params
	} else {
		params = &chaincfg.MainNetParams
	}

	// Convert to api.Transaction format. The TxID is the locally computed
	// hash, never the string the server echoed back.
	tx := &api.Transaction{
		TxID:     msgTx.TxHash().String(),
		Version:  int(msgTx.Version),
		Locktime: int64(msgTx.LockTime),
		Size:     len(rawBytes),
		Weight:   msgTx.SerializeSizeStripped()*3 + len(rawBytes), // Approximate weight
		Status: api.Status{
			Confirmed: false, // Default to unconfirmed - GetAddressTransactions sets this correctly
		},
	}

	// Convert inputs
	tx.Vin = make([]api.Vin, len(msgTx.TxIn))
	for i, txIn := range msgTx.TxIn {
		// Convert witness to string slice
		var witness []string
		for _, w := range txIn.Witness {
			witness = append(witness, hex.EncodeToString(w))
		}

		tx.Vin[i] = api.Vin{
			TxID:      txIn.PreviousOutPoint.Hash.String(),
			Vout:      txIn.PreviousOutPoint.Index,
			Scriptsig: hex.EncodeToString(txIn.SignatureScript),
			Witness:   witness,
			Sequence:  txIn.Sequence,
		}
	}

	// Convert outputs
	tx.Vout = make([]api.Vout, len(msgTx.TxOut))
	for i, txOut := range msgTx.TxOut {
		// Try to extract address from scriptPubKey
		_, addresses, _, _ := txscript.ExtractPkScriptAddrs(txOut.PkScript, params)
		var address string
		if len(addresses) > 0 {
			address = addresses[0].String()
		}

		// Determine script type
		scriptClass := txscript.GetScriptClass(txOut.PkScript)

		tx.Vout[i] = api.Vout{
			ScriptpubkeyType:    scriptClass.String(),
			ScriptpubkeyAddress: address,
			Value:               api.Satoshi(txOut.Value),
		}
	}

	return tx, nil
}

// GetRawTransaction fetches and decodes a full transaction. The height
// hint is unused: Electrum servers index every transaction.
func (b *ElectrumBackend) GetRawTransaction(txid string, _ int64) (*wire.MsgTx, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return nil, err
		}
	}
	msgTx, _, err := b.fetchRawTransaction(txid)
	if err != nil {
		return nil, err
	}
	return msgTx, nil
}

// GetTransactionWithFee retrieves transaction details including fee calculation
// This fetches input values from previous transactions to calculate the fee
func (b *ElectrumBackend) GetTransactionWithFee(txid string) (*api.Transaction, error) {
	tx, err := b.GetTransaction(txid)
	if err != nil {
		return nil, err
	}

	// Populate input values and calculate fee
	if err := b.populateInputValues(tx); err != nil {
		// If we can't get input values, still return the tx but without fee
		return tx, nil
	}

	return tx, nil
}

// populateInputValues fetches previous transactions to get input values and calculates fee
func (b *ElectrumBackend) populateInputValues(tx *api.Transaction) error {
	if len(tx.Vin) == 0 {
		return nil
	}

	// Skip coinbase transactions (no fee)
	if tx.Vin[0].TxID == "0000000000000000000000000000000000000000000000000000000000000000" {
		return nil
	}

	var totalInput api.Satoshi
	var totalOutput api.Satoshi

	// Cache previously fetched transactions to avoid duplicate fetches
	txCache := make(map[string]*api.Transaction)

	// Fetch input values from previous transactions
	for i := range tx.Vin {
		vin := &tx.Vin[i]

		// Check cache first
		prevTx, ok := txCache[vin.TxID]
		if !ok {
			// Fetch the previous transaction
			var err error
			prevTx, err = b.GetTransaction(vin.TxID)
			if err != nil {
				// Can't get previous tx, skip this input
				continue
			}
			txCache[vin.TxID] = prevTx
		}

		// Get the output being spent
		if int(vin.Vout) < len(prevTx.Vout) {
			prevOut := &prevTx.Vout[vin.Vout]
			// Set the Prevout on the input
			vin.Prevout = &api.Vout{
				ScriptpubkeyType:    prevOut.ScriptpubkeyType,
				ScriptpubkeyAddress: prevOut.ScriptpubkeyAddress,
				Value:               prevOut.Value,
			}
			totalInput += prevOut.Value
		}
	}

	// Calculate total outputs
	for _, vout := range tx.Vout {
		totalOutput += vout.Value
	}

	// Fee = inputs - outputs
	if totalInput > 0 {
		tx.Fee = totalInput - totalOutput
	}

	return nil
}

// BroadcastTransaction broadcasts a raw transaction to the network
func (b *ElectrumBackend) BroadcastTransaction(rawTxHex string) (string, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return "", err
		}
	}

	result, err := b.request("blockchain.transaction.broadcast", []interface{}{rawTxHex})
	if err != nil {
		return "", err
	}

	var txid string
	if err := json.Unmarshal(result, &txid); err != nil {
		return "", fmt.Errorf("failed to parse txid: %w", err)
	}

	return verifyBroadcastTxID(rawTxHex, txid)
}

// GetFeeEstimates retrieves fee rate estimates via Electrum blockchain.estimatefee
// on the existing server connection (so Tor/SOCKS proxy settings apply).
// It never contacts third-party HTTP APIs such as mempool.space.
func (b *ElectrumBackend) GetFeeEstimates() (*api.FeeEstimates, error) {
	return b.fetchElectrumFeeEstimates()
}

// btcPerKBToSatPerVB converts an Electrum blockchain.estimatefee result (BTC/kB)
// to sat/vB. ok is false when the server reported no estimate (negative) or a
// non-positive rate — callers must not invent a fallback rate.
func btcPerKBToSatPerVB(btcPerKB float64) (satPerVB float64, ok bool) {
	if math.IsNaN(btcPerKB) || math.IsInf(btcPerKB, 0) || btcPerKB < 0 {
		return 0, false
	}
	satPerVB = btcPerKB * 100000 // BTC/kB * 1e8 / 1000
	if math.IsNaN(satPerVB) || math.IsInf(satPerVB, 0) || satPerVB <= 0 {
		return 0, false
	}
	// A hostile server can report an absurd rate. Treat anything above the
	// hard cap as unavailable instead of building a fee-draining transaction.
	if satPerVB > MaxFeeRateSatPerVB {
		return 0, false
	}
	// Floor extremely small positive estimates at the common min-relay rate.
	if satPerVB < 0.1 {
		satPerVB = 0.1
	}
	return satPerVB, true
}

// assembleFeeEstimates builds FeeEstimates from per-target sat/vB values.
// A false ok entry means that target is unavailable (left as 0).
// Returns an error when every target failed — never invents 1 sat/vB.
func assembleFeeEstimates(rates []float64, ok []bool) (*api.FeeEstimates, error) {
	if len(rates) != 5 || len(ok) != 5 {
		return nil, fmt.Errorf("fee estimates unavailable: invalid target count")
	}
	any := false
	for _, v := range ok {
		if v {
			any = true
			break
		}
	}
	if !any {
		return nil, fmt.Errorf("fee estimates unavailable")
	}
	out := &api.FeeEstimates{}
	if ok[0] {
		out.FastestFee = rates[0]
	}
	if ok[1] {
		out.HalfHourFee = rates[1]
	}
	if ok[2] {
		out.HourFee = rates[2]
	}
	if ok[3] {
		out.EconomyFee = rates[3]
	}
	if ok[4] {
		out.MinimumFee = rates[4]
	}
	return out, nil
}

// fetchElectrumFeeEstimates uses Electrum RPC blockchain.estimatefee over the
// existing connection (Tor/proxy aware). Failed targets are left unavailable
// rather than silently replaced with a hardcoded rate.
func (b *ElectrumBackend) fetchElectrumFeeEstimates() (*api.FeeEstimates, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return nil, err
		}
	}

	targets := []int{1, 3, 6, 144, 504}
	rates := make([]float64, len(targets))
	ok := make([]bool, len(targets))

	for i, target := range targets {
		result, err := b.request("blockchain.estimatefee", []interface{}{target})
		if err != nil {
			debugLog("blockchain.estimatefee(%d) failed: %v", target, err)
			continue
		}

		var feeRate float64
		if err := json.Unmarshal(result, &feeRate); err != nil {
			debugLog("blockchain.estimatefee(%d) decode failed: %v", target, err)
			continue
		}

		satPerVB, valid := btcPerKBToSatPerVB(feeRate)
		if !valid {
			debugLog("blockchain.estimatefee(%d) returned no estimate (%v)", target, feeRate)
			continue
		}
		rates[i] = satPerVB
		ok[i] = true
	}

	return assembleFeeEstimates(rates, ok)
}

// GetBlockHeight retrieves the current block height
func (b *ElectrumBackend) GetBlockHeight() (int64, error) {
	if !b.IsConnected() {
		if err := b.Connect(); err != nil {
			return 0, err
		}
	}

	// blockchain.headers.subscribe returns the current tip
	result, err := b.request("blockchain.headers.subscribe", []interface{}{})
	if err != nil {
		return 0, err
	}

	var header struct {
		Height int64  `json:"height"`
		Hex    string `json:"hex"`
	}

	if err := json.Unmarshal(result, &header); err != nil {
		return 0, fmt.Errorf("failed to parse header: %w", err)
	}

	return header.Height, nil
}
