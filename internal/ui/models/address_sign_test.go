package models

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/ui/styles"
)

func signAddressesModel(w *MockWalletManager, width, height int) AddressesModel {
	m := NewAddressesModel(w, nil)
	m.receiveAddresses = []AddrDisplayInfo{
		{Address: verifyTestAddress, Path: verifyTestPath, Index: 0},
		{Address: verifyTestDevice, Path: verifyTestPath, Index: 1},
	}
	m.changeAddresses = []AddrDisplayInfo{
		{Address: verifyTestAddress, Path: verifyTestPath, Index: 0},
	}
	m.updateTable()
	if width > 0 {
		model, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
		return model.(AddressesModel)
	}
	return m
}

func TestAddresses_SignMessageUsesSelectedAddress(t *testing.T) {
	const message = "Hello World"
	signature := strings.Repeat("QUJD", 60)

	mock := NewMockWalletManager()
	var gotAddr, gotMessage string
	mock.SignMessageFn = func(addr, msg string) (string, error) {
		gotAddr, gotMessage = addr, msg
		return signature, nil
	}

	m := signAddressesModel(mock, 80, 24)
	m.table.SetCursor(1)
	base := m.View()

	model, _ := m.Update(keyRunes("s"))
	m = model.(AddressesModel)
	if !m.sign.Active() || m.sign.state != addressSignInput {
		t.Fatal("s should open the signing tray in input state")
	}
	if !m.CapturesTextInput() {
		t.Fatal("signing input should capture text input")
	}
	inputView := m.View()
	if !strings.Contains(stripANSI(inputView), "Sign Message") {
		t.Fatalf("sign tray not shown:\n%s", stripANSI(inputView))
	}
	if !strings.Contains(stripANSI(inputView), verifyTestDevice) {
		t.Fatalf("sign tray does not show the selected address:\n%s", stripANSI(inputView))
	}
	if strings.Contains(stripANSI(inputView), "UNUSED") {
		t.Fatalf("sign tray should replace the address list:\n%s", stripANSI(inputView))
	}
	assertWithinTerminal(t, inputView, 80, 24)

	for _, r := range message {
		model, _ = m.Update(keyRune(r))
		m = model.(AddressesModel)
	}
	if got := m.sign.input.Value(); got != message {
		t.Fatalf("input value = %q, want %q", got, message)
	}

	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(AddressesModel)
	if gotAddr != verifyTestDevice || gotMessage != message {
		t.Fatalf("SignMessage called with (%q, %q), want (%q, %q)",
			gotAddr, gotMessage, verifyTestDevice, message)
	}
	if m.sign.state != addressSignResult {
		t.Fatalf("state = %d, want result", m.sign.state)
	}
	resultView := m.View()
	if got, want := requireLineCount(t, resultView), requireLineCount(t, inputView); got != want {
		t.Fatalf("result rendered %d lines, input rendered %d", got, want)
	}
	resultPlain := stripANSI(resultView)
	if !strings.Contains(resultPlain, "Signature: "+signature[:20]) {
		t.Fatalf("result does not show the signature prefix:\n%s", resultPlain)
	}
	if !strings.Contains(resultPlain, "c copy signature") {
		t.Fatalf("result does not offer c copy signature:\n%s", resultPlain)
	}
	assertWithinTerminal(t, resultView, 80, 24)

	model, _ = m.Update(keyCode(tea.KeyEsc))
	m = model.(AddressesModel)
	if m.sign.Active() {
		t.Fatal("esc should close the signing tray")
	}
	if got := m.View(); got != base {
		t.Fatalf("esc did not restore the addresses view:\nbefore:\n%q\nafter:\n%q", base, got)
	}
}

func TestAddresses_SignMessageErrorStaysInFixedPanel(t *testing.T) {
	mock := NewMockWalletManager()
	mock.SignMessageFn = func(string, string) (string, error) {
		return "", errors.New("wallet is locked")
	}
	m := signAddressesModel(mock, 80, 24)

	model, _ := m.Update(keyRunes("s"))
	m = model.(AddressesModel)
	inputLines := requireLineCount(t, m.View())
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(AddressesModel)
	if m.sign.state != addressSignError {
		t.Fatalf("state = %d, want error", m.sign.state)
	}
	view := m.View()
	if !strings.Contains(stripANSI(view), "wallet is locked") {
		t.Fatalf("signing error missing:\n%s", stripANSI(view))
	}
	if got := requireLineCount(t, view); got != inputLines {
		t.Fatalf("error rendered %d lines, input rendered %d", got, inputLines)
	}
	assertWithinTerminal(t, view, 80, 24)

	model, _ = m.Update(keyCode(tea.KeyEsc))
	m = model.(AddressesModel)
	if m.sign.Active() {
		t.Fatal("esc should close the error state")
	}
}

