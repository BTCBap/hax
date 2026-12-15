package models

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/wallet"
)

type utxoFilterFixture struct {
	model UTXOsModel
	mock  *MockWalletManager
	txA   string
	txB   string
	txC   string
}

func newUTXOFilterFixture(t *testing.T) utxoFilterFixture {
	t.Helper()
	changeAddr := "tb1qchange000000000000000000000000000000000"
	receiveAddr := "tb1qreceive00000000000000000000000000000000"
	txA := strings.Repeat("aa", 32)
	txB := strings.Repeat("bb", 32)
	txC := strings.Repeat("cc", 32)

	txs := []api.Transaction{
		{
			TxID:   txA,
			Vout:   []api.Vout{{ScriptpubkeyAddress: changeAddr, Value: 50_000}},
			Status: api.Status{Confirmed: true},
		},
		{
			TxID: txB,
			Vout: []api.Vout{
				{ScriptpubkeyAddress: changeAddr, Value: 1},
				{ScriptpubkeyAddress: changeAddr, Value: 10_000},
			},
			Status: api.Status{Confirmed: true},
		},
		{
			TxID:   txC,
			Vout:   []api.Vout{{ScriptpubkeyAddress: receiveAddr, Value: 30_000}},
			Status: api.Status{Confirmed: true},
		},
	}
	utxos := []api.UTXO{
		{TxID: txA, Vout: 0, Value: 50_000, Status: api.Status{Confirmed: true}},
		{TxID: txB, Vout: 1, Value: 10_000, Status: api.Status{Confirmed: true}},
		{TxID: txC, Vout: 0, Value: 30_000, Status: api.Status{Confirmed: true}},
	}
	labels := map[string]string{txA: "coin-alpha", txB: "coin-beta", txC: "coin-gamma"}
	mock := NewMockWalletManager()
	mock.GetStateFn = func() wallet.WalletStateSnapshot {
		return wallet.WalletStateSnapshot{BlockHeight: 100, Transactions: txs, UTXOs: utxos}
	}
	mock.GetAccountsFn = func() []wallet.AccountData {
		return []wallet.AccountData{{Addresses: []wallet.AddressData{
			{Address: receiveAddr},
			{Address: changeAddr, Change: true},
		}}}
	}
	mock.GetTransactionLabelFn = func(txid string) string { return labels[txid] }

	m := NewUTXOsModel(mock, nil)
	m.width, m.height = 80, 24
	m.itemsPerPage = m.rowsPerPage()
	m.utxos = utxos
	m.sortAndUpdateTable()
	return utxoFilterFixture{model: m, mock: mock, txA: txA, txB: txB, txC: txC}
}

func typeUTXOFilterText(m UTXOsModel, text string) UTXOsModel {
	for _, r := range text {
		model, _ := m.Update(keyRune(r))
		m = model.(UTXOsModel)
	}
	return m
}

func openUTXOFilter(m UTXOsModel) UTXOsModel {
	model, _ := m.Update(keyRune('/'))
	return model.(UTXOsModel)
}

func TestUTXOsFilter_ByLabelTxIDAddress(t *testing.T) {
	cases := []struct {
		name  string
		query string
		label string
	}{
		{"label substring", "alpha", "coin-alpha"},
		{"label case insensitive", "ALPHA", "coin-alpha"},
		{"txid prefix", strings.Repeat("bb", 4), "coin-beta"},
		{"address", "receive", "coin-gamma"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newUTXOFilterFixture(t)
			wantID := map[string]string{
				"coin-alpha": f.txA,
				"coin-beta":  f.txB,
				"coin-gamma": f.txC,
			}[tc.label]

			m := openUTXOFilter(f.model)
			if !m.filterMode || !m.CapturesTextInput() {
				t.Fatal("/ did not enter filter mode")
			}
			m = typeUTXOFilterText(m, tc.query)
			model, _ := m.Update(keyCode(tea.KeyEnter))
			m = model.(UTXOsModel)
			if m.filterMode {
				t.Fatal("enter did not leave filter mode")
			}
			if m.filterText != tc.query {
				t.Fatalf("filterText = %q, want %q", m.filterText, tc.query)
			}
			if len(m.filteredUTXOs) != 1 || len(m.page) != 1 {
				t.Fatalf("filteredUTXOs=%d page=%d, want 1", len(m.filteredUTXOs), len(m.page))
			}
			if m.filteredUTXOs[0].TxID != wantID {
				t.Fatalf("filtered txid = %s, want %s", m.filteredUTXOs[0].TxID, wantID)
			}
			view := stripANSI(m.View())
			if !strings.Contains(view, tc.label) {
				t.Fatalf("view missing %q:\n%s", tc.label, view)
			}
			for _, other := range []string{"coin-alpha", "coin-beta", "coin-gamma"} {
				if other != tc.label && strings.Contains(view, other) {
					t.Fatalf("view still shows filtered-out %q:\n%s", other, view)
				}
			}
			assertFits(t, m.View(), 80)
		})
	}
}

