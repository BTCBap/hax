package models

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/wallet"
)

func stubCopyClipboard(t *testing.T) {
	t.Helper()
	origSet, origWrite := clipboardSet, clipboardWrite
	clipboardSet = func(string) tea.Cmd {
		return func() tea.Msg { return nil }
	}
	clipboardWrite = func(string) error {
		return errors.New("clipboard unavailable in tests")
	}
	t.Cleanup(func() {
		clipboardSet = origSet
		clipboardWrite = origWrite
	})
}

func TestReceive_CopyBadgeAppearsAndExpires(t *testing.T) {
	stubCopyClipboard(t)
	m, _ := newTestReceive(t)
	m.selectedAddress = "tb1q_test_receive_addr"
	m.isActive = true

	model, _ := m.Update(keyRune('c'))
	m = model.(ReceiveModel)
	if !m.showCopied {
		t.Fatal("expected showCopied=true after copy")
	}
	if !strings.Contains(stripANSI(m.View()), "✓ COPIED!") {
		t.Fatalf("copy badge missing after copy:\n%s", stripANSI(m.View()))
	}

	m.copiedTime = time.Now().Add(-3 * time.Second)
	model, _ = m.Update(TickMsg(time.Now()))
	m = model.(ReceiveModel)
	if m.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if strings.Contains(stripANSI(m.View()), "COPIED!") {
		t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(m.View()))
	}
}

func TestAddresses_CopyBadgeAppearsAndExpires(t *testing.T) {
	stubCopyClipboard(t)
	m := NewAddressesModel(NewMockWalletManager(), nil)
	m.width, m.height = 80, 24
	m.receiveAddresses = []AddrDisplayInfo{{
		Address: "tb1q_test_address",
		Path:    "m/84'/1'/0'/0/0",
	}}
	m.updateTable()

	model, _ := m.Update(keyRune('c'))
	m = model.(AddressesModel)
	if !m.showCopied {
		t.Fatal("expected showCopied=true after copy")
	}
	if !strings.Contains(stripANSI(m.View()), "✓ ADDRESS COPIED!") {
		t.Fatalf("copy badge missing after copy:\n%s", stripANSI(m.View()))
	}

	m.copiedTime = time.Now().Add(-3 * time.Second)
	model, cmd := m.Update(TickMsg(time.Now()))
	m = model.(AddressesModel)
	if m.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if cmd != nil {
		t.Fatal("expected no animation tick after copy expiry")
	}
	if strings.Contains(stripANSI(m.View()), "ADDRESS COPIED!") {
		t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(m.View()))
	}
}

func TestUTXOs_CopyBadgeAppearsAndExpires(t *testing.T) {
	stubCopyClipboard(t)
	mock := NewMockWalletManager()
	m := NewUTXOsModel(mock, nil)
	m.width, m.height = 80, 24
	m.utxos = freezeTestUTXOs()
	m.sortAndUpdateTable()

	model, _ := m.Update(keyRune('c'))
	m = model.(UTXOsModel)
	if !m.showCopied {
		t.Fatal("expected showCopied=true after copy")
	}
	if !strings.Contains(stripANSI(m.View()), "✓ OUTPOINT COPIED!") {
		t.Fatalf("copy badge missing after copy:\n%s", stripANSI(m.View()))
	}

	m.copiedTime = time.Now().Add(-3 * time.Second)
	model, cmd := m.Update(TickMsg(time.Now()))
	m = model.(UTXOsModel)
	if m.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if cmd != nil {
		t.Fatal("expected no animation tick after copy expiry")
	}
	if strings.Contains(stripANSI(m.View()), "OUTPOINT COPIED!") {
		t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(m.View()))
	}
}

func TestHistory_CopyBadgeAppearsAndExpires(t *testing.T) {
	stubCopyClipboard(t)
	m, _ := newTestHistory(t)
	model, _ := m.Update(TransactionsMsg{Transactions: sampleTransactions(), BlockHeight: 200})
	m = model.(TransactionHistoryModel)
	m.isActive = true
	m.fadeIn = 1.0
	m.exportedFile = ""

	model, _ = m.Update(keyRune('c'))
	m = model.(TransactionHistoryModel)
	if !m.showCopied {
		t.Fatal("expected showCopied=true after copy")
	}
	if !strings.Contains(stripANSI(m.View()), "✓ COPIED!") {
		t.Fatalf("copy badge missing after copy:\n%s", stripANSI(m.View()))
	}

	m.copiedTime = time.Now().Add(-3 * time.Second)
	model, _ = m.Update(TickMsg(time.Now()))
	m = model.(TransactionHistoryModel)
	if m.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if strings.Contains(stripANSI(m.View()), "COPIED!") {
		t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(m.View()))
	}

	m.showCopied = true
	m.copiedTime = time.Now().Add(-3 * time.Second)
	m.exportedFile = "/tmp/labels_bip329.jsonl"
	model, _ = m.Update(TickMsg(time.Now()))
	m = model.(TransactionHistoryModel)
	if m.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if m.exportedFile != "" {
		t.Fatalf("expected exportedFile cleared after timeout, got %q", m.exportedFile)
	}
}

