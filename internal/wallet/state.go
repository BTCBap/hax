package wallet

import (
	"sync"
	"time"

	"github.com/BTCBap/hax/internal/api"
)

// SyncStatus represents the current wallet sync state
type SyncStatus int

const (
	SyncStatusDisconnected SyncStatus = iota
	SyncStatusConnecting
	SyncStatusConnected
	SyncStatusSyncing
	SyncStatusSynced
	SyncStatusError
	SyncStatusReconnecting
)

// String returns a human-readable status string
func (s SyncStatus) String() string {
	switch s {
	case SyncStatusDisconnected:
		return "Disconnected"
	case SyncStatusConnecting:
		return "Connecting..."
	case SyncStatusConnected:
		return "Connected"
	case SyncStatusSyncing:
		return "Syncing..."
	case SyncStatusSynced:
		return "Synced"
	case SyncStatusError:
		return "Error"
	case SyncStatusReconnecting:
		return "Reconnecting..."
	default:
		return "Unknown"
	}
}

// UnifiedAddressEntry combines cache and persistent address data
type UnifiedAddressEntry struct {
	Address     string
	Scripthash  string
	Path        string
	Index       uint32
	IsChange    bool
	Used        bool        // Has any transaction history
	Balance     api.Satoshi // Current balance
	LastChecked time.Time
}

// WalletState is the single source of truth for all wallet data
// All screens read from this struct via Snapshot(); only WalletManager writes to it
type WalletState struct {
	mu sync.RWMutex

	// Sync status for UI display
	Status      SyncStatus
	StatusMsg   string // Human-readable status ("Synced at height 12345")
	BlockHeight int64
	LastError   error
	LastSyncAt  time.Time

	// Set while reconnecting after the server went away
	ReconnectAttempt int
	NextReconnectAt  time.Time

	// Core wallet data
	Balance      api.Satoshi
	Transactions []api.Transaction
	UTXOs        []api.UTXO
	FeeEstimates *api.FeeEstimates

	// Address data
	Addresses        map[string]*UnifiedAddressEntry
	NextReceiveIndex uint32
	NextChangeIndex  uint32

	// Version counter for change detection
	// Incremented on every state change
	Version uint64
}

// NewWalletState creates a new WalletState instance
func NewWalletState() *WalletState {
	return &WalletState{
		Status:    SyncStatusDisconnected,
		Addresses: make(map[string]*UnifiedAddressEntry),
	}
}

// ResetWalletData drops everything that belongs to the open wallet
// (balance, history, UTXOs, addresses, sync status) so the next wallet
// starts empty. Chain-wide data, the block height and fee estimates, is kept.
func (s *WalletState) ResetWalletData() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = SyncStatusDisconnected
	s.StatusMsg = ""
	s.LastError = nil
	s.LastSyncAt = time.Time{}
	s.ReconnectAttempt = 0
	s.NextReconnectAt = time.Time{}
	s.Balance = 0
	s.Transactions = nil
	s.UTXOs = nil
	s.Addresses = make(map[string]*UnifiedAddressEntry)
	s.NextReceiveIndex = 0
	s.NextChangeIndex = 0
	s.Version++
}

// ResetForBackendSwitch drops server-derived state after switching to a new
// backend so the next sync repopulates fees, height and status from it.
func (s *WalletState) ResetForBackendSwitch() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = SyncStatusConnecting
	s.StatusMsg = ""
	s.BlockHeight = 0
	s.LastError = nil
	s.LastSyncAt = time.Time{}
	s.ReconnectAttempt = 0
	s.NextReconnectAt = time.Time{}
	s.Balance = 0
	s.Transactions = nil
	s.UTXOs = nil
	s.FeeEstimates = nil
	for _, entry := range s.Addresses {
		if entry == nil {
			continue
		}
		entry.Used = false
		entry.Balance = 0
		entry.LastChecked = time.Time{}
	}
	s.Version++
}

// ResetChainData drops chain-wide data (block height and fee estimates) so a
// different wallet, network or server never inherits it.
func (s *WalletState) ResetChainData() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.BlockHeight = 0
	s.FeeEstimates = nil
	s.Version++
}

// WalletStateSnapshot is an immutable snapshot passed to UI
// Safe to read without locks after creation
type WalletStateSnapshot struct {
	Status           SyncStatus
	StatusMsg        string
	BlockHeight      int64
	Balance          api.Satoshi
	Transactions     []api.Transaction
	UTXOs            []api.UTXO
	FeeEstimates     *api.FeeEstimates
	NextReceiveIndex uint32
	NextChangeIndex  uint32
	Version          uint64
	LastSyncAt       time.Time
	LastError        error
	ReconnectAttempt int
	NextReconnectAt  time.Time
}