func TestAddresses_SignResultCopiesSignature(t *testing.T) {
	signature := strings.Repeat("QUJD", 60)
	mock := NewMockWalletManager()
	mock.SignMessageFn = func(string, string) (string, error) { return signature, nil }
	m := signAddressesModel(mock, 80, 24)

	model, _ := m.Update(keyRunes("s"))
	m = model.(AddressesModel)
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(AddressesModel)

	fc, cleanup := withFakeClipboard(t)
	defer cleanup()
	clipboardClearTimeout = time.Hour
	origSet := clipboardSet
	var oscPayload string
	clipboardSet = func(text string) tea.Cmd {
		oscPayload = text
		return func() tea.Msg { return nil }
	}
	defer func() { clipboardSet = origSet }()

	model, cmd := m.Update(keyRunes("c"))
	m = model.(AddressesModel)
	if got := fc.get(); got != signature {
		t.Fatalf("clipboard = %q, want signature", got)
	}
	if oscPayload != signature {
		t.Fatalf("OSC 52 payload = %q, want signature", oscPayload)
	}
	if cmd == nil {
		t.Fatal("c returned no command")
	}
	plain := stripANSI(m.View())
	if !strings.Contains(plain, "SIGNATURE COPIED!") {
		t.Fatalf("copy badge missing:\n%s", plain)
	}
	if !strings.Contains(plain, "c copy signature") {
		t.Fatalf("copy hint missing after copy:\n%s", plain)
	}
	assertWithinTerminal(t, m.View(), 80, 24)
}

func TestAddresses_SignNoticeForWalletsWithoutSeed(t *testing.T) {
	modes := []struct {
		name  string
		setup func(*MockWalletManager)
	}{
		{"hardware", func(w *MockWalletManager) {
			w.IsHardwareWalletFn = func() bool { return true }
			w.IsWatchOnlyFn = func() bool { return true }
		}},
		{"watch-only", func(w *MockWalletManager) {
			w.IsWatchOnlyFn = func() bool { return true }
		}},
		{"multisig", func(w *MockWalletManager) {
			w.IsMultisigFn = func() bool { return true }
		}},
	}
	for _, mode := range modes {
		t.Run(mode.name, func(t *testing.T) {
			mock := NewMockWalletManager()
			mode.setup(mock)
			m := signAddressesModel(mock, 80, 24)
			base := m.View()
			wantLines := requireLineCount(t, base)
			labelPos := requireTextPosition(t, base, "No label")

			model, _ := m.Update(keyRunes("s"))
			m = model.(AddressesModel)
			if m.sign.Active() {
				t.Fatal("wallets without a seed wallet should not open the signing tray")
			}
			view := m.View()
			plain := stripANSI(view)
			if !strings.Contains(plain, "Message signing needs a seed wallet") {
				t.Fatalf("seed wallet notice missing:\n%s", plain)
			}
			if strings.Contains(plain, "No label") {
				t.Fatalf("notice should replace the label line:\n%s", plain)
			}
			if got := requireLineCount(t, view); got != wantLines {
				t.Fatalf("notice changed line count from %d to %d", wantLines, got)
			}
			if got := requireTextPosition(t, view, "Message signing needs a seed wallet"); got.line != labelPos.line {
				t.Fatalf("notice line = %d, label line = %d", got.line, labelPos.line)
			}
			assertWithinTerminal(t, view, 80, 24)

			model, _ = m.Update(keyRunes("r"))
			m = model.(AddressesModel)
			if strings.Contains(stripANSI(m.View()), "Message signing needs a seed wallet") {
				t.Fatal("notice should clear on the next key")
			}
		})
	}
}

func TestAddresses_SignFooterHelpMatchesHelpScreen(t *testing.T) {
	mock := NewMockWalletManager()
	helpContent := stripANSI(NewHelpModel(mock).renderHelpContent())
	addresses := signAddressesModel(mock, 100, 30)
	assertFooterAndHelpShortcut(t, stripANSI(addresses.View()), helpContent, "s", "Sign a message with the selected address")

	model, _ := addresses.Update(keyRunes("s"))
	addresses = model.(AddressesModel)
	if got := stripANSI(addresses.View()); !strings.Contains(got, "enter sign • esc cancel") {
		t.Fatalf("sign input hints missing:\n%s", got)
	}
	// The footer style is shared across screens.
	if got := stripANSI(styles.RenderHelp(styles.HK("c", "copy signature"))); !strings.Contains(got, "c copy signature") {
		t.Fatalf("unexpected footer rendering: %q", got)
	}
}