func TestSettings_CopyBadgeAppearsAndExpires(t *testing.T) {
	stubCopyClipboard(t)
	m := NewSettingsModel(NewMockWalletManager(), nil)
	m.isActive = true

	model, cmd := m.Update(keyRune('u'))
	m = model.(SettingsModel)
	if !m.showCopied {
		t.Fatal("expected showCopied=true after unit toggle")
	}
	if cmd == nil {
		t.Fatal("expected animation tick command while copy badge is visible")
	}
	if !strings.Contains(stripANSI(m.View()), "✓ UNIT: BITCOIN") {
		t.Fatalf("copy badge missing after unit toggle:\n%s", stripANSI(m.View()))
	}

	m.copiedTime = time.Now().Add(-3 * time.Second)
	model, cmd = m.Update(TickMsg(time.Now()))
	m = model.(SettingsModel)
	if m.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if cmd != nil {
		t.Fatal("expected no animation tick after copy expiry")
	}
	if strings.Contains(stripANSI(m.View()), "UNIT: BITCOIN") {
		t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(m.View()))
	}
}

func TestSendComplete_CopyBadgeAppearsAndExpires(t *testing.T) {
	cases := []struct {
		name       string
		key        rune
		action     string
		badge      string
		hiddenText string
	}{
		{"txid", 'c', "copied", "✓ Copied to clipboard!", "Copied to clipboard!"},
		{"link", 'u', "link", "✓ link copied", "link copied"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stubCopyClipboard(t)
			m := newSentTestModel(t, wallet.NetworkTestnet, 80)

			model, _ := m.Update(keyRune(tc.key))
			sent := asSendModel(t, model)
			if !sent.showCopied || sent.lastAction != tc.action {
				t.Fatalf("copy state = shown %v action %q, want shown true action %q", sent.showCopied, sent.lastAction, tc.action)
			}
			if !strings.Contains(stripANSI(sent.View()), tc.badge) {
				t.Fatalf("copy badge missing after copy:\n%s", stripANSI(sent.View()))
			}

			sent.copiedTime = time.Now().Add(-3 * time.Second)
			model, _ = sent.Update(TickMsg(time.Now()))
			sent = asSendModel(t, model)
			if sent.showCopied {
				t.Fatal("expected showCopied=false after timeout")
			}
			if sent.lastAction != "" {
				t.Fatalf("expected lastAction cleared, got %q", sent.lastAction)
			}
			if strings.Contains(stripANSI(sent.View()), tc.hiddenText) {
				t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(sent.View()))
			}
		})
	}
}

func TestSendPSBTExport_CopyBadgeAppearsAndExpires(t *testing.T) {
	stubCopyClipboard(t)
	m := newSentTestModel(t, wallet.NetworkTestnet, 80)
	m.height = 80
	m.step = SendStepReview
	m.showPSBTExport = true
	m.psbtFilePath = "/tmp/tx.psbt"

	model, _ := m.Update(PSBTFileMsg{Operation: "export", FilePath: "/tmp/tx.psbt"})
	sent := asSendModel(t, model)
	if !sent.showCopied || sent.lastAction != "saved" {
		t.Fatalf("copy state = shown %v action %q, want shown true action saved", sent.showCopied, sent.lastAction)
	}
	if !strings.Contains(stripANSI(sent.View()), "✓ Saved to: /tmp/tx.psbt") {
		t.Fatalf("copy badge missing after save:\n%s", stripANSI(sent.View()))
	}

	sent.copiedTime = time.Now().Add(-3 * time.Second)
	model, _ = sent.Update(TickMsg(time.Now()))
	sent = asSendModel(t, model)
	if sent.showCopied {
		t.Fatal("expected showCopied=false after timeout")
	}
	if sent.lastAction != "" {
		t.Fatalf("expected lastAction cleared, got %q", sent.lastAction)
	}
	if strings.Contains(stripANSI(sent.View()), "Saved to: /tmp/tx.psbt") {
		t.Fatalf("copy badge still visible after timeout:\n%s", stripANSI(sent.View()))
	}
}
