package wallet

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

// lookupBackend serves scripted balances and UTXOs per address and records
// every lookup. It embeds mockBroadcastBackend to satisfy the rest of the
// backend interface.
type lookupBackend struct {
	mockBroadcastBackend

	mu           sync.Mutex
	balances     map[string]api.Satoshi
	balanceErrs  map[string]error
	utxos        map[string][]api.UTXO
	utxoErrs     map[string]error
	balanceCalls map[string]int
	utxoCalls    map[string]int
}

func newLookupBackend() *lookupBackend {
	return &lookupBackend{
		balances:     make(map[string]api.Satoshi),
		balanceErrs:  make(map[string]error),
		utxos:        make(map[string][]api.UTXO),
		utxoErrs:     make(map[string]error),
		balanceCalls: make(map[string]int),
		utxoCalls:    make(map[string]int),
	}
}

func (b *lookupBackend) ConfiguredNetwork() string { return NetworkTestnet }

func (b *lookupBackend) GetAddressBalance(address string) (api.Satoshi, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.balanceCalls[address]++
	if err, ok := b.balanceErrs[address]; ok {
		return 0, err
	}
	return b.balances[address], nil
}

func (b *lookupBackend) GetAddressUTXOs(address string) ([]api.UTXO, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.utxoCalls[address]++
	if err, ok := b.utxoErrs[address]; ok {
		return nil, err
	}
	return b.utxos[address], nil
}

func (b *lookupBackend) balanceCallCount(address string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.balanceCalls[address]
}

func (b *lookupBackend) utxoCallCount(address string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.utxoCalls[address]
}

func (b *lookupBackend) distinctBalanceCalls() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.balanceCalls)
}

func (b *lookupBackend) utxoCallAddressCount() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.utxoCalls)
}

func (b *lookupBackend) resetUTXOCalls() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.utxoCalls = make(map[string]int)
}

// newLookupManager returns an unlocked testnet wallet with background sync
// stopped before any account exists, so cache state is controlled by the test.
func newLookupManager(t *testing.T, b *lookupBackend) *WalletManager {
	t.Helper()
	m, err := NewWalletManager(t.TempDir(), b)
	if err != nil {
		t.Fatal(err)
	}
	const pw = "correct horse battery"
	if err := m.RestoreWalletOnNetwork("w", pw, testMnemonic, "", NetworkTestnet); err != nil {
		t.Fatal(err)
	}
	if err := m.UnlockWallet("w", pw); err != nil {
		t.Fatal(err)
	}
	m.StopBackgroundSync()
	t.Cleanup(m.LockWallet)
	return m
}

func TestGetNewChangeAddress_Characterization(t *testing.T) {
	t.Run("locked wallet", func(t *testing.T) {
		m, err := NewWalletManager(t.TempDir(), newLookupBackend())
		if err != nil {
			t.Fatal(err)
		}
		addr, err := m.GetNewChangeAddress(0)
		if addr != "" || err == nil || err.Error() != "wallet is locked" {
			t.Fatalf("got %q, %v; want empty address and %q", addr, err, "wallet is locked")
		}
	})

	t.Run("missing account", func(t *testing.T) {
		m := newLookupManager(t, newLookupBackend())
		addr, err := m.GetNewChangeAddress(0)
		if addr != "" || err == nil || err.Error() != "account not found" {
			t.Fatalf("got %q, %v; want empty address and %q", addr, err, "account not found")
		}
	})

	t.Run("derives and registers successive change addresses", func(t *testing.T) {
		b := newLookupBackend()
		m := newLookupManager(t, b)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}

		first, err := m.GetNewChangeAddress(0)
		if err != nil {
			t.Fatalf("first change address: %v", err)
		}
		if first == "" {
			t.Fatal("first change address is empty")
		}

		accounts := m.GetAccounts()
		if len(accounts) != 1 || len(accounts[0].Addresses) != 1 {
			t.Fatalf("accounts after first call: %+v", accounts)
		}
		entry := accounts[0].Addresses[0]
		if !entry.Change || entry.Index != 0 || entry.Used {
			t.Fatalf("registered entry = %+v; want change index 0 unused", entry)
		}
		if !strings.HasSuffix(entry.Path, "/1/0") {
			t.Fatalf("registered path = %q; want change branch /1/0", entry.Path)
		}
		if receive, change := m.cache.GetNextIndexes(); receive != 0 || change != 1 {
			t.Fatalf("next indexes = receive %d change %d; want 0 and 1", receive, change)
		}

		second, err := m.GetNewChangeAddress(0)
		if err != nil {
			t.Fatalf("second change address: %v", err)
		}
		if second == "" || second == first {
			t.Fatalf("second change address = %q, first = %q; want distinct", second, first)
		}
		accounts = m.GetAccounts()
		if len(accounts[0].Addresses) != 2 {
			t.Fatalf("address count = %d; want 2", len(accounts[0].Addresses))
		}
		last := accounts[0].Addresses[1]
		if !last.Change || last.Index != 1 || last.Address != second {
			t.Fatalf("second registered entry = %+v; want change index 1", last)
		}
		if receive, change := m.cache.GetNextIndexes(); receive != 0 || change != 2 {
			t.Fatalf("next indexes = receive %d change %d; want 0 and 2", receive, change)
		}
	})
}

