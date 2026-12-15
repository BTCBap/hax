package models

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/wallet"
)

type switchWalletFixture struct {
	mock       *MockWalletManager
	current    string
	unlocked   bool
	lockedOnce int
	aAddr      string
	bAddr      string
	aTxID      string
	bTxID      string
	aTx        api.Transaction
	bTx        api.Transaction
	aState     wallet.WalletStateSnapshot
	bState     wallet.WalletStateSnapshot
	aFees      *api.FeeEstimates
	bFees      *api.FeeEstimates
}

func newSwitchWalletFixture() *switchWalletFixture {
	f := &switchWalletFixture{
		aAddr: "tb1q" + "aaaa" + "zzay" + strings.Repeat("a", 32) + "aaaa",
		bAddr: "tb1q" + "bbbb" + "wwbz" + strings.Repeat("b", 32) + "bbbb",
		aTxID: strings.Repeat("a", 64),
		bTxID: strings.Repeat("b", 64),
	}
	f.aFees = &api.FeeEstimates{FastestFee: 111, HalfHourFee: 110, HourFee: 109, EconomyFee: 108, MinimumFee: 107}
	f.bFees = &api.FeeEstimates{FastestFee: 222, HalfHourFee: 221, HourFee: 220, EconomyFee: 219, MinimumFee: 218}
	f.aTx = api.Transaction{
		TxID: f.aTxID, Version: 2, Size: 140, Weight: 560, Fee: 100,
		Vin:    []api.Vin{{Prevout: &api.Vout{ScriptpubkeyAddress: "external-a", Value: 110000}}},
		Vout:   []api.Vout{{ScriptpubkeyAddress: f.aAddr, Value: 100000}},
		Status: api.Status{Confirmed: true, BlockHeight: 800000, BlockTime: 1700000000},
	}
	f.bTx = api.Transaction{
		TxID: f.bTxID, Version: 2, Size: 141, Weight: 564, Fee: 101,
		Vin:    []api.Vin{{Prevout: &api.Vout{ScriptpubkeyAddress: "external-b", Value: 210000}}},
		Vout:   []api.Vout{{ScriptpubkeyAddress: f.bAddr, Value: 200000}},
		Status: api.Status{Confirmed: true, BlockHeight: 800001, BlockTime: 1700003600},
	}
	f.aState = wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		BlockHeight:  800000,
		Balance:      100000,
		Transactions: []api.Transaction{f.aTx},
		UTXOs: []api.UTXO{{
			TxID: f.aTxID, Vout: 0, Value: 100000,
			Status: api.Status{Confirmed: true, BlockHeight: 800000},
		}},
		FeeEstimates: f.aFees,
	}
	f.bState = wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		BlockHeight:  800001,
		Balance:      200000,
		Transactions: []api.Transaction{f.bTx},
		UTXOs: []api.UTXO{{
			TxID: f.bTxID, Vout: 0, Value: 200000,
			Status: api.Status{Confirmed: true, BlockHeight: 800001},
		}},
		FeeEstimates: f.bFees,
	}

	m := NewMockWalletManager()
	f.mock = m
	f.current = "wallet-a"
	f.unlocked = true

	m.IsUnlockedFn = func() bool { return f.unlocked }
	m.GetWalletNameFn = func() string { return f.current }
	m.LockWalletFn = func() {
		f.lockedOnce++
		f.unlocked = false
		f.current = ""
		m.Frozen = nil
	}
	m.UnlockWalletFn = func(name, password string) error {
		if password != "secret" {
			return fmt.Errorf("invalid password")
		}
		f.unlocked = true
		f.current = name
		if name == "wallet-b" {
			m.Frozen = map[string]bool{}
		}
		return nil
	}
	m.ListWalletsFn = func() ([]string, error) {
		return []string{"wallet-a", "wallet-b"}, nil
	}
	m.GetStateFn = func() wallet.WalletStateSnapshot {
		switch f.current {
		case "wallet-a":
			return f.aState
		case "wallet-b":
			return f.bState
		default:
			return wallet.WalletStateSnapshot{Status: wallet.SyncStatusDisconnected}
		}
	}
	m.GetAccountsFn = func() []wallet.AccountData {
		switch f.current {
		case "wallet-a":
			return []wallet.AccountData{{
				Index:       0,
				Name:        "Alpha Account",
				AddressType: "segwit_native",
				Addresses: []wallet.AddressData{{
					Index: 0, Address: f.aAddr, Path: "m/84'/1'/0'/0/0", Used: true,
				}},
				Labels: map[string]string{f.aAddr: "alpha-addr"},
			}}
		case "wallet-b":
			return []wallet.AccountData{{
				Index:       0,
				Name:        "Bravo Account",
				AddressType: "segwit_native",
				Addresses: []wallet.AddressData{{
					Index: 0, Address: f.bAddr, Path: "m/84'/1'/0'/0/0", Used: true,
				}},
				Labels: map[string]string{f.bAddr: "bravo-addr"},
			}}
		default:
			return nil
		}
	}
	m.GetTransactionsFn = func(uint32) ([]api.Transaction, error) {
		switch f.current {
		case "wallet-a":
			return []api.Transaction{f.aTx}, nil
		case "wallet-b":
			return []api.Transaction{f.bTx}, nil
		default:
			return nil, nil
		}
	}
	m.GetTransactionLabelFn = func(txid string) string {
		switch txid {
		case f.aTxID:
			return "alpha-tx"
		case f.bTxID:
			return "bravo-tx"
		default:
			return ""
		}
	}
	m.GetAddressLabelFn = func(addr string) string {
		switch addr {
		case f.aAddr:
			return "alpha-addr"
		case f.bAddr:
			return "bravo-addr"
		default:
			return ""
		}
	}
	m.GetCurrentReceiveAddrFn = func(uint32) (string, string, uint32, error) {
		switch f.current {
		case "wallet-a":
			return f.aAddr, "m/84'/1'/0'/0/0", 0, nil
		case "wallet-b":
			return f.bAddr, "m/84'/1'/0'/0/0", 0, nil
		default:
			return "", "", 0, fmt.Errorf("wallet is locked")
		}
	}
	m.GetFeeEstimatesFn = func() (*api.FeeEstimates, error) {
		if f.current == "wallet-b" {
			return f.bFees, nil
		}
		return f.aFees, nil
	}
	return f
}

