package models

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/BTCBap/hax/internal/wallet"
)

func TestSettingsAccountSelection(t *testing.T) {
	ordered := []wallet.AccountData{{Index: 1, Name: "first"}, {Index: 0, Name: "main"}}
	got, ok := settingsAccount(ordered)
	if !ok || got.Index != 0 || got.Name != "main" {
		t.Errorf("settingsAccount(ordered) = %+v, %v; want Index 0 main", got, ok)
	}

	only := []wallet.AccountData{{Index: 7, Name: "legacy"}}
	got, ok = settingsAccount(only)
	if !ok || got.Index != 7 {
		t.Errorf("settingsAccount(single) = %+v, %v; want Index 7", got, ok)
	}

	if _, ok := settingsAccount(nil); ok {
		t.Error("settingsAccount(nil) reported an account")
	}
}

func TestSettingsActiveAccountSelection(t *testing.T) {
	origClipboardWrite := clipboardWrite
	clipboardWrite = func(string) error { return errors.New("test clipboard disabled") }
	t.Cleanup(func() { clipboardWrite = origClipboardWrite })

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	accountsInReverseOrder := func() []wallet.AccountData {
		return []wallet.AccountData{{Index: 1, Name: "first"}, {Index: 0, Name: "main"}}
	}

	t.Run("descriptor menu uses active account", func(t *testing.T) {
		mock := NewMockWalletManager()
		mock.GetAccountsFn = accountsInReverseOrder
		var gotIndex uint32 = 99
		mock.ExportDescriptorFn = func(accountIndex uint32) (string, error) {
			gotIndex = accountIndex
			return "wpkh([fp/84h/1h/0h]tpub/0/*)#cs", nil
		}
		m := NewSettingsModel(mock, nil)

		model, _ := m.Update(keyRune('d'))
		updated := model.(SettingsModel)
		if gotIndex != 0 {
			t.Errorf("ExportDescriptor account index = %d, want 0", gotIndex)
		}
		if !updated.showDescriptorMenu {
			t.Error("descriptor menu did not open")
		}
	})

	t.Run("xpub copy uses active account", func(t *testing.T) {
		mock := NewMockWalletManager()
		mock.GetAccountsFn = accountsInReverseOrder
		var gotIndex uint32 = 99
		mock.GetExtendedPublicKeyFn = func(accountIndex uint32) (string, error) {
			gotIndex = accountIndex
			return testXpub, nil
		}
		m := NewSettingsModel(mock, nil)

		if _, _ = m.Update(keyRune('c')); gotIndex != 0 {
			t.Errorf("GetExtendedPublicKey account index = %d, want 0", gotIndex)
		}
	})

	t.Run("unsorted multisig fallback uses active account", func(t *testing.T) {
		mock := NewMockWalletManager()
		mock.IsMultisigFn = func() bool { return true }
		mock.ExportMultisigConfigFn = func() ([]byte, error) {
			return nil, wallet.ErrUnsortedMultisigFormat
		}
		mock.GetAccountsFn = accountsInReverseOrder
		var gotIndex uint32 = 99
		mock.ExportDescriptorFn = func(accountIndex uint32) (string, error) {
			gotIndex = accountIndex
			return "wsh(multi(2,[fp/48h/1h/0h/2h]tpub...))#checksum", nil
		}
		m := NewSettingsModel(mock, nil)
		m.showDescriptorMenu = true

		model, _ := m.Update(keyRune('e'))
		updated := model.(SettingsModel)
		if gotIndex != 0 {
			t.Errorf("ExportDescriptor account index = %d, want 0", gotIndex)
		}
		path := filepath.Join(home, ".hax", "test-wallet_descriptor.txt")
		if _, err := os.Stat(path); err != nil {
			t.Errorf("descriptor file not written: %v", err)
		}
		if updated.copyMessage == "" {
			t.Error("expected copyMessage after fallback export")
		}
	})

	t.Run("single account behavior unchanged", func(t *testing.T) {
		mock := NewMockWalletManager()
		mock.GetAccountsFn = func() []wallet.AccountData {
			return []wallet.AccountData{{Index: 7, Name: "only"}}
		}
		var descriptorIndex, xpubIndex uint32 = 99, 99
		mock.ExportDescriptorFn = func(accountIndex uint32) (string, error) {
			descriptorIndex = accountIndex
			return "wpkh([fp/84h/1h/0h]tpub/0/*)#cs", nil
		}
		mock.GetExtendedPublicKeyFn = func(accountIndex uint32) (string, error) {
			xpubIndex = accountIndex
			return testXpub, nil
		}
		m := NewSettingsModel(mock, nil)

		model, _ := m.Update(keyRune('d'))
		if !model.(SettingsModel).showDescriptorMenu {
			t.Error("descriptor menu did not open")
		}
		if _, _ = m.Update(keyRune('c')); xpubIndex != 7 {
			t.Errorf("GetExtendedPublicKey account index = %d, want 7", xpubIndex)
		}
		if descriptorIndex != 7 {
			t.Errorf("ExportDescriptor account index = %d, want 7", descriptorIndex)
		}
	})

	t.Run("no accounts does not panic", func(t *testing.T) {
		mock := NewMockWalletManager()
		mock.IsMultisigFn = func() bool { return true }
		mock.ExportMultisigConfigFn = func() ([]byte, error) {
			return nil, wallet.ErrUnsortedMultisigFormat
		}
		mock.GetAccountsFn = func() []wallet.AccountData { return nil }
		calls := 0
		mock.ExportDescriptorFn = func(uint32) (string, error) {
			calls++
			return "", nil
		}
		mock.GetExtendedPublicKeyFn = func(uint32) (string, error) {
			calls++
			return "", nil
		}

		m := NewSettingsModel(mock, nil)
		model, _ := m.Update(keyRune('d'))
		if model.(SettingsModel).showDescriptorMenu {
			t.Error("descriptor menu opened with no accounts")
		}
		if _, _ = m.Update(keyRune('c')); calls != 0 {
			t.Errorf("wallet manager called %d times with no accounts", calls)
		}

		m.showDescriptorMenu = true
		model, _ = m.Update(keyRune('e'))
		if got := model.(SettingsModel).copyMessage; got != "Export failed: no accounts" {
			t.Errorf("copyMessage = %q, want Export failed: no accounts", got)
		}
		if calls != 0 {
			t.Errorf("wallet manager called %d times with no accounts", calls)
		}
	})
}
