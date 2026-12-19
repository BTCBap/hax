package wallet

import (
	"errors"
	"testing"
	"time"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/btcsuite/btcd/wire"
)

type failingTestBackend struct {
	mockBroadcastBackend
	err error
}

func (f *failingTestBackend) TestConnection() error { return f.err }

func TestSetBackend_ClearsServerDerivedState(t *testing.T) {
	oldBackend := &mockBroadcastBackend{}
	newBackend := &mockBroadcastBackend{}

	now := time.Now()
	st := NewWalletState()
	st.Status = SyncStatusSynced
	st.StatusMsg = "Synced at height 123"
	st.BlockHeight = 123
	st.LastError = errors.New("old server error")
	st.LastSyncAt = now
	st.ReconnectAttempt = 3
	st.NextReconnectAt = now.Add(time.Minute)
	st.Balance = 42_000
	st.Transactions = []api.Transaction{{TxID: "old"}}
	st.UTXOs = []api.UTXO{{TxID: "old", Vout: 0}}
	st.FeeEstimates = &api.FeeEstimates{FastestFee: 10}
	st.Addresses["addr1"] = &UnifiedAddressEntry{
		Address:     "addr1",
		Used:        true,
		Balance:     42_000,
		LastChecked: now,
	}

	cache := NewWalletCache()
	cache.TotalBalance = 42_000
	cache.Transactions = []api.Transaction{{TxID: "old"}}
	cache.UTXOs = []api.UTXO{{TxID: "old", Vout: 0}}
	cache.FeeEstimates = &api.FeeEstimates{FastestFee: 10}
	cache.BlockHeight = 123
	cache.BalanceUpdatedAt = now
	cache.TransactionsUpdatedAt = now
	cache.UTXOsUpdatedAt = now
	cache.FeesUpdatedAt = now
	cache.LastSyncAt = now
	cache.SyncError = errors.New("sync failed")
	cache.Addresses["addr1"] = &AddressCacheEntry{
		Address:     "addr1",
		HasHistory:  true,
		Balance:     42_000,
		LastChecked: now,
	}

	m := &WalletManager{backend: oldBackend, cache: cache, state: st}
	m.prevTxs.put("old-txid", wire.NewMsgTx(1))

	if err := m.SetBackend(newBackend); err != nil {
		t.Fatalf("SetBackend: %v", err)
	}
	if m.backend != newBackend {
		t.Fatal("backend was not replaced")
	}

	snapshot := st.Snapshot()
	if snapshot.Status != SyncStatusConnecting || snapshot.StatusMsg != "" ||
		snapshot.BlockHeight != 0 || snapshot.LastError != nil ||
		!snapshot.LastSyncAt.IsZero() || snapshot.ReconnectAttempt != 0 ||
		!snapshot.NextReconnectAt.IsZero() || snapshot.Balance != 0 ||
		len(snapshot.Transactions) != 0 || len(snapshot.UTXOs) != 0 ||
		snapshot.FeeEstimates != nil {
		t.Fatalf("wallet state kept old server data: %+v", snapshot)
	}
	entry := st.Addresses["addr1"]
	if entry.Used || entry.Balance != 0 || !entry.LastChecked.IsZero() {
		t.Fatalf("address entry kept old server data: %+v", entry)
	}
	if _, ok := m.GetCachedBalance(); ok {
		t.Fatal("cached balance survived a backend switch")
	}
	if _, ok := m.GetCachedTransactions(); ok {
		t.Fatal("cached transactions survived a backend switch")
	}
	if _, ok := m.GetCachedUTXOs(); ok {
		t.Fatal("cached UTXOs survived a backend switch")
	}
	if _, ok := m.GetCachedFeeEstimates(); ok {
		t.Fatal("cached fee estimates survived a backend switch")
	}
	cache.mu.RLock()
	defer cache.mu.RUnlock()
	if cache.BlockHeight != 0 || !cache.BalanceUpdatedAt.IsZero() ||
		!cache.TransactionsUpdatedAt.IsZero() || !cache.UTXOsUpdatedAt.IsZero() ||
		!cache.FeesUpdatedAt.IsZero() || !cache.LastSyncAt.IsZero() || cache.SyncError != nil {
		t.Fatalf("wallet cache kept old server data: %+v", cache)
	}
	if a := cache.Addresses["addr1"]; a.HasHistory || a.Balance != 0 || !a.LastChecked.IsZero() {
		t.Fatalf("cached address kept old server data: %+v", a)
	}
	if m.prevTxs.get("old-txid") != nil {
		t.Fatal("previous transaction cache survived a backend switch")
	}
}

func TestSetBackend_TestFailureKeepsOldBackendAndState(t *testing.T) {
	oldBackend := &mockBroadcastBackend{}
	st := NewWalletState()
	st.Status = SyncStatusSynced
	st.Balance = 1234
	st.FeeEstimates = &api.FeeEstimates{FastestFee: 5}
	cache := NewWalletCache()
	cache.TotalBalance = 1234
	cache.BalanceUpdatedAt = time.Now()
	cache.FeesUpdatedAt = time.Now()
	cache.FeeEstimates = &api.FeeEstimates{FastestFee: 5}
	m := &WalletManager{backend: oldBackend, cache: cache, state: st}

	bad := &failingTestBackend{err: errors.New("certificate pin mismatch")}
	if err := m.SetBackend(bad); err == nil {
		t.Fatal("expected SetBackend to fail")
	}
	if m.backend != oldBackend {
		t.Fatal("failed switch replaced the backend")
	}
	if snapshot := st.Snapshot(); snapshot.Balance != 1234 || snapshot.Status != SyncStatusSynced ||
		snapshot.FeeEstimates == nil || snapshot.FeeEstimates.FastestFee != 5 {
		t.Fatalf("failed switch changed wallet state: %+v", snapshot)
	}
	if bal, ok := m.GetCachedBalance(); !ok || bal != 1234 {
		t.Fatal("failed switch cleared cached balance")
	}
	if fees, ok := m.GetCachedFeeEstimates(); !ok || fees == nil || fees.FastestFee != 5 {
		t.Fatal("failed switch cleared cached fee estimates")
	}
}

func TestSetBackend_PinMismatchKeepsBackendForRetrust(t *testing.T) {
	oldBackend := &mockBroadcastBackend{}
	pe := &backend.PinMismatchError{
		Server:    "electrum.example:50002",
		Pinned:    "aa",
		Presented: "bb",
	}
	bad := &failingTestBackend{err: pe}
	st := NewWalletState()

	m := &WalletManager{backend: oldBackend, cache: NewWalletCache(), state: st}
	if err := m.SetBackend(bad); err != nil {
		t.Fatalf("SetBackend with changed key: %v", err)
	}
	if m.backend != bad {
		t.Fatal("changed-key backend was not installed; dashboard cannot show re-trust")
	}
	snapshot := st.Snapshot()
	var got *backend.PinMismatchError
	if snapshot.Status != SyncStatusError || !errors.As(snapshot.LastError, &got) {
		t.Fatalf("state = %+v, want SyncStatusError with PinMismatchError", snapshot)
	}
	if got.Pinned != "aa" || got.Presented != "bb" {
		t.Fatalf("pin mismatch = %+v", got)
	}
}
