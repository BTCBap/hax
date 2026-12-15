package models

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func restoreViewForTest(t *testing.T, step WalletSetupStep) WalletSetupModel {
	t.Helper()
	m := NewWalletSetupModel(NewMockWalletManager(), nil)
	m.step = step
	out, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return out.(WalletSetupModel)
}

func assertContainsAll(t *testing.T, view string, wants ...string) {
	t.Helper()
	plain := ansi.Strip(view)
	for _, want := range wants {
		if !strings.Contains(plain, want) {
			t.Errorf("view missing %q:\n%s", want, plain)
		}
	}
}

func TestRestoreEnterNameView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreEnterName)
	view := m.View()
	assertContainsAll(t, view, "Restore from Seed", "Wallet name:", "enter", "continue", "esc", "back")
	assertFits(t, view, 80)
}

func TestRestoreEnterMnemonicView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreEnterMnemonic)
	view := m.View()
	assertContainsAll(t, view, "Restore from Seed", "12 or 24 words, space separated", "Seed phrase:", "enter", "esc")
	assertFits(t, view, 80)
}

func TestRestoreEnterPasswordView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreEnterPassword)
	m.passwordInput.SetValue("correct horse battery")
	view := m.View()
	assertContainsAll(t, view, "Restore from Seed", "⚠ Password encrypts your wallet", "Password:", "enter", "esc")
	assertFits(t, view, 80)
}

func TestRestoreConfirmPasswordView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreConfirmPassword)
	view := m.View()
	assertContainsAll(t, view, "Restore from Seed", "Confirm password:", "enter", "restore", "esc", "back")
	assertFits(t, view, 80)
}

func TestRestoreChooseFileEmptyView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreChooseFile)
	m.existingWallets = nil
	view := m.View()
	assertContainsAll(t, view, "Restore from File", "~/.hax", "No wallet files found", "esc", "back")
	assertFits(t, view, 80)
}

func TestRestoreChooseFileListView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreChooseFile)
	m.existingWallets = []string{"vault.wallet", "very-long-wallet-name-that-could-overflow-the-menu.wallet"}
	m.cursor = 1
	view := m.View()
	assertContainsAll(t, view, "Restore from File", "~/.hax", "Found 2 wallet(s):", "▶ very-long-wallet-name", "vault.wallet")
	assertFits(t, view, 80)
}

func TestRestoreFilePasswordView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreFilePassword)
	m.selectedWallet = "savings.wallet"
	view := m.View()
	assertContainsAll(t, view, "Unlock Wallet", "savings.wallet", "Password:", "enter", "unlock", "esc", "back")
	assertFits(t, view, 80)

	m.hasLastWallet = true
	view = m.View()
	assertContainsAll(t, view, "Welcome ₿ack", "Unlocking: savings.wallet", "Password:")
	assertFits(t, view, 80)
}

func TestRestoreChooseScriptTypeView(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreChooseScriptType)
	view := m.View()
	assertContainsAll(t, view,
		"Restore from Seed", "Select the address format used by your original wallet",
		"Legacy (P2PKH)", "Nested SegWit", "Native SegWit (Bech32)", "Taproot (P2TR)",
		"custom path", "esc", "back",
	)
	assertFits(t, view, 80)
}

func TestRestoreChooseScriptTypeCustomPathSection(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreChooseScriptType)
	m.showCustomPath = true
	m.customPathInput.SetValue("m/84'/0'/0'")
	view := m.View()
	assertContainsAll(t, view,
		"Custom derivation path:", "m/84'/0'/0'", "enter: confirm • esc: cancel",
	)
	assertFits(t, view, 80)

	m.err = errors.New("invalid derivation path: expected m/84'/0'/0' or another hardened account path")
	view = m.View()
	assertContainsAll(t, view, "Custom derivation path:", "invalid derivation path")
	assertFits(t, view, 80)
}

func TestRestoreChooseScriptTypeCustomPathNote(t *testing.T) {
	m := restoreViewForTest(t, StepRestoreChooseScriptType)
	m.customDerivationPath = "m/84'/0'/3'"
	view := m.View()
	assertContainsAll(t, view, "Custom path: m/84'/0'/3'")
	if strings.Contains(ansi.Strip(view), "Custom derivation path:") {
		t.Error("custom path input section should stay hidden when only a confirmed path exists")
	}
	assertFits(t, view, 80)
}