func newSwitchRoot(t *testing.T, f *switchWalletFixture) RootModel {
	t.Helper()
	cm, err := config.NewConfigManager(t.TempDir())
	if err != nil {
		t.Fatalf("config manager: %v", err)
	}
	r := NewRootModel(f.mock, cm)
	model, _ := r.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
	return model.(RootModel)
}

func navigateSwitchRoot(t *testing.T, r RootModel, target AppState) RootModel {
	t.Helper()
	model, _ := r.Update(NavigateMsg{Target: target})
	r = model.(RootModel)
	if r.state != target {
		t.Fatalf("state = %v, want %v", r.state, target)
	}
	return r
}

func assertNoAMarkers(t *testing.T, screen, plain string, f *switchWalletFixture) {
	t.Helper()
	markers := []string{
		f.aTxID,
		f.aTxID[:12],
		"alpha-tx",
		"alpha-addr",
		"wallet-a",
		"Alpha Account",
		f.aAddr[8:12],
		f.aAddr[:8],
		"aaaa",
	}
	for _, marker := range markers {
		if strings.Contains(plain, marker) {
			t.Errorf("%s shows wallet A marker %q:\n%s", screen, marker, plain)
		}
	}
}

func openWalletAPopulated(t *testing.T, f *switchWalletFixture) RootModel {
	t.Helper()
	r := newSwitchRoot(t, f)
	r = navigateSwitchRoot(t, r, StateMainDashboard)
	sessionA := f.mock.WalletSession()
	model, _ := r.Update(StateChangedMsg{State: f.aState, Session: sessionA})
	r = model.(RootModel)

	dash := stripANSI(r.mainDashboardModel.View())
	for _, want := range []string{"wallet-a", "0.00100000 BTC", "111 sat/vB"} {
		if !strings.Contains(dash, want) {
			t.Fatalf("wallet A dashboard missing %q:\n%s", want, dash)
		}
	}

	r = navigateSwitchRoot(t, r, StateTransactionHistory)
	model, _ = r.Update(TransactionsMsg{
		Transactions: []api.Transaction{f.aTx}, BlockHeight: 800000, Session: sessionA,
	})
	r = model.(RootModel)
	history := stripANSI(r.transactionHistoryModel.View())
	for _, want := range []string{"alpha-tx", f.aTxID} {
		if !strings.Contains(history, want) {
			t.Fatalf("wallet A history missing %q:\n%s", want, history)
		}
	}

	r = navigateSwitchRoot(t, r, StateAddresses)
	model, _ = r.Update(AddressesInitMsg{})
	r = model.(RootModel)
	addresses := stripANSI(r.addressesModel.View())
	for _, want := range []string{"alpha-addr", f.aAddr[8:12], f.aAddr[:8]} {
		if !strings.Contains(addresses, want) {
			t.Fatalf("wallet A addresses missing %q:\n%s", want, addresses)
		}
	}

	f.mock.Frozen = map[string]bool{fmt.Sprintf("%s:0", f.aTxID): true}
	r = navigateSwitchRoot(t, r, StateUTXOs)
	model, _ = r.Update(UTXOsInitMsg{})
	r = model.(RootModel)
	utxos := stripANSI(r.utxosModel.View())
	for _, want := range []string{"alpha-tx", "❄", "aaaa"} {
		if !strings.Contains(utxos, want) {
			t.Fatalf("wallet A utxos missing %q:\n%s", want, utxos)
		}
	}

	return navigateSwitchRoot(t, r, StateMainDashboard)
}

