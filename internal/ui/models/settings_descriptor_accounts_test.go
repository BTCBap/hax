package models

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/BTCBap/hax/internal/wallet"
)

func twoAccountDescriptorMock() (*MockWalletManager, []string, []string) {
	accounts := []wallet.AccountData{
		{Index: 0, Name: "Main", AddressType: "segwit_native"},
		{Index: 1, Name: "Legacy", AddressType: "legacy"},
	}
	descriptors := []string{
		"wpkh([0f056943/84h/1h/0h]" + testXpub + "/<0;1>/*)#8f3a2b1c",
		"pkh([0f056943/44h/1h/1h]" + testXpub + "/<0;1>/*)#1a2b3c4d",
	}
	urs := []string{"ur:crypto-output/taadmutaadmutaadm", "ur:crypto-output/taadmutaadmutaace"}

	mock := NewMockWalletManager()
	mock.GetAccountsFn = func() []wallet.AccountData { return accounts }
	mock.ExportDescriptorFn = func(accountIndex uint32) (string, error) {
		return descriptors[accountIndex], nil
	}
	mock.ExportDescriptorURForAccountFn = func(accountIndex uint32) (string, error) {
		return urs[accountIndex], nil
	}
	return mock, descriptors, urs
}

func TestSettingsDescriptorMenuSwitchesAccounts(t *testing.T) {
	mock, descriptors, urs := twoAccountDescriptorMock()
	m := NewSettingsModel(mock, nil)
	m.width, m.height = 80, 24

	model, _ := m.Update(keyRune('d'))
	updated := model.(SettingsModel)
	if !updated.showDescriptorMenu || updated.selectedAccountPos != 0 {
		t.Fatalf("menu open=%v pos=%d, want open at 0",
			updated.showDescriptorMenu, updated.selectedAccountPos)
	}
	if updated.descriptorText != descriptors[0] || updated.descriptorUR != urs[0] {
		t.Fatalf("account 0 export = %q / %q", updated.descriptorText, updated.descriptorUR)
	}
	view := ansi.Strip(updated.View())
	if !strings.Contains(view, "Account 1/2: Main (segwit_native)") {
		t.Fatalf("view lacks account indicator:\n%s", view)
	}
	if updated.descriptorQR.data != strings.ToUpper(urs[0]) {
		t.Fatalf("QR source = %q, want account 0 UR", updated.descriptorQR.data)
	}

	model, _ = updated.Update(keyCode(tea.KeyRight))
	updated = model.(SettingsModel)
	if updated.selectedAccountPos != 1 {
		t.Fatalf("selected position = %d, want 1", updated.selectedAccountPos)
	}
	if updated.descriptorText != descriptors[1] || updated.descriptorUR != urs[1] {
		t.Fatalf("account 1 export = %q / %q", updated.descriptorText, updated.descriptorUR)
	}
	view = ansi.Strip(updated.View())
	if !strings.Contains(view, "Account 2/2: Legacy (legacy)") {
		t.Fatalf("view lacks account 2 indicator:\n%s", view)
	}
	if updated.descriptorQR.data != strings.ToUpper(urs[1]) {
		t.Fatalf("QR source = %q, want account 1 UR", updated.descriptorQR.data)
	}

	// Right at the last account stays put.
	model, _ = updated.Update(keyCode(tea.KeyRight))
	updated = model.(SettingsModel)
	if updated.selectedAccountPos != 1 || updated.descriptorText != descriptors[1] {
		t.Fatalf("right past end changed account: pos=%d text=%q",
			updated.selectedAccountPos, updated.descriptorText)
	}

	model, _ = updated.Update(keyCode(tea.KeyLeft))
	updated = model.(SettingsModel)
	if updated.selectedAccountPos != 0 || updated.descriptorText != descriptors[0] ||
		updated.descriptorUR != urs[0] {
		t.Fatalf("left did not return to account 0: pos=%d text=%q ur=%q",
			updated.selectedAccountPos, updated.descriptorText, updated.descriptorUR)
	}
}

