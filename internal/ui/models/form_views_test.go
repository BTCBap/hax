package models

import (
	"errors"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/BTCBap/hax/internal/wallet"
)

func newFormCharacterizationModel() WalletSetupModel {
	m := NewWalletSetupModel(&MockWalletManager{}, nil)
	m.width = 0
	m.nameInput.SetValue("abc")
	m.passwordInput.SetValue("longenough")
	m.confirmPasswordInput.SetValue("longenough")
	m.passphraseInput.SetValue("pp")
	m.confirmPassphraseInput.SetValue("pp")
	m.customPathInput.SetValue("m/84'/0'/0'")
	m.selectedWallet = "mywallet"
	return m
}

func TestCharacterization_CreateChooseScriptTypeCustomPath(t *testing.T) {
	const (
		hidden  = "Address format for your wallet\n\n▶ Legacy (P2PKH)               Original Bitcoin format m/44'/...      \n  Nested SegWit (P2SH-P2WPKH)                                         \n  Native SegWit (Bech32)                                              \n  Taproot (P2TR)                                                      \n↑/↓ navigate • enter select • p custom path • esc back"
		shown   = "Address format for your wallet\n\n▶ Legacy (P2PKH)               Original Bitcoin format m/44'/...      \n  Nested SegWit (P2SH-P2WPKH)                                         \n  Native SegWit (Bech32)                                              \n  Taproot (P2TR)                                                      \n\nCustom derivation path:\n> m/84'/0'/0'                    \n\nenter: confirm • esc: cancel\n↑/↓ navigate • enter select • p custom path • esc back"
		withErr = "Address format for your wallet\n\n▶ Legacy (P2PKH)               Original Bitcoin format m/44'/...      \n  Nested SegWit (P2SH-P2WPKH)                                         \n  Native SegWit (Bech32)                                              \n  Taproot (P2TR)                                                      \n\nCustom derivation path:\n> m/84'/0'/0'                    \ninvalid path\nenter: confirm • esc: cancel\n↑/↓ navigate • enter select • p custom path • esc back"
	)

	m := newFormCharacterizationModel()
	m.step = StepChooseScriptType
	if got := ansi.Strip(m.viewChooseScriptType()); got != hidden {
		t.Fatalf("hidden custom path view mismatch:\ngot:  %q\nwant: %q", got, hidden)
	}
	m.showCustomPath = true
	if got := ansi.Strip(m.viewChooseScriptType()); got != shown {
		t.Fatalf("shown custom path view mismatch:\ngot:  %q\nwant: %q", got, shown)
	}
	m.err = errors.New("invalid path")
	if got := ansi.Strip(m.viewChooseScriptType()); got != withErr {
		t.Fatalf("custom path error view mismatch:\ngot:  %q\nwant: %q", got, withErr)
	}
}

func TestCharacterization_RestoreChooseScriptTypeCustomPath(t *testing.T) {
	const (
		hidden  = "                           \n  Restore from Seed [5/7]  \n                           \nSelect the address format used by your original wallet\n⚠ Must match your original wallet's format\n\n▶ Legacy (P2PKH)               Addresses start with 1 or m/n m/44'/... \n  Nested SegWit (P2SH-P2WPKH)                                          \n  Native SegWit (Bech32)                                               \n  Taproot (P2TR)                                                       \n↑/↓ navigate • enter select • p custom path • esc back"
		shown   = "                           \n  Restore from Seed [5/7]  \n                           \nSelect the address format used by your original wallet\n⚠ Must match your original wallet's format\n\n▶ Legacy (P2PKH)               Addresses start with 1 or m/n m/44'/... \n  Nested SegWit (P2SH-P2WPKH)                                          \n  Native SegWit (Bech32)                                               \n  Taproot (P2TR)                                                       \n\nCustom derivation path:\n> m/84'/0'/0'                    \n\nenter: confirm • esc: cancel\n↑/↓ navigate • enter select • p custom path • esc back"
		withErr = "                           \n  Restore from Seed [5/7]  \n                           \nSelect the address format used by your original wallet\n⚠ Must match your original wallet's format\n\n▶ Legacy (P2PKH)               Addresses start with 1 or m/n m/44'/... \n  Nested SegWit (P2SH-P2WPKH)                                          \n  Native SegWit (Bech32)                                               \n  Taproot (P2TR)                                                       \n\nCustom derivation path:\n> m/84'/0'/0'                    \ninvalid path\nenter: confirm • esc: cancel\n↑/↓ navigate • enter select • p custom path • esc back"
	)

	m := newFormCharacterizationModel()
	m.isRestore = true
	m.step = StepRestoreChooseScriptType
	if got := ansi.Strip(m.viewRestoreChooseScriptType()); got != hidden {
		t.Fatalf("restore hidden custom path view mismatch:\ngot:  %q\nwant: %q", got, hidden)
	}
	m.showCustomPath = true
	if got := ansi.Strip(m.viewRestoreChooseScriptType()); got != shown {
		t.Fatalf("restore shown custom path view mismatch:\ngot:  %q\nwant: %q", got, shown)
	}
	m.err = errors.New("invalid path")
	if got := ansi.Strip(m.viewRestoreChooseScriptType()); got != withErr {
		t.Fatalf("restore custom path error view mismatch:\ngot:  %q\nwant: %q", got, withErr)
	}
}

