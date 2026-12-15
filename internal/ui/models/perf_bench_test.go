package models

import (
	"fmt"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/wallet"
)

// benchmarkAccounts builds a single account with n derived addresses. It
// includes the address names used by the existing benchmark fixtures so the
// scale benchmarks see wallet-owned inputs and outputs.
func benchmarkAccounts(n int) []wallet.AccountData {
	addrs := make([]wallet.AddressData, 0, n)
	add := func(addr string, index uint32, change bool) {
		addrs = append(addrs, wallet.AddressData{
			Index:   index,
			Address: addr,
			Path:    fmt.Sprintf("m/84'/1'/0'/%d/%d", map[bool]int{false: 0, true: 1}[change], index),
			Change:  change,
		})
	}
	add("tb1q_our_addr", 0, false)
	add("tb1q_change", 1, true)
	add("our_addr_0", 2, false)
	add("our_addr_1", 3, true)
	add("our_addr_2", 4, false)
	idx := uint32(5)
	for len(addrs) < n {
		add(fmt.Sprintf("tb1q_addr_%05d", idx), idx, idx%2 == 1)
		idx++
	}
	return []wallet.AccountData{{Index: 0, Name: "Default", Addresses: addrs}}
}

func benchmarkUTXOs(n int, txs []api.Transaction) []api.UTXO {
	utxos := make([]api.UTXO, 0, n)
	for i := 0; i < n; i++ {
		tx := txs[i%len(txs)]
		status := api.Status{Confirmed: true, BlockHeight: int64(100 + i%1000)}
		if i%7 == 0 {
			status = api.Status{Confirmed: false}
		}
		utxos = append(utxos, api.UTXO{
			TxID:   tx.TxID,
			Vout:   0,
			Value:  api.Satoshi(10_000 + i*17),
			Status: status,
		})
	}
	return utxos
}

func newBenchHistory(b testing.TB, nTx, nAddr int) TransactionHistoryModel {
	b.Helper()
	txs, _, labels := syntheticBenchTransactions(nTx)
	accounts := benchmarkAccounts(nAddr)
	mock := NewMockWalletManager()
	mock.GetAccountsFn = func() []wallet.AccountData { return accounts }
	mock.GetTransactionLabelFn = func(txid string) string { return labels[txid] }
	m := NewTransactionHistoryModel(mock)
	m.width, m.height = 120, 40
	m.transactions = txs
	m.loading = false
	m.blockHeight = 200000
	m.updateTableData()
	return m
}

func BenchmarkPerfHistoryView(b *testing.B) {
	m := newBenchHistory(b, 5000, 2000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRenderSink = m.View()
	}
}

func BenchmarkPerfHistorySearchKeystroke(b *testing.B) {
	m := newBenchHistory(b, 5000, 2000)
	m.searchMode = true
	m.searchInput.Focus()
	m.searchInput.SetValue("label_00")
	m.searchQuery = "label_00"
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		// Type one more character into the active search box; the model
		// re-filters on every keystroke.
		next, _ := m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
		m = next.(TransactionHistoryModel)
	}
}

func BenchmarkPerfDashboardView(b *testing.B) {
	const nTx = 5000
	const nAddr = 2000
	const nUTXO = 3000
	m, mock := newBenchDashboard(b, nTx)
	accounts := benchmarkAccounts(nAddr)
	mock.GetAccountsFn = func() []wallet.AccountData { return accounts }
	txs := benchmarkTxs(nTx)
	mock.state.UpdateUTXOs(benchmarkUTXOs(nUTXO, txs))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRenderSink = m.View()
	}
}

func newBenchUTXOs(b testing.TB, nTx, nAddr, nUTXO int) UTXOsModel {
	b.Helper()
	txs, _, labels := syntheticBenchTransactions(nTx)
	utxos := benchmarkUTXOs(nUTXO, txs)
	accounts := benchmarkAccounts(nAddr)
	mock := NewMockWalletManager()
	mock.GetAccountsFn = func() []wallet.AccountData { return accounts }
	mock.GetTransactionLabelFn = func(txid string) string { return labels[txid] }
	mock.state.UpdateTransactions(txs)
	mock.state.UpdateUTXOs(utxos)
	mock.state.SetStatusWithHeight(wallet.SyncStatusSynced, 200000)
	m := NewUTXOsModel(mock, benchmarkConfig(b))
	m.width, m.height = 120, 40
	m.itemsPerPage = m.rowsPerPage()
	m.utxos = utxos
	m.sortAndUpdateTable()
	return m
}

func BenchmarkPerfUTXOView(b *testing.B) {
	m := newBenchUTXOs(b, 5000, 2000, 3000)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchRenderSink = m.View()
	}
}
