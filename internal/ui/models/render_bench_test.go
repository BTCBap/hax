package models

import (
	"fmt"
	"testing"
	"time"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/wallet"
)

var benchRenderSink string

func benchmarkTxs(n int) []api.Transaction {
	now := time.Now().Unix()
	txs := make([]api.Transaction, 0, n)
	for i := 0; i < n; i++ {
		txs = append(txs, api.Transaction{
			TxID: fmt.Sprintf("%064x", i+1), Size: 200, Weight: 800, Fee: 150,
			Vin: []api.Vin{
				{TxID: fmt.Sprintf("%064x", i+100000), Vout: 0, Prevout: &api.Vout{ScriptpubkeyAddress: "external_addr", Value: api.Satoshi(20000 + i)}},
				{TxID: fmt.Sprintf("%064x", i+200000), Vout: 1, Prevout: &api.Vout{ScriptpubkeyAddress: "tb1q_our_addr", Value: api.Satoshi(5000)}},
			},
			Vout: []api.Vout{
				{ScriptpubkeyAddress: "tb1q_our_addr", Value: api.Satoshi(10000 + i)},
				{ScriptpubkeyAddress: "external_dest", Value: api.Satoshi(5000)},
				{ScriptpubkeyAddress: "tb1q_change", Value: api.Satoshi(2000)},
			},
			Status: api.Status{Confirmed: i%17 != 0, BlockHeight: int64(100 + i), BlockTime: now - int64(i*60)},
		})
	}
	return txs
}

func benchmarkConfig(tb testing.TB) *config.ConfigManager {
	tb.Helper()
	cm, err := config.NewConfigManager(tb.TempDir())
	if err != nil {
		tb.Fatal(err)
	}
	if err := cm.Save(&config.AppConfig{Version: 1, DisplayUnit: config.DisplayUnitBitcoin}); err != nil {
		tb.Fatal(err)
	}
	return cm
}

func newBenchDashboard(tb testing.TB, n int) (MainDashboardModel, *MockWalletManager) {
	tb.Helper()
	mock := NewMockWalletManager()
	mock.IsUnlockedFn = func() bool { return true }
	mock.GetCachedBalanceFn = func() (api.Satoshi, bool) { return 123456789, true }
	mock.GetAccountsFn = func() []wallet.AccountData {
		return []wallet.AccountData{{
			Index: 0, Name: "Default",
			Addresses: []wallet.AddressData{{Address: "tb1q_our_addr"}, {Address: "tb1q_change", Change: true}},
		}}
	}
	if n > 0 {
		mock.state.UpdateBalance(123456789)
		mock.state.UpdateTransactions(benchmarkTxs(n))
		mock.state.UpdateUTXOs([]api.UTXO{{TxID: "a", Vout: 0, Value: 100000, Status: api.Status{Confirmed: true, BlockHeight: 100}}})
	}
	mock.state.SetStatusWithHeight(wallet.SyncStatusSynced, 200000)
	m := NewMainDashboardModel(mock, benchmarkConfig(tb))
	m.width, m.height = 120, 40
	m.loading = false
	m.balance = 123456789
	m.balanceLoaded = true
	m.balanceTarget = 123456789
	m.balanceValue = 123456789
	return m, mock
}

func BenchmarkDashboardView(b *testing.B) {
	for _, n := range []int{0, 500, 5000} {
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			m, _ := newBenchDashboard(b, n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				benchRenderSink = m.View()
			}
		})
	}
}

func BenchmarkReceiveView(b *testing.B) {
	mock := NewMockWalletManager()
	m := NewReceiveModel(mock)
	m.width, m.height = 120, 40
	m.selectedAddress = "tb1qfm7j2v3c4c6z0j9x2k8h5s4g7d3w9zq2f8a1c3e5"
	m.derivationPath = "m/84'/1'/0'/0/0"
	m.addressBalance = 50000
	m.revealProgress = 1.0
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRenderSink = m.View()
	}
}