func TestCharacterization_SetupFormFieldBlocks(t *testing.T) {
	m := newFormCharacterizationModel()
	m.isRestore = true

	singleSig := &wallet.SingleSigDescriptorConfig{
		AddressType: wallet.AddressTypeSegWitNative,
		Fingerprint: "aabbccdd",
		Xpub:        "xpub661MyMwAqRbcFtXgS5sYJABqqG9YLmC4Q1Rdap9gSE8NqtwybGhePY2gZ29ESFjqJoCu1Rupje8YtGqsefD265TMg7usUDFdp6W1EGMcet8",
	}

	cases := []struct {
		name string
		step WalletSetupStep
		view func(WalletSetupModel) string
		want string
	}{
		{
			name: "enter name",
			step: StepEnterName,
			view: func(m WalletSetupModel) string { return m.viewEnterName() },
			want: "Wallet name:                               \n> abc                                      \nenter continue • esc back",
		},
		{
			name: "enter password",
			step: StepEnterPassword,
			view: func(m WalletSetupModel) string { return m.viewEnterPassword() },
			want: "⚠ Password encrypts your wallet\nPassword:                                  \n> **********                               \n■□□□ Weak     \nenter continue • esc back",
		},
		{
			name: "confirm password",
			step: StepConfirmPassword,
			view: func(m WalletSetupModel) string { return m.viewConfirmPassword() },
			want: "Confirm password:                          \n> **********                               \nenter continue • esc back",
		},
		{
			name: "enter passphrase create",
			step: StepEnterPassphrase,
			view: func(m WalletSetupModel) string { return m.viewEnterPassphrase(false) },
			want: "Optional BIP39 passphrase. Leave empty for none.\nA wrong passphrase unlocks a different wallet.  \nStored only inside the encrypted wallet file.   \n\nBIP39 passphrase (optional):               \n> **                                       \nenter continue • esc back",
		},
		{
			name: "enter passphrase restore",
			step: StepRestoreEnterPassphrase,
			view: func(m WalletSetupModel) string { return m.viewEnterPassphrase(true) },
			want: "                           \n  Restore from Seed [3/7]  \n                           \nOptional BIP39 passphrase. Leave empty for none.\nA wrong passphrase unlocks a different wallet.  \nStored only inside the encrypted wallet file.   \n\nBIP39 passphrase (optional):               \n> **                                       \nenter continue • esc back",
		},
		{
			name: "confirm passphrase create",
			step: StepConfirmPassphrase,
			view: func(m WalletSetupModel) string { return m.viewConfirmPassphrase(false) },
			want: "Confirm BIP39 passphrase:                  \n> **                                       \nenter continue • esc back",
		},
		{
			name: "confirm passphrase restore",
			step: StepRestoreConfirmPassphrase,
			view: func(m WalletSetupModel) string { return m.viewConfirmPassphrase(true) },
			want: "                           \n  Restore from Seed [4/7]  \n                           \nConfirm BIP39 passphrase:                  \n> **                                       \nenter continue • esc back",
		},
		{
			name: "restore enter name",
			step: StepRestoreEnterName,
			view: func(m WalletSetupModel) string { return m.viewRestoreEnterName() },
			want: "                           \n  Restore from Seed [1/7]  \n                           \nWallet name:                               \n> abc                                      \nenter continue • esc back",
		},
		{
			name: "restore enter password",
			step: StepRestoreEnterPassword,
			view: func(m WalletSetupModel) string { return m.viewRestoreEnterPassword() },
			want: "                           \n  Restore from Seed [6/7]  \n                           \n⚠ Password encrypts your wallet\nPassword:                                  \n> **********                               \n■□□□ Weak     \nenter continue • esc back",
		},
		{
			name: "restore confirm password",
			step: StepRestoreConfirmPassword,
			view: func(m WalletSetupModel) string { return m.viewRestoreConfirmPassword() },
			want: "                           \n  Restore from Seed [7/7]  \n                           \nConfirm password:                          \n> **********                               \nenter restore • esc back",
		},
		{
			name: "restore file password",
			step: StepRestoreFilePassword,
			view: func(m WalletSetupModel) string { return m.viewRestoreFilePassword() },
			want: "                 \n  Unlock Wallet  \n                 \nmywallet\nPassword:                                  \n> **********                               \nenter unlock • esc back",
		},
		{
			name: "descriptor import review",
			step: StepMultisigImportReview,
			view: func(m WalletSetupModel) string { return m.viewMultisigImportReview() },
			want: "                              \n  Review Imported Descriptor  \n                              \n\n╭──────────────────────────────────╮\n│                                  │\n│  Type: Single-sig (Watch-only)   │\n│  Script: Native SegWit (P2WPKH)  │\n│  Fingerprint: aabbccdd           │\n│                                  │\n╰──────────────────────────────────╯\n                                    \n\nXpub: xpub661MyMwAqRbcFtXg...Mg7usUDFdp6W1EGMcet8\nDerivation: unknown\nFirst address: \n\n\nWatch-only: no seed phrase is stored, signing needs your device.\n\n\n\n\n\nWallet name:                               \n> abc                                      \n\nenter create wallet • esc back",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m.step = tc.step
			m.parsedSingleSig = nil
			if tc.step == StepMultisigImportReview {
				m.parsedSingleSig = singleSig
			}
			if got := ansi.Strip(tc.view(m)); got != tc.want {
				t.Fatalf("view mismatch:\ngot:  %q\nwant: %q", got, tc.want)
			}
		})
	}
}