func unlockSwitchRootToWalletB(t *testing.T, r RootModel, f *switchWalletFixture) RootModel {
	t.Helper()
	sessionB := f.mock.WalletSession()

	um := asUnlockModel(r.unlockModel)
	listMsg, ok := extractMsg(um.fetchWalletList()).(WalletListMsg)
	if !ok {
		t.Fatal("unlock screen did not produce a wallet list")
	}
	if listMsg.Session != sessionB {
		t.Fatalf("wallet list session = %d, want %d", listMsg.Session, sessionB)
	}
	model, _ := r.Update(listMsg)
	r = model.(RootModel)
	um = asUnlockModel(r.unlockModel)
	if um.walletName != "" || !um.showsWalletSelection() {
		t.Fatalf("wallet selection not forced: name=%q selection=%v", um.walletName, um.showsWalletSelection())
	}

	model, _ = r.Update(keyRune('j'))
	r = model.(RootModel)
	um = asUnlockModel(r.unlockModel)
	if um.selectedWallet != 1 {
		t.Fatalf("selected wallet index = %d, want 1", um.selectedWallet)
	}
	model, _ = r.Update(keyCode(tea.KeyEnter))
	r = model.(RootModel)
	um = asUnlockModel(r.unlockModel)
	if um.walletName != "wallet-b" || !um.passwordInput.Focused() {
		t.Fatalf("wallet B not selected: name=%q focused=%v", um.walletName, um.passwordInput.Focused())
	}
	for _, ch := range "secret" {
		model, _ = r.Update(keyRune(ch))
		r = model.(RootModel)
	}
	model, _ = r.Update(keyCode(tea.KeyEnter))
	r = model.(RootModel)
	um = asUnlockModel(r.unlockModel)
	if !um.unlocking {
		t.Fatal("unlock did not start")
	}
	unlockMsg, ok := extractMsg(um.unlockWallet()).(UnlockResultMsg)
	if !ok || !unlockMsg.Success {
		t.Fatalf("unlock command returned %#v", unlockMsg)
	}
	if unlockMsg.Session != sessionB {
		t.Fatalf("unlock result session = %d, want %d", unlockMsg.Session, sessionB)
	}
	model, _ = r.Update(unlockMsg)
	r = model.(RootModel)

	um = asUnlockModel(r.unlockModel)
	syncMsg, ok := extractMsg(um.syncAddresses()).(SyncResultMsg)
	if !ok || !syncMsg.Success {
		t.Fatalf("sync command returned %#v", syncMsg)
	}
	if syncMsg.Session != sessionB {
		t.Fatalf("sync result session = %d, want %d", syncMsg.Session, sessionB)
	}
	model, cmd := r.Update(syncMsg)
	r = model.(RootModel)
	nav, ok := findMsgOfType[NavigateMsg](collectMsgs(cmd))
	if !ok || nav.Target != StateMainDashboard {
		t.Fatalf("sync did not navigate to dashboard: %#v", nav)
	}
	model, _ = r.Update(nav)
	r = model.(RootModel)
	if r.state != StateMainDashboard {
		t.Fatalf("state = %v, want dashboard", r.state)
	}

	model, _ = r.Update(StateChangedMsg{State: f.bState, Session: sessionB})
	r = model.(RootModel)
	return r
}

