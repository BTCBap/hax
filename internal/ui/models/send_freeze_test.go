package models

import (
	"errors"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/BTCBap/hax/internal/api"
)

type freezeCall struct {
	txid   string
	vout   uint32
	frozen bool
}

func newFreezeTestSend(t *testing.T, fn func(string, uint32, bool) error) (SendModel, *MockWalletManager) {
	t.Helper()
	mock := NewMockWalletManager()
	mock.SetUTXOFrozenFn = fn
	sum := func(utxos []api.UTXO) api.Satoshi {
		var b api.Satoshi
		for _, u := range utxos {
			b += u.Value
		}
		return b
	}
	utxos := testUTXOs()
	m := NewSendModel(mock, sum(utxos), utxos)
	advanceToUTXOSelection(&m)
	m.width, m.height = 80, 24
	return m, mock
}

func TestSend_FreezeHighlightedCoin(t *testing.T) {
	utxos := testUTXOs()
	var calls []freezeCall
	m, _ := newFreezeTestSend(t, func(txid string, vout uint32, frozen bool) error {
		calls = append(calls, freezeCall{txid, vout, frozen})
		return nil
	})
	m.cursor = 1

	before := lipgloss.Height(m.View())
	model, _ := m.Update(keyRune('f'))
	updated := asSendModel(t, model)

	if len(calls) != 1 {
		t.Fatalf("SetUTXOFrozen called %d times, want 1", len(calls))
	}
	want := freezeCall{utxos[1].TxID, utxos[1].Vout, true}
	if calls[0] != want {
		t.Fatalf("SetUTXOFrozen called with %+v, want %+v", calls[0], want)
	}
	if len(updated.utxos) != 2 || updated.utxos[0].TxID != utxos[0].TxID || updated.utxos[1].TxID != utxos[2].TxID {
		t.Fatalf("remaining utxos = %+v", updated.utxos)
	}
	if len(updated.utxoSelected) != 2 || !updated.utxoSelected[0] || !updated.utxoSelected[1] {
		t.Fatalf("utxoSelected = %v, want two selected coins", updated.utxoSelected)
	}
	if updated.frozenCount != 1 {
		t.Fatalf("frozenCount = %d, want 1", updated.frozenCount)
	}
	if updated.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", updated.cursor)
	}
	if !strings.Contains(updated.View(), "1 frozen coin not shown") {
		t.Fatalf("view does not report the frozen coin:\n%s", updated.View())
	}
	if got := lipgloss.Height(updated.View()); got != before {
		t.Fatalf("view height = %d, want %d", got, before)
	}
}

func TestSend_FreezeAtEndClampsCursor(t *testing.T) {
	m, _ := newFreezeTestSend(t, nil)
	m.cursor = len(m.utxos) - 1

	model, _ := m.Update(keyRune('f'))
	updated := asSendModel(t, model)

	if len(updated.utxos) != 2 {
		t.Fatalf("remaining utxos = %d, want 2", len(updated.utxos))
	}
	if updated.cursor != 1 {
		t.Fatalf("cursor = %d, want clamped to 1", updated.cursor)
	}
}

func TestSend_FreezeErrorLeavesCoinsUnchanged(t *testing.T) {
	m, _ := newFreezeTestSend(t, func(string, uint32, bool) error {
		return errors.New("boom")
	})
	m.cursor = 1
	selected := append([]bool(nil), m.utxoSelected...)

	model, _ := m.Update(keyRune('f'))
	updated := asSendModel(t, model)

	if updated.err == nil || !strings.Contains(updated.err.Error(), "boom") {
		t.Fatalf("err = %v, want boom", updated.err)
	}
	if len(updated.utxos) != 3 {
		t.Fatalf("utxos changed on error: %d", len(updated.utxos))
	}
	if updated.frozenCount != 0 {
		t.Fatalf("frozenCount = %d, want 0", updated.frozenCount)
	}
	if updated.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", updated.cursor)
	}
	if len(updated.utxoSelected) != len(selected) {
		t.Fatalf("utxoSelected len = %d, want %d", len(updated.utxoSelected), len(selected))
	}
	for i := range selected {
		if updated.utxoSelected[i] != selected[i] {
			t.Fatalf("utxoSelected[%d] changed on error", i)
		}
	}
}

func TestSend_FreezeIgnoredInSendAll(t *testing.T) {
	var calls int
	m, _ := newFreezeTestSend(t, func(string, uint32, bool) error {
		calls++
		return nil
	})
	m.sendAll = true
	m.cursor = 1
	beforeUTXOs := append([]api.UTXO(nil), m.utxos...)
	beforeSelected := append([]bool(nil), m.utxoSelected...)
	beforeHeight := lipgloss.Height(m.View())

	model, _ := m.Update(keyRune('f'))
	updated := asSendModel(t, model)

	if calls != 0 {
		t.Fatalf("SetUTXOFrozen called %d times, want 0", calls)
	}
	if len(updated.utxos) != len(beforeUTXOs) {
		t.Fatalf("utxos len = %d, want %d", len(updated.utxos), len(beforeUTXOs))
	}
	for i := range beforeUTXOs {
		if updated.utxos[i] != beforeUTXOs[i] {
			t.Fatalf("utxos[%d] changed: %+v, want %+v", i, updated.utxos[i], beforeUTXOs[i])
		}
	}
	if len(updated.utxoSelected) != len(beforeSelected) {
		t.Fatalf("utxoSelected len = %d, want %d", len(updated.utxoSelected), len(beforeSelected))
	}
	if updated.frozenCount != 0 {
		t.Fatalf("frozenCount = %d, want 0", updated.frozenCount)
	}
	if strings.Contains(stripANSI(updated.View()), "f freeze") {
		t.Fatalf("send-all view shows freeze hint:\n%s", updated.View())
	}
	if got := lipgloss.Height(updated.View()); got != beforeHeight {
		t.Fatalf("view height = %d, want %d", got, beforeHeight)
	}
}
