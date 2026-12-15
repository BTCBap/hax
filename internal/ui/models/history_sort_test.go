package models

import (
	"fmt"
	"math/rand"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

// legacySortTransactions is a verbatim copy of the previous sortTransactions
// implementation, kept as the test oracle while the production sort changes.
func legacySortTransactions(txs []api.Transaction, column int, ascending bool, ourAddresses map[string]bool, label func(string) string) {
	if len(txs) == 0 {
		return
	}

	// Helper to get transaction net amount
	getAmount := func(tx api.Transaction) api.Satoshi {
		analysis := analyzeTransaction(tx, ourAddresses)
		return analysis.NetAmount
	}

	// Helper to get transaction type
	getTxType := func(tx api.Transaction) string {
		analysis := analyzeTransaction(tx, ourAddresses)
		return analysis.Type
	}

	switch column {
	case 0: // Time
		if ascending {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					ti := txs[i].Status.BlockTime
					tj := txs[j].Status.BlockTime
					iIsPending := ti == 0
					jIsPending := tj == 0
					shouldSwap := false
					if iIsPending && !jIsPending {
						shouldSwap = true
					} else if !iIsPending && !jIsPending {
						if ti != tj {
							shouldSwap = ti > tj
						} else {
							shouldSwap = txs[i].TxID > txs[j].TxID
						}
					} else if iIsPending && jIsPending {
						shouldSwap = txs[i].TxID > txs[j].TxID
					}
					if shouldSwap {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		} else {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					ti := txs[i].Status.BlockTime
					tj := txs[j].Status.BlockTime
					iIsPending := ti == 0
					jIsPending := tj == 0
					shouldSwap := false
					if !iIsPending && jIsPending {
						shouldSwap = true
					} else if !iIsPending && !jIsPending {
						if ti != tj {
							shouldSwap = ti < tj
						} else {
							shouldSwap = txs[i].TxID < txs[j].TxID
						}
					} else if iIsPending && jIsPending {
						shouldSwap = txs[i].TxID < txs[j].TxID
					}
					if shouldSwap {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		}
	case 1: // Type
		if ascending {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if getTxType(txs[i]) > getTxType(txs[j]) {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		} else {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if getTxType(txs[i]) < getTxType(txs[j]) {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		}
	case 2: // Amount
		if ascending {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if getAmount(txs[i]) > getAmount(txs[j]) {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		} else {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if getAmount(txs[i]) < getAmount(txs[j]) {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		}
	case 3: // Status
		if ascending {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if txs[i].Status.Confirmed && !txs[j].Status.Confirmed {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		} else {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if !txs[i].Status.Confirmed && txs[j].Status.Confirmed {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		}
	case 4: // TxID
		if ascending {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if txs[i].TxID > txs[j].TxID {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		} else {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					if txs[i].TxID < txs[j].TxID {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		}
	case 5: // Label
		if ascending {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					labelI := label(txs[i].TxID)
					labelJ := label(txs[j].TxID)
					if labelI > labelJ {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		} else {
			for i := 0; i < len(txs)-1; i++ {
				for j := i + 1; j < len(txs); j++ {
					labelI := label(txs[i].TxID)
					labelJ := label(txs[j].TxID)
					if labelI < labelJ {
						txs[i], txs[j] = txs[j], txs[i]
					}
				}
			}
		}
	}
}

type historySortKey struct {
	pending   bool
	blockTime int64
	txType    string
	netAmount api.Satoshi
	confirmed bool
	txID      string
	label     string
}

func historySortKeyFor(tx api.Transaction, column int, ourAddresses map[string]bool, label func(string) string) historySortKey {
	switch column {
	case 0:
		return historySortKey{pending: tx.Status.BlockTime == 0, blockTime: tx.Status.BlockTime}
	case 1:
		return historySortKey{txType: analyzeTransaction(tx, ourAddresses).Type}
	case 2:
		return historySortKey{netAmount: analyzeTransaction(tx, ourAddresses).NetAmount}
	case 3:
		return historySortKey{confirmed: tx.Status.Confirmed}
	case 4:
		return historySortKey{txID: tx.TxID}
	case 5:
		return historySortKey{label: label(tx.TxID)}
	default:
		return historySortKey{}
	}
}

// sortKeysEqual reports whether a and b carry the same column-specific sort key
// at every position.
func sortKeysEqual(column int, ourAddresses map[string]bool, label func(string) string, a, b []api.Transaction) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if historySortKeyFor(a[i], column, ourAddresses, label) != historySortKeyFor(b[i], column, ourAddresses, label) {
			return false
		}
	}
	return true
}

func sameTxIDMultiset(a, b []api.Transaction) bool {
	if len(a) != len(b) {
		return false
	}
	counts := make(map[string]int, len(a))
	for _, tx := range a {
		counts[tx.TxID]++
	}
	for _, tx := range b {
		counts[tx.TxID]--
		if counts[tx.TxID] < 0 {
			return false
		}
	}
	for _, c := range counts {
		if c != 0 {
			return false
		}
	}
	return true
}

func sameTxIDSequence(a, b []api.Transaction) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].TxID != b[i].TxID {
			return false
		}
	}
	return true
}

func generateTieHeavyTransactions(rng *rand.Rand, n int) ([]api.Transaction, map[string]string) {
	ourAddrs := []string{"our_a", "our_b", "our_change"}
	extAddrs := []string{"ext_a", "ext_b"}
	amounts := []api.Satoshi{1000, 5000}
	labelChoices := []string{"", "coffee", "rent"}
	times := []int64{1000, 2000, 3000}

	txs := make([]api.Transaction, 0, n)
	labels := make(map[string]string, n)
	for i := 0; i < n; i++ {
		txid := fmt.Sprintf("txid_%03d", i)
		pending := rng.Intn(100) < 60
		status := api.Status{Confirmed: !pending}
		if pending {
			status.BlockTime = 0
		} else {
			status.BlockHeight = 100
			status.BlockTime = times[rng.Intn(len(times))]
		}

		vins := make([]api.Vin, 1+rng.Intn(2))
		for k := range vins {
			addr := ourAddrs[rng.Intn(len(ourAddrs))]
			if rng.Intn(2) == 0 {
				addr = extAddrs[rng.Intn(len(extAddrs))]
			}
			vins[k] = api.Vin{Prevout: &api.Vout{
				ScriptpubkeyAddress: addr,
				Value:               amounts[rng.Intn(len(amounts))],
			}}
		}
		vouts := make([]api.Vout, 1+rng.Intn(3))
		for k := range vouts {
			addr := ourAddrs[rng.Intn(len(ourAddrs))]
			if rng.Intn(2) == 0 {
				addr = extAddrs[rng.Intn(len(extAddrs))]
			}
			vouts[k] = api.Vout{
				ScriptpubkeyAddress: addr,
				Value:               amounts[rng.Intn(len(amounts))],
			}
		}

		labels[txid] = labelChoices[rng.Intn(len(labelChoices))]
		txs = append(txs, api.Transaction{
			TxID:   txid,
			Vin:    vins,
			Vout:   vouts,
			Status: status,
		})
	}
	return txs, labels
}

func TestHistorySortMatchesLegacyKeys(t *testing.T) {
	mock := NewMockWalletManager()
	m := NewTransactionHistoryModel(mock)
	ours := map[string]bool{"our_a": true, "our_b": true, "our_change": true}

	const iterations = 300
	for iter := 0; iter < iterations; iter++ {
		rng := rand.New(rand.NewSource(int64(1000 + iter))) //nolint:gosec // deterministic test RNG
		n := iter % 61
		column := iter % 6
		ascending := (iter/6)%2 == 0

		txs, labels := generateTieHeavyTransactions(rng, n)
		labelFn := func(txid string) string { return labels[txid] }
		mock.GetTransactionLabelFn = labelFn

		legacy := append([]api.Transaction(nil), txs...)
		legacySortTransactions(legacy, column, ascending, ours, labelFn)

		m.sortColumn = column
		m.sortAscending = ascending
		m.transactions = append([]api.Transaction(nil), txs...)
		m.sortTransactions(ours)

		if !sameTxIDMultiset(txs, m.transactions) {
			t.Fatalf("iter=%d n=%d column=%d asc=%v: TxID multiset changed", iter, n, column, ascending)
		}
		if !sortKeysEqual(column, ours, labelFn, m.transactions, legacy) {
			t.Fatalf("iter=%d n=%d column=%d asc=%v: sort keys differ from legacy", iter, n, column, ascending)
		}
		if column == 0 || column == 4 {
			if !sameTxIDSequence(m.transactions, legacy) {
				t.Fatalf("iter=%d n=%d column=%d asc=%v: TxID order differs from legacy", iter, n, column, ascending)
			}
		}
	}
}

func assertTieOrderStable(t *testing.T, input, sorted []api.Transaction, column int, ours map[string]bool, labelFn func(string) string) {
	t.Helper()
	originalPos := make(map[string]int, len(input))
	for i, tx := range input {
		originalPos[tx.TxID] = i
	}
	lastPos := make(map[historySortKey]int, len(sorted))
	for i, tx := range sorted {
		key := historySortKeyFor(tx, column, ours, labelFn)
		if prev, ok := lastPos[key]; ok && originalPos[tx.TxID] < prev {
			t.Errorf("column=%d: equal-key rows reordered at sorted position %d (tx %s moved before tx at input position %d)", column, i, tx.TxID, prev)
		}
		lastPos[key] = originalPos[tx.TxID]
	}
}

func TestHistorySortTieOrderIsStable(t *testing.T) {
	mock := NewMockWalletManager()
	m := NewTransactionHistoryModel(mock)
	ours := map[string]bool{"our_a": true, "our_b": true, "our_change": true}

	for _, column := range []int{1, 2, 3, 5} {
		for _, ascending := range []bool{true, false} {
			rng := rand.New(rand.NewSource(42)) //nolint:gosec // deterministic test RNG
			txs, labels := generateTieHeavyTransactions(rng, 30)
			labelFn := func(txid string) string { return labels[txid] }
			mock.GetTransactionLabelFn = labelFn

			m.sortColumn = column
			m.sortAscending = ascending
			m.transactions = append([]api.Transaction(nil), txs...)
			m.sortTransactions(ours)

			assertTieOrderStable(t, txs, m.transactions, column, ours, labelFn)
		}
	}
}

func TestHistorySortColumn0Order(t *testing.T) {
	mk := func(txid string, pending bool, blockTime int64) api.Transaction {
		return api.Transaction{
			TxID: txid,
			Status: api.Status{
				Confirmed: !pending,
				BlockTime: blockTime,
			},
		}
	}

	mixed := []api.Transaction{
		mk("mid_tx", false, 200),
		mk("pend_b", true, 0),
		mk("old_tx", false, 100),
		mk("new_tx", false, 300),
		mk("pend_a", true, 0),
	}
	equalTimes := []api.Transaction{
		mk("bbb", false, 100),
		mk("aaa", false, 100),
		mk("ccc", false, 100),
	}

	tests := []struct {
		name      string
		ascending bool
		input     []api.Transaction
		want      []string
	}{
		{
			name:      "desc pending first then newest confirmed",
			ascending: false,
			input:     mixed,
			want:      []string{"pend_b", "pend_a", "new_tx", "mid_tx", "old_tx"},
		},
		{
			name:      "asc oldest confirmed then pending last",
			ascending: true,
			input:     mixed,
			want:      []string{"old_tx", "mid_tx", "new_tx", "pend_a", "pend_b"},
		},
		{
			name:      "desc equal times ordered by txid descending",
			ascending: false,
			input:     equalTimes,
			want:      []string{"ccc", "bbb", "aaa"},
		},
		{
			name:      "asc equal times ordered by txid ascending",
			ascending: true,
			input:     equalTimes,
			want:      []string{"aaa", "bbb", "ccc"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := NewMockWalletManager()
			m := NewTransactionHistoryModel(mock)
			m.sortColumn = 0
			m.sortAscending = tt.ascending
			m.transactions = append([]api.Transaction(nil), tt.input...)
			m.sortTransactions(map[string]bool{})

			got := make([]string, len(m.transactions))
			for i, tx := range m.transactions {
				got[i] = tx.TxID
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}