func TestSwitchWallet_HotkeyLocksDropsAndShowsWalletList(t *testing.T) {
	f := newSwitchWalletFixture()
	r := newSwitchRoot(t, f)
	r = navigateSwitchRoot(t, r, StateMainDashboard)
	sessionA := f.mock.WalletSession()
	oldStop, oldGen := r.listenStop, r.listenGen
	r.listenerStarted = true

	model, cmd := r.Update(keyRune('L'))
	r = model.(RootModel)
	if cmd == nil {
		t.Fatal("switch wallet returned no command")
	}
	if f.lockedOnce != 1 || f.unlocked {
		t.Fatalf("wallet not locked: lockedOnce=%d unlocked=%v", f.lockedOnce, f.unlocked)
	}
	if r.state != StateUnlock {
		t.Fatalf("state = %v, want unlock", r.state)
	}
	for name, model := range map[string]screenModel{
		"mainDashboard":      r.mainDashboardModel,
		"receive":            r.receiveModel,
		"send":               r.sendModel,
		"transactionHistory": r.transactionHistoryModel,
		"addresses":          r.addressesModel,
		"utxos":              r.utxosModel,
		"fees":               r.feesModel,
		"settings":           r.settingsModel,
		"help":               r.helpModel,
		"walletSetup":        r.walletSetupModel,
		"connectionSetup":    r.connectionSetupModel,
	} {
		if model != nil {
			t.Errorf("%s model was not dropped", name)
		}
	}
	if f.mock.WalletSession() != sessionA+1 {
		t.Fatalf("session = %d, want %d", f.mock.WalletSession(), sessionA+1)
	}
	select {
	case <-oldStop:
	default:
		t.Fatal("old notification listener was not stopped")
	}
	if r.listenGen != oldGen+1 || r.listenerStarted {
		t.Fatalf("listener state gen=%d started=%v, want gen %d stopped", r.listenGen, r.listenerStarted, oldGen+1)
	}
	if r.listenStop == nil || r.listenStop == oldStop {
		t.Fatal("listener stop channel was not replaced")
	}

	um := asUnlockModel(r.unlockModel)
	if !um.forceSelection || um.preferredWallet != "" || um.walletName != "" {
		t.Fatalf("unlock selection state: force=%v preferred=%q name=%q", um.forceSelection, um.preferredWallet, um.walletName)
	}
	if um.notice != "Wallet locked. Choose a wallet." {
		t.Fatalf("notice = %q", um.notice)
	}
	if um.passwordInput.Focused() {
		t.Fatal("password input must not be focused before wallet selection")
	}

	listMsg, ok := extractMsg(um.fetchWalletList()).(WalletListMsg)
	if !ok {
		t.Fatal("wallet list command failed")
	}
	if listMsg.Session != f.mock.WalletSession() {
		t.Fatalf("wallet list session = %d, want %d", listMsg.Session, f.mock.WalletSession())
	}
	model, _ = r.Update(listMsg)
	r = model.(RootModel)
	um = asUnlockModel(r.unlockModel)
	if um.walletName != "" || !um.showsWalletSelection() || um.passwordInput.Focused() {
		t.Fatalf("wallet list did not clear preselection: name=%q selection=%v focused=%v",
			um.walletName, um.showsWalletSelection(), um.passwordInput.Focused())
	}
	plain := stripANSI(r.renderContent())
	for _, want := range []string{"Wallet locked. Choose a wallet.", "Select a wallet:", "wallet-a", "wallet-b"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("unlock view missing %q:\n%s", want, plain)
		}
	}
	assertFits(t, r.renderContent(), 80)
}

