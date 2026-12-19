package models

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/BTCBap/hax/internal/wallet"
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

const descriptorImportTestMnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func descriptorImportTestXpub(t *testing.T, network string, addrType wallet.AddressType) string {
	t.Helper()
	seed, err := wallet.MnemonicToSeed(descriptorImportTestMnemonic, "")
	if err != nil {
		t.Fatalf("MnemonicToSeed: %v", err)
	}
	hd, err := wallet.NewHDWallet(seed, network != wallet.NetworkMainnet)
	if err != nil {
		t.Fatalf("NewHDWallet: %v", err)
	}
	xpub, err := hd.GetExtendedPublicKey(0, addrType)
	if err != nil {
		t.Fatalf("GetExtendedPublicKey: %v", err)
	}
	return xpub
}

func descriptorImportTestChecksum(body string, withChecksum bool) string {
	if !withChecksum {
		return body
	}
	return body + "#" + wallet.DescriptorChecksum(body)
}

func singleSigDescriptorForTest(t *testing.T, network string, withChecksum bool) string {
	t.Helper()
	xpub := descriptorImportTestXpub(t, network, wallet.AddressTypeSegWitNative)
	coinType := 1
	if network == wallet.NetworkMainnet {
		coinType = 0
	}
	body := fmt.Sprintf("wpkh([73c5da0a/84h/%dh/0h]%s/0/*)", coinType, xpub)
	return descriptorImportTestChecksum(body, withChecksum)
}

func bareSingleSigDescriptorForTest(t *testing.T, network string) string {
	t.Helper()
	xpub := descriptorImportTestXpub(t, network, wallet.AddressTypeSegWitNative)
	return fmt.Sprintf("wpkh(%s/0/*)", xpub)
}

func multisigDescriptorForTest(t *testing.T, network string, withChecksum bool) string {
	t.Helper()
	seed, err := wallet.MnemonicToSeed(descriptorImportTestMnemonic, "")
	if err != nil {
		t.Fatalf("MnemonicToSeed: %v", err)
	}
	hd, err := wallet.NewHDWallet(seed, network != wallet.NetworkMainnet)
	if err != nil {
		t.Fatalf("NewHDWallet: %v", err)
	}
	coinType := uint32(1)
	if network == wallet.NetworkMainnet {
		coinType = 0
	}
	xpub, err := hd.GetMultisigAccountXpub(wallet.BIP48Path{
		CoinType:   coinType,
		Account:    0,
		ScriptType: wallet.MultisigNativeSegwit,
	})
	if err != nil {
		t.Fatalf("GetMultisigAccountXpub: %v", err)
	}
	body := fmt.Sprintf("wsh(sortedmulti(2,[73c5da0a/48h/%dh/0h/2h]%s,[a1b2c3d4/48h/%dh/0h/2h]%s))",
		coinType, xpub, coinType, xpub)
	return descriptorImportTestChecksum(body, withChecksum)
}

func descriptorImportModel(t *testing.T, width, height int, network, descriptor string) WalletSetupModel {
	t.Helper()
	m := NewWalletSetupModel(NewMockWalletManager(), nil)
	m.width, m.height = width, height
	m.network = network
	m.step = StepMultisigImportDescriptor
	m.descriptorInput.SetValue(descriptor)
	out, _ := m.Update(keyCode(tea.KeyEnter))
	return out.(WalletSetupModel)
}