func TestSettingsDescriptorMenuExportAllAccounts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	mock, descriptors, _ := twoAccountDescriptorMock()
	mock.ExportAllDescriptorsFn = func() ([]wallet.AccountDescriptor, error) {
		return []wallet.AccountDescriptor{
			{Index: 0, Name: "Main", AddressType: "segwit_native", Descriptor: descriptors[0]},
			{Index: 1, Name: "Legacy", AddressType: "legacy", Descriptor: descriptors[1]},
		}, nil
	}

	m := NewSettingsModel(mock, nil)
	m.width, m.height = 80, 24
	model, _ := m.Update(keyRune('d'))
	updated := model.(SettingsModel)
	if !strings.Contains(ansi.Strip(updated.View()), "export all") {
		t.Fatal("multi-account help lacks export all")
	}

	model, _ = updated.Update(keyRune('a'))
	updated = model.(SettingsModel)
	path := filepath.Join(home, ".hax", "test-wallet_descriptors.txt")
	data, err := os.ReadFile(path) // #nosec G304 -- test reads a file it just wrote under t.TempDir()
	if err != nil {
		t.Fatalf("reading descriptor bundle: %v", err)
	}
	want := "# 0 Main (segwit_native)\n" + descriptors[0] +
		"\n\n# 1 Legacy (legacy)\n" + descriptors[1]
	if string(data) != want {
		t.Fatalf("bundle content:\n%s\nwant:\n%s", data, want)
	}
	if updated.copyMessage != "EXPORTED: "+path {
		t.Fatalf("copyMessage = %q, want EXPORTED path", updated.copyMessage)
	}
}

func TestSettingsDescriptorMenuSingleAccountLayout(t *testing.T) {
	descriptor := "wpkh([0f056943/84h/1h/0h]" + testXpub + "/<0;1>/*)#8f3a2b1c"
	urStr := "ur:crypto-output/taadmutaadmutaadm"

	single := NewMockWalletManager()
	single.GetAccountsFn = func() []wallet.AccountData {
		return []wallet.AccountData{{Index: 0, Name: "Main", AddressType: "segwit_native"}}
	}
	single.ExportDescriptorFn = func(uint32) (string, error) { return descriptor, nil }
	single.ExportDescriptorURForAccountFn = func(uint32) (string, error) { return urStr, nil }

	for _, size := range [][2]int{{80, 24}, {120, 40}} {
		singleModel := NewSettingsModel(single, nil)
		singleModel.width, singleModel.height = size[0], size[1]
		model, _ := singleModel.Update(keyRune('d'))
		singleView := ansi.Strip(model.(SettingsModel).View())

		multi, _, _ := twoAccountDescriptorMock()
		multi.ExportDescriptorFn = func(uint32) (string, error) { return descriptor, nil }
		multi.ExportDescriptorURForAccountFn = func(uint32) (string, error) { return urStr, nil }
		multiModel := NewSettingsModel(multi, nil)
		multiModel.width, multiModel.height = size[0], size[1]
		model, _ = multiModel.Update(keyRune('d'))
		multiView := ansi.Strip(model.(SettingsModel).View())

		singleLines := len(strings.Split(singleView, "\n"))
		multiLines := len(strings.Split(multiView, "\n"))
		if singleLines != multiLines {
			t.Fatalf("%dx%d: single menu has %d lines, multi has %d",
				size[0], size[1], singleLines, multiLines)
		}
		if strings.Contains(singleView, "Account ") {
			t.Fatalf("%dx%d: single-account menu shows an account line:\n%s",
				size[0], size[1], singleView)
		}
		if strings.Contains(singleView, "export all") {
			t.Fatalf("%dx%d: single-account help shows export all", size[0], size[1])
		}
		if !strings.Contains(multiView, "Account 1/2: Main (segwit_native)") {
			t.Fatalf("%dx%d: multi-account menu lacks account line:\n%s",
				size[0], size[1], multiView)
		}
	}
}