func TestSwitchWallet_HotkeyIgnoredWhenUnavailableOrTyping(t *testing.T) {
	tests := []struct {
		name    string
		want    AppState
		prepare func(t *testing.T, f *switchWalletFixture) RootModel
	}{
		{
			name: "splash",
			want: StateSplash,
			prepare: func(t *testing.T, f *switchWalletFixture) RootModel {
				return newSwitchRoot(t, f)
			},
		},
		{
			name: "unlock",
			want: StateUnlock,
			prepare: func(t *testing.T, f *switchWalletFixture) RootModel {
				return navigateSwitchRoot(t, newSwitchRoot(t, f), StateUnlock)
			},
		},
		{
			name: "wallet setup",
			want: StateWalletSetup,
			prepare: func(t *testing.T, f *switchWalletFixture) RootModel {
				return navigateSwitchRoot(t, newSwitchRoot(t, f), StateWalletSetup)
			},
		},
		{
			name: "send address input",
			want: StateSend,
			prepare: func(t *testing.T, f *switchWalletFixture) RootModel {
				r := navigateSwitchRoot(t, newSwitchRoot(t, f), StateSend)
				if !modelCapturesTextInput(r.getActiveModel()) {
					t.Fatal("send address step should capture text input")
				}
				return r
			},
		},
		{
			name: "settings label import input",
			want: StateSettings,
			prepare: func(t *testing.T, f *switchWalletFixture) RootModel {
				r := navigateSwitchRoot(t, newSwitchRoot(t, f), StateSettings)
				model, _ := r.Update(keyRunes("l"))
				r = model.(RootModel)
				if !modelCapturesTextInput(r.getActiveModel()) {
					t.Fatal("label import should capture text input")
				}
				return r
			},
		},
		{
			name: "send broadcasting",
			want: StateSend,
			prepare: func(t *testing.T, f *switchWalletFixture) RootModel {
				r := navigateSwitchRoot(t, newSwitchRoot(t, f), StateSend)
				r.sendModel = newBroadcastingSend(f.mock)
				if modelCapturesTextInput(r.getActiveModel()) {
					t.Fatal("broadcast guard should be tested without a text input")
				}
				return r
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newSwitchWalletFixture()
			r := tc.prepare(t, f)
			beforeNotice := ""
			beforePreferred := ""
			beforeForce := false
			if um, ok := activeUnlockModel(r); ok {
				beforeNotice = um.notice
				beforePreferred = um.preferredWallet
				beforeForce = um.forceSelection
			}

			model, _ := r.Update(keyRune('L'))
			r = model.(RootModel)
			if f.lockedOnce != 0 || !f.unlocked {
				t.Fatalf("switch locked wallet: lockedOnce=%d unlocked=%v", f.lockedOnce, f.unlocked)
			}
			if r.state != tc.want {
				t.Fatalf("state = %v, want %v", r.state, tc.want)
			}
			if um, ok := activeUnlockModel(r); ok {
				if um.notice != beforeNotice || um.preferredWallet != beforePreferred || um.forceSelection != beforeForce {
					t.Fatal("unlock selection state changed while hotkey was blocked")
				}
			}
		})
	}
}

func activeUnlockModel(r RootModel) (UnlockModel, bool) {
	if r.unlockModel == nil {
		return UnlockModel{}, false
	}
	switch um := r.unlockModel.(type) {
	case UnlockModel:
		return um, true
	case *UnlockModel:
		return *um, true
	default:
		return UnlockModel{}, false
	}
}

func newBroadcastingSend(w *MockWalletManager) SendModel {
	sm := NewSendModel(w, 0, nil)
	sm.step = SendStepBroadcasting
	sm.width = 80
	sm.height = 24
	return sm
}

func TestSwitchWallet_SettingsRowTriggersSwitch(t *testing.T) {
	f := newSwitchWalletFixture()
	r := newSwitchRoot(t, f)
	r = navigateSwitchRoot(t, r, StateSettings)
	view := stripANSI(r.settingsModel.View())
	if !strings.Contains(view, "Switch wallet") {
		t.Fatalf("settings view missing switch wallet row:\n%s", view)
	}
	if !strings.Contains(view, "L") {
		t.Fatalf("settings view missing switch wallet hotkey:\n%s", view)
	}

	model, _ := r.Update(keyRune('L'))
	r = model.(RootModel)
	if f.lockedOnce != 1 || r.state != StateUnlock {
		t.Fatalf("settings hotkey did not switch: lockedOnce=%d state=%v", f.lockedOnce, r.state)
	}

	f2 := newSwitchWalletFixture()
	settings := NewSettingsModel(f2.mock, nil)
	settings.width = 80
	settings.height = 24
	settingsView := settings.View()
	assertFits(t, settingsView, 80)
	if !strings.Contains(stripANSI(settingsView), "Switch wallet") {
		t.Fatal("standalone settings view missing switch wallet row")
	}
	if !strings.Contains(stripANSI(settingsView), "L") {
		t.Fatal("standalone settings view missing switch wallet hotkey")
	}
	_, cmd := settings.Update(keyRune('L'))
	if msg := extractMsg(cmd); msg == nil {
		t.Fatal("settings switch wallet row returned no message")
	} else if _, ok := msg.(SwitchWalletMsg); !ok {
		t.Fatalf("settings switch wallet row returned %T, want SwitchWalletMsg", msg)
	}

	r2 := newSwitchRoot(t, f2)
	r2 = navigateSwitchRoot(t, r2, StateSettings)
	model, _ = r2.Update(SwitchWalletMsg{})
	r2 = model.(RootModel)
	if f2.lockedOnce != 1 || r2.state != StateUnlock {
		t.Fatalf("SwitchWalletMsg did not switch: lockedOnce=%d state=%v", f2.lockedOnce, r2.state)
	}
}

