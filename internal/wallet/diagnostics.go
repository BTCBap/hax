package wallet

import (
	"time"

	"github.com/BTCBap/hax/internal/backend"
)

// ConnectionDiagnostics summarizes the live backend connection for display.
// Latency is measured with one GetBlockHeight call on the connected backend.
type ConnectionDiagnostics struct {
	BackendType     string
	Host            string
	Port            int
	Software        string
	Protocol        string
	CertFingerprint string
	BlockHeight     int64
	LastSync        time.Time
	Latency         time.Duration
	Connected       bool
	Err             string
}

// GetConnectionDiagnostics probes the current backend without switching
// servers or creating a new client.
func (m *WalletManager) GetConnectionDiagnostics() ConnectionDiagnostics {
	diag := ConnectionDiagnostics{}
	if m == nil {
		diag.Err = "wallet unavailable"
		return diag
	}

	snap := m.GetState()
	diag.BlockHeight = snap.BlockHeight
	diag.LastSync = snap.LastSyncAt

	b := m.GetBackend()
	if b == nil {
		diag.Err = "no backend configured"
		return diag
	}

	diag.BackendType = string(b.Type())
	if ep, ok := b.(backend.EndpointProvider); ok {
		diag.Host, diag.Port = ep.Endpoint()
	}
	diag.Software, diag.Protocol = b.ServerInfo()
	diag.CertFingerprint = b.CertFingerprint()
	diag.Connected = b.IsConnected()

	start := time.Now()
	height, err := b.GetBlockHeight()
	diag.Latency = time.Since(start)
	if err != nil {
		diag.Err = err.Error()
	} else {
		diag.BlockHeight = height
	}
	return diag
}