func TestUTXOsFilter_EscClears(t *testing.T) {
	f := newUTXOFilterFixture(t)
	m := openUTXOFilter(f.model)
	m = typeUTXOFilterText(m, "alpha")
	if m.filterInput.Value() != "alpha" {
		t.Fatalf("filter input = %q, want alpha", m.filterInput.Value())
	}
	model, _ := m.Update(keyCode(tea.KeyEsc))
	m = model.(UTXOsModel)
	if m.filterMode || m.filterText != "" || m.filterInput.Value() != "" {
		t.Fatalf("esc did not clear filter: mode=%v text=%q input=%q",
			m.filterMode, m.filterText, m.filterInput.Value())
	}
	if m.CapturesTextInput() {
		t.Fatal("filter mode still captures text input after esc")
	}
	if len(m.filteredUTXOs) != 3 || len(m.page) != 3 {
		t.Fatalf("esc left %d filtered / %d page, want 3", len(m.filteredUTXOs), len(m.page))
	}
}

func TestUTXOsFilter_ResetsSelectionAndFreezesFilteredRow(t *testing.T) {
	f := newUTXOFilterFixture(t)
	m := f.model
	m.selectedIdx = 1
	m = openUTXOFilter(m)
	m = typeUTXOFilterText(m, "change")
	model, _ := m.Update(keyCode(tea.KeyEnter))
	m = model.(UTXOsModel)
	if m.selectedIdx != 0 || m.currentPage != 0 {
		t.Fatalf("filter change left selection at %d (page %d)", m.selectedIdx, m.currentPage)
	}
	if len(m.filteredUTXOs) != 2 || m.filteredUTXOs[0].TxID != f.txA || m.filteredUTXOs[1].TxID != f.txB {
		t.Fatalf("filter change got %d rows", len(m.filteredUTXOs))
	}

	model, _ = m.Update(keyCode(tea.KeyDown))
	m = model.(UTXOsModel)
	if m.selectedIdx != 1 {
		t.Fatalf("selectedIdx = %d, want 1", m.selectedIdx)
	}

	var calls []string
	f.mock.SetUTXOFrozenFn = func(txid string, vout uint32, frozen bool) error {
		calls = append(calls, fmt.Sprintf("%s:%d:%t", txid, vout, frozen))
		return nil
	}
	model, _ = m.Update(keyRune('f'))
	m = model.(UTXOsModel)
	if len(calls) != 1 {
		t.Fatalf("SetUTXOFrozen calls = %d, want 1", len(calls))
	}
	want := f.txB + ":1:true"
	if calls[0] != want {
		t.Fatalf("froze %s, want %s", calls[0], want)
	}
	if !f.mock.IsUTXOFrozen(f.txB, 1) {
		t.Fatal("filtered coin was not frozen")
	}
	if f.mock.IsUTXOFrozen(f.txA, 0) || f.mock.IsUTXOFrozen(f.txC, 0) {
		t.Fatal("froze a coin outside the filtered selection")
	}
}

func TestUTXOsFilter_SummaryAndLayoutAt80x24(t *testing.T) {
	f := newUTXOFilterFixture(t)
	m := f.model
	baseHeight := lipgloss.Height(m.View())

	m = openUTXOFilter(m)
	view := m.View()
	if lipgloss.Height(view) != baseHeight {
		t.Fatalf("filter mode height = %d, want %d", lipgloss.Height(view), baseHeight)
	}
	assertFits(t, view, 80)

	m = typeUTXOFilterText(m, "alpha")
	if lipgloss.Height(m.View()) != baseHeight {
		t.Fatalf("typing in filter changed height to %d, want %d", lipgloss.Height(m.View()), baseHeight)
	}
	model, _ := m.Update(keyCode(tea.KeyEnter))
	m = model.(UTXOsModel)
	if lipgloss.Height(m.View()) != baseHeight {
		t.Fatalf("active filter height = %d, want %d", lipgloss.Height(m.View()), baseHeight)
	}
	assertFits(t, m.View(), 80)

	m = openUTXOFilter(m)
	m = typeUTXOFilterText(m, "no-such-coin")
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(UTXOsModel)
	if len(m.filteredUTXOs) != 0 {
		t.Fatalf("filter matched %d coins, want 0", len(m.filteredUTXOs))
	}
	if lipgloss.Height(m.View()) != baseHeight {
		t.Fatalf("empty filter height = %d, want %d", lipgloss.Height(m.View()), baseHeight)
	}

	wide := newUTXOFilterFixture(t).model
	wide.width, wide.height = 120, 40
	wide.itemsPerPage = wide.rowsPerPage()
	wide.sortAndUpdateTable()
	wide = openUTXOFilter(wide)
	wide = typeUTXOFilterText(wide, "coin-alpha")
	model, _ = wide.Update(keyCode(tea.KeyEnter))
	wide = model.(UTXOsModel)
	if !strings.Contains(stripANSI(wide.View()), "filter: coin-alpha (1 shown)") {
		t.Fatalf("summary missing filter segment:\n%s", stripANSI(wide.View()))
	}
}