func TestSwitchWallet_WalletBSeesOnlyItsOwnData(t *testing.T) {
	f := newSwitchWalletFixture()
	r := openWalletAPopulated(t, f)
	sessionA := f.mock.WalletSession()

	model, _ := r.Update(keyRune('L'))
	r = model.(RootModel)
	if f.lockedOnce != 1 || r.state != StateUnlock {
		t.Fatalf("switch failed: lockedOnce=%d state=%v", f.lockedOnce, r.state)
	}
	if len(f.mock.Frozen) != 0 {
		t.Fatalf("wallet A frozen coins survived lock: %v", f.mock.Frozen)
	}

	r = unlockSwitchRootToWalletB(t, r, f)
	sessionB := f.mock.WalletSession()
	if sessionB <= sessionA {
		t.Fatalf("session did not advance across switch: A=%d B=%d", sessionA, sessionB)
	}

	dash := stripANSI(r.mainDashboardModel.View())
	for _, want := range []string{"wallet-b", "0.00200000 BTC", "222 sat/vB", "800001"} {
		if !strings.Contains(dash, want) {
			t.Fatalf("wallet B dashboard missing %q:\n%s", want, dash)
		}
	}
	if strings.Contains(dash, "0.00100000") || strings.Contains(dash, "111 sat/vB") || strings.Contains(dash, "800000") {
		t.Fatalf("wallet B dashboard shows wallet A state:\n%s", dash)
	}
	assertNoAMarkers(t, "dashboard", dash, f)

	r = navigateSwitchRoot(t, r, StateTransactionHistory)
	model, _ = r.Update(TransactionsMsg{
		Transactions: []api.Transaction{f.bTx}, BlockHeight: 800001, Session: sessionB,
	})
	r = model.(RootModel)
	history := stripANSI(r.transactionHistoryModel.View())
	for _, want := range []string{"bravo-tx", f.bTxID} {
		if !strings.Contains(history, want) {
			t.Fatalf("wallet B history missing %q:\n%s", want, history)
		}
	}
	assertNoAMarkers(t, "history", history, f)

	r = navigateSwitchRoot(t, r, StateAddresses)
	model, _ = r.Update(AddressesInitMsg{})
	r = model.(RootModel)
	addresses := stripANSI(r.addressesModel.View())
	for _, want := range []string{"bravo-addr", f.bAddr[8:12], f.bAddr[:8]} {
		if !strings.Contains(addresses, want) {
			t.Fatalf("wallet B addresses missing %q:\n%s", want, addresses)
		}
	}
	assertNoAMarkers(t, "addresses", addresses, f)

	r = navigateSwitchRoot(t, r, StateUTXOs)
	model, _ = r.Update(UTXOsInitMsg{})
	r = model.(RootModel)
	utxos := stripANSI(r.utxosModel.View())
	for _, want := range []string{"bravo-tx", "bbbb"} {
		if !strings.Contains(utxos, want) {
			t.Fatalf("wallet B UTXOs missing %q:\n%s", want, utxos)
		}
	}
	if strings.Contains(utxos, "❄") {
		t.Fatalf("wallet A frozen flag leaked into wallet B UTXOs:\n%s", utxos)
	}
	assertNoAMarkers(t, "utxos", utxos, f)

	r = navigateSwitchRoot(t, r, StateSettings)
	settings := stripANSI(r.settingsModel.View())
	if !strings.Contains(settings, "wallet-b") {
		t.Fatalf("wallet B settings missing wallet name:\n%s", settings)
	}
	assertNoAMarkers(t, "settings", settings, f)
}