// snapshotHeaderLocked copies the scalar state fields. Caller holds s.mu.
func (s *WalletState) snapshotHeaderLocked() WalletStateSnapshot {
	return WalletStateSnapshot{
		Status:           s.Status,
		StatusMsg:        s.StatusMsg,
		BlockHeight:      s.BlockHeight,
		Balance:          s.Balance,
		FeeEstimates:     s.FeeEstimates,
		NextReceiveIndex: s.NextReceiveIndex,
		NextChangeIndex:  s.NextChangeIndex,
		Version:          s.Version,
		LastSyncAt:       s.LastSyncAt,
		LastError:        s.LastError,
		ReconnectAttempt: s.ReconnectAttempt,
		NextReconnectAt:  s.NextReconnectAt,
	}
}

// HeaderSnapshot returns the scalar state fields without copying transactions
// or UTXOs, for render paths that only need sync metadata and fees.
func (s *WalletState) HeaderSnapshot() WalletStateSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotHeaderLocked()
}

// Snapshot returns an immutable copy of current state
// Safe to pass to UI without holding locks
func (s *WalletState) Snapshot() WalletStateSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// Deep copy slices to prevent mutation
	txs := make([]api.Transaction, len(s.Transactions))
	copy(txs, s.Transactions)

	utxos := make([]api.UTXO, len(s.UTXOs))
	copy(utxos, s.UTXOs)

	snap := s.snapshotHeaderLocked()
	snap.Transactions = txs
	snap.UTXOs = utxos
	return snap
}

// SetStatus updates the sync status and message
func (s *WalletState) SetStatus(status SyncStatus, msg string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = status
	s.StatusMsg = msg
	s.Version++
}

// SetStatusWithHeight updates status with block height info
func (s *WalletState) SetStatusWithHeight(status SyncStatus, height int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = status
	s.BlockHeight = height
	s.StatusMsg = "" // Will be formatted by UI
	s.Version++
}

// SetError sets an error status
// SetReconnecting records that the server is unreachable and when the
// next attempt is due. Balance and history stay as last synced.
func (s *WalletState) SetReconnecting(cause error, attempt int, next time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = SyncStatusReconnecting
	s.LastError = cause
	s.ReconnectAttempt = attempt
	s.NextReconnectAt = next
	s.StatusMsg = "Reconnecting..."
	s.Version++
}

func (s *WalletState) SetError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = SyncStatusError
	s.LastError = err
	s.StatusMsg = err.Error()
	s.Version++
}

// UpdateBalance updates the balance
func (s *WalletState) UpdateBalance(balance api.Satoshi) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Balance = balance
	s.Version++
}

// UpdateTransactions updates the transaction list
func (s *WalletState) UpdateTransactions(txs []api.Transaction) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Transactions = txs
	s.Version++
}

// UpdateUTXOs updates the UTXO list
func (s *WalletState) UpdateUTXOs(utxos []api.UTXO) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.UTXOs = utxos
	s.Version++
}

// UpdateFeeEstimates updates fee estimates
func (s *WalletState) UpdateFeeEstimates(fees *api.FeeEstimates) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.FeeEstimates = fees
	s.Version++
}

// UpdateAddressIndexes updates the next unused address indexes
func (s *WalletState) UpdateAddressIndexes(receiveIdx, changeIdx uint32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.NextReceiveIndex = receiveIdx
	s.NextChangeIndex = changeIdx
	s.Version++
}

// UpdateBlockHeight updates the block height without changing sync status
func (s *WalletState) UpdateBlockHeight(height int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if height > s.BlockHeight {
		s.BlockHeight = height
		s.Version++
	}
}

// MarkSynced marks the wallet as synced with the given block height
func (s *WalletState) MarkSynced(height int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Status = SyncStatusSynced
	s.BlockHeight = height
	s.LastSyncAt = time.Now()
	s.LastError = nil
	s.ReconnectAttempt = 0
	s.NextReconnectAt = time.Time{}
	s.Version++
}

// GetVersion returns the current version (for change detection)
func (s *WalletState) GetVersion() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Version
}

// GetStatus returns the current sync status
func (s *WalletState) GetStatus() SyncStatus {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Status
}