func TestDescriptorImport_RejectsNetworkMismatchAtPaste(t *testing.T) {
	cases := []struct {
		name         string
		chosen       string
		descriptor   string
		wantContains []string
	}{
		{
			name:       "mainnet descriptor with testnet chosen",
			chosen:     wallet.NetworkTestnet,
			descriptor: singleSigDescriptorForTest(t, wallet.NetworkMainnet, true),
			wantContains: []string{
				"This descriptor is for mainnet, but you chose Testnet4.",
				"paste a testnet4 descriptor",
			},
		},
		{
			name:       "testnet descriptor with mainnet chosen",
			chosen:     wallet.NetworkMainnet,
			descriptor: singleSigDescriptorForTest(t, wallet.NetworkTestnet, true),
			wantContains: []string{
				"This descriptor is for testnet, but you chose Mainnet.",
				"paste a mainnet descriptor",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := descriptorImportModel(t, 80, 24, tc.chosen, tc.descriptor)
			if m.step != StepMultisigImportDescriptor {
				t.Fatalf("step = %v, want descriptor input step", m.step)
			}
			if m.network != tc.chosen {
				t.Fatalf("network = %q, want chosen %q (no auto-switch)", m.network, tc.chosen)
			}
			if m.err == nil {
				t.Fatal("expected network mismatch error")
			}
			for _, want := range tc.wantContains {
				if !strings.Contains(m.err.Error(), want) {
					t.Errorf("error %q missing %q", m.err.Error(), want)
				}
			}
			if m.parsedDescriptor != nil || m.parsedSingleSig != nil {
				t.Fatal("mismatched descriptor must not be stored")
			}
			view := ansi.Strip(m.View())
			assertContainsAll(t, view, "This descriptor is for", "Import from Descriptor")
			assertFits(t, view, 80)
		})
	}
}

func TestDescriptorImport_ReviewShowsNetworkDerivationAndAddress(t *testing.T) {
	t.Run("single-sig mainnet", func(t *testing.T) {
		descriptor := singleSigDescriptorForTest(t, wallet.NetworkMainnet, true)
		m := descriptorImportModel(t, 80, 24, wallet.NetworkMainnet, descriptor)
		if m.step != StepMultisigImportReview {
			t.Fatalf("step = %v (err=%v), want review", m.step, m.err)
		}
		view := ansi.Strip(m.View())
		assertContainsAll(t, view,
			"Derivation: m/84'/0'/0'",
			"First address: bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu",
			"Watch-only: no seed phrase is stored, signing needs your device.",
		)
		if strings.Contains(view, "TESTNET4") {
			t.Fatal("mainnet review must not show the TESTNET4 tag")
		}
		if strings.Contains(view, "Mainnet") {
			t.Fatal("mainnet review must not show a mainnet label")
		}
		assertFits(t, view, 80)
	})

	t.Run("single-sig testnet", func(t *testing.T) {
		descriptor := singleSigDescriptorForTest(t, wallet.NetworkTestnet, true)
		m := descriptorImportModel(t, 80, 24, wallet.NetworkTestnet, descriptor)
		if m.step != StepMultisigImportReview {
			t.Fatalf("step = %v (err=%v), want review", m.step, m.err)
		}
		xpub := descriptorImportTestXpub(t, wallet.NetworkTestnet, wallet.AddressTypeSegWitNative)
		params, err := wallet.ParamsForNetwork(wallet.NetworkTestnet)
		if err != nil {
			t.Fatal(err)
		}
		wantAddr, err := wallet.DeriveAddressFromXpub(xpub, 0, 0, wallet.AddressTypeSegWitNative, params)
		if err != nil {
			t.Fatal(err)
		}
		view := ansi.Strip(m.View())
		assertContainsAll(t, view,
			"TESTNET4",
			"Derivation: m/84'/1'/0'",
			"First address: "+wantAddr,
			"Watch-only: no seed phrase is stored, signing needs your device.",
		)
		assertFits(t, view, 80)
	})

	t.Run("multisig leaves first address blank", func(t *testing.T) {
		for _, network := range []string{wallet.NetworkMainnet, wallet.NetworkTestnet} {
			descriptor := multisigDescriptorForTest(t, network, true)
			m := descriptorImportModel(t, 80, 24, network, descriptor)
			if m.step != StepMultisigImportReview {
				t.Fatalf("%s: step = %v (err=%v), want review", network, m.step, m.err)
			}
			view := ansi.Strip(m.View())
			if !strings.Contains(view, "First address:") {
				t.Fatalf("%s: review missing First address line:\n%s", network, view)
			}
			if strings.Contains(view, "bc1q") || strings.Contains(view, "tb1q") {
				t.Fatalf("%s: multisig review should not show a first address:\n%s", network, view)
			}
			if got, want := strings.Contains(view, "TESTNET4"), network == wallet.NetworkTestnet; got != want {
				t.Fatalf("%s: TESTNET4 shown=%v, want %v", network, got, want)
			}
			assertFits(t, view, 80)
		}
	})
}