func TestSwitchWallet_StaleResultsFromWalletAIgnored(t *testing.T) {
	f := newSwitchWalletFixture()
	r := openWalletAPopulated(t, f)
	sessionA := f.mock.WalletSession()

	model, _ := r.Update(keyRune('L'))
	r = model.(RootModel)
	r = unlockSwitchRootToWalletB(t, r, f)
	sessionB := f.mock.WalletSession()
	if sessionA == sessionB {
		t.Fatal("wallet session did not change")
	}

	baseline := stripANSI(r.mainDashboardModel.View())
	stale := []struct {
		name string
		msg  tea.Msg
	}{
		{"state changed", StateChangedMsg{State: f.aState, Session: sessionA}},
		{"balance", BalanceMsg{Balance: 99999999, Session: sessionA}},
		{"transactions", TransactionsMsg{Transactions: []api.Transaction{f.aTx}, BlockHeight: 800000, Session: sessionA}},
		{"post broadcast refresh", PostBroadcastRefreshDoneMsg{BalanceChange: -555555, State: f.aState, Session: sessionA}},
		{"balance change", BalanceChangeMsg{Change: -555555, State: f.aState, Gen: r.listenGen, Session: sessionA}},
		{"fee estimates", FeeEstimatesMsg{Estimates: f.aFees, Session: sessionA}},
		{"utxos", UTXOsMsg{UTXOs: f.aState.UTXOs, Session: sessionA}},
		{"connection diagnostics", ConnectionDiagnosticsMsg{Session: sessionA}},
		{"sync result", SyncResultMsg{Success: true, Session: sessionA}},
		{"unlock result", UnlockResultMsg{Success: true, Session: sessionA}},
		{"wallet list", WalletListMsg{Wallets: []string{"wallet-a"}, Session: sessionA}},
		{"address generated", AddressGeneratedMsg{Address: f.aAddr, Balance: 100000, Session: sessionA}},
		{"hwi verify", HWIVerifyMsg{Session: sessionA}},
		{"qr frame tick", QRFrameTickMsg{Session: sessionA}},
	}
	for _, tc := range stale {
		out, cmd := r.Update(tc.msg)
		r = out.(RootModel)
		if cmd != nil {
			t.Errorf("%s: stale message produced a command", tc.name)
		}
		if r.state != StateMainDashboard {
			t.Fatalf("%s: state = %v, want dashboard", tc.name, r.state)
		}
		view := stripANSI(r.mainDashboardModel.View())
		if view != baseline {
			t.Errorf("%s: stale message changed dashboard view:\nbefore:\n%s\nafter:\n%s", tc.name, baseline, view)
		}
	}
	dash := stripANSI(r.mainDashboardModel.View())
	if strings.Contains(dash, "0.99999999") {
		t.Fatalf("stale balance applied to dashboard:\n%s", dash)
	}
	assertNoAMarkers(t, "dashboard after stale messages", dash, f)

	r = navigateSwitchRoot(t, r, StateTransactionHistory)
	model, _ = r.Update(TransactionsMsg{
		Transactions: []api.Transaction{f.bTx}, BlockHeight: 800001, Session: sessionB,
	})
	r = model.(RootModel)
	historyBaseline := stripANSI(r.transactionHistoryModel.View())
	if !strings.Contains(historyBaseline, "bravo-tx") || !strings.Contains(historyBaseline, f.bTxID) {
		t.Fatalf("wallet B history not populated:\n%s", historyBaseline)
	}
	out, cmd := r.Update(TransactionsMsg{
		Transactions: []api.Transaction{f.aTx}, BlockHeight: 800000, Session: sessionA,
	})
	r = out.(RootModel)
	if cmd != nil {
		t.Error("stale transactions message produced a command")
	}
	historyAfter := stripANSI(r.transactionHistoryModel.View())
	if historyAfter != historyBaseline {
		t.Errorf("stale transactions changed history:\nbefore:\n%s\nafter:\n%s", historyBaseline, historyAfter)
	}
	assertNoAMarkers(t, "history after stale transactions", historyAfter, f)
}