func TestGetBalance_Characterization(t *testing.T) {
	t.Run("locked wallet", func(t *testing.T) {
		m, err := NewWalletManager(t.TempDir(), newLookupBackend())
		if err != nil {
			t.Fatal(err)
		}
		bal, err := m.GetBalance(0)
		if bal != 0 || err == nil || err.Error() != "wallet is locked" {
			t.Fatalf("got %d, %v; want 0 and %q", bal, err, "wallet is locked")
		}
	})

	t.Run("missing account", func(t *testing.T) {
		m := newLookupManager(t, newLookupBackend())
		bal, err := m.GetBalance(0)
		if bal != 0 || err == nil || err.Error() != "account not found" {
			t.Fatalf("got %d, %v; want 0 and %q", bal, err, "account not found")
		}
	})

	t.Run("sums receive and change balances within gap limit", func(t *testing.T) {
		b := newLookupBackend()
		m := newLookupManager(t, b)
		m.SetGapLimit(2)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		receive0, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		receive1, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		change0, err := m.GetNewChangeAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		change1, err := m.GetNewChangeAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		b.balances[receive0] = 1_000
		b.balances[receive1] = 2_000
		b.balances[change0] = 5_000
		b.balances[change1] = 300

		bal, err := m.GetBalance(0)
		if err != nil {
			t.Fatalf("GetBalance error: %v", err)
		}
		if bal != 8_300 {
			t.Fatalf("balance = %d; want 8300", bal)
		}
		// Gap limit 2 stops the receive scan after indices 0 and 1.
		if got := b.balanceCallCount(receive0); got != 1 {
			t.Fatalf("receive0 lookup count = %d; want 1", got)
		}
		if got := b.balanceCallCount(receive1); got != 1 {
			t.Fatalf("receive1 lookup count = %d; want 1", got)
		}
		if got := b.distinctBalanceCalls(); got != 4 {
			t.Fatalf("distinct balance lookups = %d; want 4 (2 receive, 2 change)", got)
		}
	})

	t.Run("partial failures return accumulated total without error", func(t *testing.T) {
		errBoom := errors.New("balance lookup failed")
		b := newLookupBackend()
		m := newLookupManager(t, b)
		m.SetGapLimit(2)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		receive0, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		receive1, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		change0, err := m.GetNewChangeAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		change1, err := m.GetNewChangeAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		b.balances[receive0] = 1_000
		b.balanceErrs[receive1] = errBoom // stops receive scan on second address
		b.balanceErrs[change0] = errBoom  // skipped in change scan
		b.balances[change1] = 4_000

		bal, err := m.GetBalance(0)
		if err != nil {
			t.Fatalf("GetBalance error = %v; want nil", err)
		}
		if bal != 5_000 {
			t.Fatalf("balance = %d; want 5000", bal)
		}
		// The receive error broke the scan before index 2 was derived or queried.
		if got := b.distinctBalanceCalls(); got != 4 {
			t.Fatalf("distinct balance lookups = %d; want 4", got)
		}
		if got := b.balanceCallCount(change1); got != 1 {
			t.Fatalf("change1 lookup count = %d; want 1", got)
		}
	})
}

