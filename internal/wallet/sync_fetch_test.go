package wallet

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

// syncFetchBackend returns canned per-address results and errors so the
// parallel account fetch paths can be characterized deterministically.
type syncFetchBackend struct {
	mockBroadcastBackend
	mu         sync.Mutex
	txByAddr   map[string][]api.Transaction
	txErr      map[string]error
	utxoByAddr map[string][]api.UTXO
	utxoErr    map[string]error
	txAddrs    []string
	utxoAddrs  []string
}

func (b *syncFetchBackend) GetAddressTransactions(address string) ([]api.Transaction, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.txAddrs = append(b.txAddrs, address)
	if err := b.txErr[address]; err != nil {
		return nil, err
	}
	return b.txByAddr[address], nil
}

func (b *syncFetchBackend) GetAddressUTXOs(address string) ([]api.UTXO, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.utxoAddrs = append(b.utxoAddrs, address)
	if err := b.utxoErr[address]; err != nil {
		return nil, err
	}
	return b.utxoByAddr[address], nil
}

func syncFetchWallet(b *syncFetchBackend, addresses ...string) *WalletManager {
	account := AccountData{Index: 0}
	for i, addr := range addresses {
		account.Addresses = append(account.Addresses, AddressData{Index: uint32(i), Address: addr})
	}
	return &WalletManager{
		data:     &WalletData{Accounts: []AccountData{account}},
		backend:  b,
		unlocked: true,
	}
}

func TestGetTransactions_Locked(t *testing.T) {
	m := syncFetchWallet(&syncFetchBackend{}, "addr0001xyz")
	m.unlocked = false
	txs, err := m.GetTransactions(0)
	if txs != nil || err == nil || err.Error() != "wallet is locked" {
		t.Fatalf("GetTransactions locked = %v, %v; want nil, %q", txs, err, "wallet is locked")
	}
}

func TestGetTransactions_AccountNotFound(t *testing.T) {
	m := syncFetchWallet(&syncFetchBackend{}, "addr0001xyz")
	txs, err := m.GetTransactions(1)
	if txs != nil || err == nil || err.Error() != "account not found" {
		t.Fatalf("GetTransactions missing account = %v, %v; want nil, %q", txs, err, "account not found")
	}
}

func TestGetTransactions_EmptyAddresses(t *testing.T) {
	b := &syncFetchBackend{}
	m := syncFetchWallet(b)
	txs, err := m.GetTransactions(0)
	if txs != nil || err != nil {
		t.Fatalf("GetTransactions empty = %v, %v; want nil, nil", txs, err)
	}
	if len(b.txAddrs) != 0 {
		t.Fatalf("backend called for empty account: %v", b.txAddrs)
	}
}

func TestGetTransactions_PartialFailureErrorText(t *testing.T) {
	b := &syncFetchBackend{
		txByAddr: map[string][]api.Transaction{
			"addr0001good": {{TxID: "tx-1"}},
		},
		txErr: map[string]error{
			"addr0002fail": errors.New("boom"),
		},
	}
	m := syncFetchWallet(b, "addr0001good", "addr0002fail")
	txs, err := m.GetTransactions(0)
	want := "fetching transactions failed for 1 of 2 addresses: fetch txs for addr0002: boom"
	if txs != nil || err == nil || err.Error() != want {
		t.Fatalf("GetTransactions partial failure = %v, %v; want nil, %q", txs, err, want)
	}
}

func TestGetTransactions_DedupesAcrossAddresses(t *testing.T) {
	b := &syncFetchBackend{
		txByAddr: map[string][]api.Transaction{
			"addr0001aaa": {{TxID: "shared"}, {TxID: "only-1"}},
			"addr0002bbb": {{TxID: "shared"}, {TxID: "only-2"}},
		},
	}
	m := syncFetchWallet(b, "addr0001aaa", "addr0002bbb")
	txs, err := m.GetTransactions(0)
	if err != nil {
		t.Fatalf("GetTransactions: %v", err)
	}
	seen := make(map[string]int)
	for _, tx := range txs {
		seen[tx.TxID]++
	}
	if len(txs) != 3 || seen["shared"] != 1 || seen["only-1"] != 1 || seen["only-2"] != 1 {
		t.Fatalf("GetTransactions dedupe = %v (counts %v), want shared/only-1/only-2 once", txs, seen)
	}
}

func TestFetchUTXOsFromNetwork_AccountNotFound(t *testing.T) {
	m := syncFetchWallet(&syncFetchBackend{}, "addr0001xyz")
	utxos, err := m.fetchUTXOsFromNetwork(1)
	if utxos != nil || err == nil || err.Error() != "account not found" {
		t.Fatalf("fetchUTXOsFromNetwork missing account = %v, %v; want nil, %q", utxos, err, "account not found")
	}
}

func TestFetchUTXOsFromNetwork_EmptyAddresses(t *testing.T) {
	b := &syncFetchBackend{}
	m := syncFetchWallet(b)
	utxos, err := m.fetchUTXOsFromNetwork(0)
	if utxos != nil || err != nil {
		t.Fatalf("fetchUTXOsFromNetwork empty = %v, %v; want nil, nil", utxos, err)
	}
	if len(b.utxoAddrs) != 0 {
		t.Fatalf("backend called for empty account: %v", b.utxoAddrs)
	}
}

func TestFetchUTXOsFromNetwork_PartialFailureErrorText(t *testing.T) {
	b := &syncFetchBackend{
		utxoByAddr: map[string][]api.UTXO{
			"addr0001good": {{TxID: "utxo-1", Value: 500}},
		},
		utxoErr: map[string]error{
			"addr0002fail": errors.New("boom"),
		},
	}
	m := syncFetchWallet(b, "addr0001good", "addr0002fail")
	utxos, err := m.fetchUTXOsFromNetwork(0)
	want := "fetching UTXOs failed for 1 of 2 addresses: boom"
	if utxos != nil || err == nil || err.Error() != want {
		t.Fatalf("fetchUTXOsFromNetwork partial failure = %v, %v; want nil, %q", utxos, err, want)
	}
}

func TestFetchUTXOsFromNetwork_IncludesCachedAddresses(t *testing.T) {
	b := &syncFetchBackend{
		utxoByAddr: map[string][]api.UTXO{
			"addr0001account": {{TxID: "utxo-a", Value: 100}},
			"addr0002cachexx": {{TxID: "utxo-b", Value: 200}},
		},
	}
	m := syncFetchWallet(b, "addr0001account")
	m.cache = NewWalletCache()
	m.cache.Addresses["addr0002cachexx"] = &AddressCacheEntry{Address: "addr0002cachexx"}

	utxos, err := m.fetchUTXOsFromNetwork(0)
	if err != nil {
		t.Fatalf("fetchUTXOsFromNetwork: %v", err)
	}
	if len(utxos) != 2 || len(b.utxoAddrs) != 2 {
		t.Fatalf("got %d utxos from %v, want 2 including cached address", len(utxos), b.utxoAddrs)
	}
	ids := []string{utxos[0].TxID, utxos[1].TxID}
	joined := strings.Join(ids, ",")
	if !strings.Contains(joined, "utxo-a") || !strings.Contains(joined, "utxo-b") {
		t.Fatalf("utxos = %v, want utxo-a and utxo-b", ids)
	}
	if len(b.txAddrs) != 0 {
		t.Fatalf("unexpected transaction calls: %v", b.txAddrs)
	}
}
