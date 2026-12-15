package models

import (
	"fmt"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

func syntheticBenchTransactions(n int) ([]api.Transaction, map[string]bool, map[string]string) {
	ours := map[string]bool{
		"our_addr_0": true,
		"our_addr_1": true,
		"our_addr_2": true,
	}
	txs := make([]api.Transaction, 0, n)
	labels := make(map[string]string, n)
	for i := 0; i < n; i++ {
		txid := fmt.Sprintf("txid_%06d", i)
		status := api.Status{
			Confirmed:   true,
			BlockHeight: int64(100 + i%1000),
			BlockTime:   int64(1700000000 + (i%1000)*60),
		}
		if i%7 == 0 {
			status = api.Status{Confirmed: false}
		}

		vinValue := api.Satoshi(900 + (i%89)*131)
		voutValue := api.Satoshi(1000 + (i%97)*137)

		vins := make([]api.Vin, 2)
		for k := 0; k < 2; k++ {
			addr := "ext_addr_0"
			if (i+k)%3 == 0 {
				addr = fmt.Sprintf("our_addr_%d", (i+k)%3)
			}
			vins[k] = api.Vin{Prevout: &api.Vout{
				ScriptpubkeyAddress: addr,
				Value:               vinValue + api.Satoshi(k),
			}}
		}

		vouts := make([]api.Vout, 3)
		for k := 0; k < 3; k++ {
			addr := "ext_addr_1"
			if (i+k)%4 == 0 {
				addr = fmt.Sprintf("our_addr_%d", (i+k)%3)
			}
			vouts[k] = api.Vout{
				ScriptpubkeyAddress: addr,
				Value:               voutValue + api.Satoshi(k),
			}
		}

		labels[txid] = fmt.Sprintf("label_%06d", (i*7919)%n)
		txs = append(txs, api.Transaction{
			TxID:   txid,
			Vin:    vins,
			Vout:   vouts,
			Status: status,
		})
	}
	return txs, ours, labels
}

func BenchmarkHistorySort(b *testing.B) {
	scenarios := []struct {
		name      string
		column    int
		ascending bool
	}{
		{"time_desc", 0, false},
		{"amount_desc", 2, false},
		{"label_asc", 5, true},
	}

	for _, n := range []int{10, 500, 5000} {
		base, ours, labels := syntheticBenchTransactions(n)
		mock := NewMockWalletManager()
		mock.GetTransactionLabelFn = func(txid string) string { return labels[txid] }
		m := NewTransactionHistoryModel(mock)
		m.transactions = make([]api.Transaction, len(base))

		for _, sc := range scenarios {
			sc := sc
			b.Run(fmt.Sprintf("n=%d/%s", n, sc.name), func(b *testing.B) {
				m.sortColumn = sc.column
				m.sortAscending = sc.ascending
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					copy(m.transactions, base)
					m.sortTransactions(ours)
				}
			})
		}
	}
}