func TestGetUTXOs_Characterization(t *testing.T) {
	t.Run("locked wallet", func(t *testing.T) {
		m, err := NewWalletManager(t.TempDir(), newLookupBackend())
		if err != nil {
			t.Fatal(err)
		}
		utxos, err := m.GetUTXOs(0)
		if utxos != nil || err == nil || err.Error() != "wallet is locked" {
			t.Fatalf("got %v, %v; want nil and %q", utxos, err, "wallet is locked")
		}
	})

	t.Run("missing account", func(t *testing.T) {
		m := newLookupManager(t, newLookupBackend())
		utxos, err := m.GetUTXOs(0)
		if utxos != nil || err == nil || err.Error() != "account not found" {
			t.Fatalf("got %v, %v; want nil and %q", utxos, err, "account not found")
		}
	})

	t.Run("cache hit avoids network fetch", func(t *testing.T) {
		b := newLookupBackend()
		b.utxoErrs["*"] = errors.New("backend must not be called")
		m := newLookupManager(t, b)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		cached := []api.UTXO{{TxID: "cached-tx", Vout: 1, Value: 7_000, Status: api.Status{Confirmed: true}}}
		m.cache.SetUTXOs(cached)
		b.resetUTXOCalls()

		utxos, err := m.GetUTXOs(0)
		if err != nil {
			t.Fatalf("GetUTXOs error: %v", err)
		}
		if len(utxos) != 1 || utxos[0].TxID != "cached-tx" || utxos[0].Value != 7_000 {
			t.Fatalf("utxos = %+v; want cached UTXO", utxos)
		}
		if got := b.utxoCallAddressCount(); got != 0 {
			t.Fatalf("backend called for %d addresses on cache hit; want 0", got)
		}
	})

	t.Run("empty cached list falls through to network fetch", func(t *testing.T) {
		b := newLookupBackend()
		m := newLookupManager(t, b)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		addr, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		b.utxos[addr] = []api.UTXO{{TxID: "net-tx", Vout: 0, Value: 9_000, Status: api.Status{Confirmed: true}}}
		m.cache.SetUTXOs([]api.UTXO{}) // timestamped but empty
		b.resetUTXOCalls()

		utxos, err := m.GetUTXOs(0)
		if err != nil {
			t.Fatalf("GetUTXOs error: %v", err)
		}
		if len(utxos) != 1 || utxos[0].TxID != "net-tx" || utxos[0].Value != 9_000 {
			t.Fatalf("utxos = %+v; want network UTXO", utxos)
		}
		if got := b.utxoCallCount(addr); got != 1 {
			t.Fatalf("backend lookup count = %d; want 1", got)
		}
	})

	t.Run("network fetch returns and caches UTXOs", func(t *testing.T) {
		b := newLookupBackend()
		m := newLookupManager(t, b)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		addr, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		b.utxos[addr] = []api.UTXO{{TxID: "tx1", Vout: 2, Value: 12_345, Status: api.Status{Confirmed: true, BlockHeight: 55}}}

		utxos, err := m.GetUTXOs(0)
		if err != nil {
			t.Fatalf("GetUTXOs error: %v", err)
		}
		if len(utxos) != 1 || utxos[0].TxID != "tx1" || utxos[0].Vout != 2 || utxos[0].Value != 12_345 {
			t.Fatalf("utxos = %+v; want fetched UTXO", utxos)
		}
		if got := b.utxoCallCount(addr); got != 1 {
			t.Fatalf("backend lookup count = %d; want 1", got)
		}
		cached, ok := m.cache.GetUTXOs()
		if !ok || len(cached) != 1 || cached[0].TxID != "tx1" {
			t.Fatalf("cache = %+v, ok=%v; want fetched UTXO cached", cached, ok)
		}
	})

	t.Run("partial failure returns exact error and leaves cache untouched", func(t *testing.T) {
		errBoom := errors.New("utxo lookup failed")
		b := newLookupBackend()
		m := newLookupManager(t, b)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		good, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		bad, err := m.GetNewAddress(0)
		if err != nil {
			t.Fatal(err)
		}
		b.utxos[good] = []api.UTXO{{TxID: "good-tx", Vout: 0, Value: 2_000}}
		b.utxoErrs[bad] = errBoom

		utxos, err := m.GetUTXOs(0)
		if utxos != nil {
			t.Fatalf("utxos = %+v; want nil on partial failure", utxos)
		}
		wantErr := fmt.Sprintf("fetching UTXOs failed for 1 of 2 addresses: %v", errBoom)
		if err == nil || err.Error() != wantErr {
			t.Fatalf("error = %v; want %q", err, wantErr)
		}
		if cached, ok := m.cache.GetUTXOs(); ok || cached != nil {
			t.Fatalf("cache = %+v, ok=%v; want untouched empty cache", cached, ok)
		}
	})

	t.Run("account with no addresses returns nil", func(t *testing.T) {
		b := newLookupBackend()
		m := newLookupManager(t, b)
		if _, err := m.CreateAccount("Main Account", AddressTypeSegWitNative, ""); err != nil {
			t.Fatal(err)
		}
		utxos, err := m.GetUTXOs(0)
		if err != nil || utxos != nil {
			t.Fatalf("got %v, %v; want nil, nil", utxos, err)
		}
		if got := b.utxoCallAddressCount(); got != 0 {
			t.Fatalf("backend lookups = %d; want 0", got)
		}
	})
}
