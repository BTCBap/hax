package models

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/wallet"
)

func newTestDashboard(t *testing.T) (MainDashboardModel, *MockWalletManager) {
	t.Helper()
	mock := NewMockWalletManager()
	mock.IsUnlockedFn = func() bool { return true }
	mock.GetCachedBalanceFn = func() (api.Satoshi, bool) { return 100000, true }
	m := NewMainDashboardModel(mock, nil)
	m.width = 120
	m.height = 40
	return m, mock
}

func TestDashboard_InitialState(t *testing.T) {
	m, _ := newTestDashboard(t)
	if !m.loading {
		t.Error("expected loading=true initially")
	}
	if m.cursor != 0 {
		t.Errorf("expected cursor=0, got %d", m.cursor)
	}
}

func TestDashboard_Init_FetchesBalance(t *testing.T) {
	m, _ := newTestDashboard(t)
	cmd := m.Init()
	msgs := collectMsgs(cmd)

	// Should produce a BalanceMsg from fetchBalance
	if !containsMsgOfType[BalanceMsg](msgs) {
		t.Error("Init should produce a BalanceMsg")
	}
	bal, found := findMsgOfType[BalanceMsg](msgs)
	if found && bal.Err != nil {
		t.Errorf("unexpected error in BalanceMsg: %v", bal.Err)
	}
	if found && bal.Balance != 100000 {
		t.Errorf("expected balance 100000, got %d", bal.Balance)
	}
}

func TestDashboard_BalanceMsg_UpdatesBalance(t *testing.T) {
	m, _ := newTestDashboard(t)
	model, _ := m.Update(BalanceMsg{Balance: 250000, Err: nil})
	updated := model.(MainDashboardModel)
	if updated.balance != 250000 {
		t.Errorf("expected balance=250000, got %d", updated.balance)
	}
	if !updated.balanceLoaded {
		t.Error("expected balanceLoaded=true")
	}
	if updated.loading {
		t.Error("expected loading=false after BalanceMsg")
	}
}

func TestDashboard_StateChangedMsg_UpdatesBalance(t *testing.T) {
	m, mock := newTestDashboard(t)
	// Set mock state to return synced status
	mock.GetStateFn = func() wallet.WalletStateSnapshot {
		return wallet.WalletStateSnapshot{
			Status:      wallet.SyncStatusSynced,
			Balance:     500000,
			BlockHeight: 12345,
		}
	}

	model, _ := m.Update(StateChangedMsg{
		State: wallet.WalletStateSnapshot{
			Status:      wallet.SyncStatusSynced,
			Balance:     500000,
			BlockHeight: 12345,
		},
	})
	updated := model.(MainDashboardModel)
	if updated.balance != 500000 {
		t.Errorf("expected balance=500000, got %d", updated.balance)
	}
	if updated.blockHeight != 12345 {
		t.Errorf("expected blockHeight=12345, got %d", updated.blockHeight)
	}
}

func TestDashboard_KeyNavigation(t *testing.T) {
	tests := []struct {
		key    string
		target AppState
	}{
		{"r", StateReceive},
		{"s", StateSend},
		{"h", StateTransactionHistory},
		{"a", StateAddresses},
		{"u", StateUTXOs},
		{"t", StateSettings},
		{"?", StateHelp},
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			m, _ := newTestDashboard(t)
			_, cmd := m.Update(keyRunes(tt.key))
			assertNavigatesTo(t, cmd, tt.target)
		})
	}
}

func TestDashboard_ArrowNavigation(t *testing.T) {
	m, _ := newTestDashboard(t)

	// Start at 0, go down
	model, _ := m.Update(keyCode(tea.KeyDown))
	updated := model.(MainDashboardModel)
	if updated.cursor != 1 {
		t.Errorf("expected cursor=1 after down, got %d", updated.cursor)
	}

	// Go up back to 0
	model, _ = updated.Update(keyCode(tea.KeyUp))
	updated = model.(MainDashboardModel)
	if updated.cursor != 0 {
		t.Errorf("expected cursor=0 after up, got %d", updated.cursor)
	}

	// Up at 0 stays at 0
	model, _ = updated.Update(keyCode(tea.KeyUp))
	updated = model.(MainDashboardModel)
	if updated.cursor != 0 {
		t.Errorf("expected cursor=0 (clamped), got %d", updated.cursor)
	}
}

func TestDashboard_EnterSelectsMenuItem(t *testing.T) {
	m, _ := newTestDashboard(t)

	// Move cursor to item 2 (History)
	model, _ := m.Update(keyCode(tea.KeyDown))
	model, _ = model.Update(keyCode(tea.KeyDown))

	// Press enter
	_, cmd := model.Update(keyCode(tea.KeyEnter))
	assertNavigatesTo(t, cmd, StateTransactionHistory)
}

func TestDashboard_Quit(t *testing.T) {
	m, _ := newTestDashboard(t)
	_, cmd := m.Update(keyRunes("q"))
	if cmd == nil {
		t.Fatal("expected a quit command")
	}
	msg := extractMsg(cmd)
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected tea.QuitMsg, got %T", msg)
	}
}

func TestDashboard_View_ShowsWalletName(t *testing.T) {
	m, mock := newTestDashboard(t)
	mock.GetWalletNameFn = func() string { return "my-test-wallet" }
	m.balanceLoaded = true

	view := m.View()
	if !strings.Contains(view, "my-test-wallet") {
		t.Error("View should display the wallet name")
	}
}

func TestDashboard_View_ShowsMenu(t *testing.T) {
	m, _ := newTestDashboard(t)
	view := m.View()
	if !strings.Contains(view, "Receive") {
		t.Error("View should display Receive menu option")
	}
	if !strings.Contains(view, "Send") {
		t.Error("View should display Send menu option")
	}
	if !strings.Contains(view, "History") {
		t.Error("View should display History menu option")
	}
}

func TestDashboard_View_ShowsMultisigIndicator(t *testing.T) {
	m, mock := newTestDashboard(t)
	mock.IsMultisigFn = func() bool { return true }
	mock.GetMultisigConfigFn = func() *wallet.MultisigWalletConfig {
		return &wallet.MultisigWalletConfig{M: 2, N: 3}
	}
	m.balanceLoaded = true

	view := m.View()
	if !strings.Contains(view, "2-of-3") {
		t.Error("View should show multisig indicator")
	}
}

func TestDashboard_View_ShowsDisconnectedStatus(t *testing.T) {
	m, mock := newTestDashboard(t)
	mock.GetStateFn = func() wallet.WalletStateSnapshot {
		return wallet.WalletStateSnapshot{Status: wallet.SyncStatusDisconnected}
	}

	view := m.View()
	if !strings.Contains(view, "Disconnected") {
		t.Error("View should show disconnected status")
	}
}

func TestDashboard_View_ShowsSyncedStatus(t *testing.T) {
	m, mock := newTestDashboard(t)
	mock.GetStateFn = func() wallet.WalletStateSnapshot {
		return wallet.WalletStateSnapshot{
			Status:      wallet.SyncStatusSynced,
			BlockHeight: 99999,
		}
	}

	view := m.View()
	if !strings.Contains(view, "Synced") {
		t.Error("View should show synced status")
	}
	if !strings.Contains(view, "99999") {
		t.Error("View should show block height")
	}
}

func TestDashboard_WindowSizeMsg(t *testing.T) {
	m, _ := newTestDashboard(t)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 200, Height: 50})
	updated := model.(MainDashboardModel)
	if updated.width != 200 {
		t.Errorf("expected width=200, got %d", updated.width)
	}
	if updated.height != 50 {
		t.Errorf("expected height=50, got %d", updated.height)
	}
}

func TestDashboard_RecentTransactionsCachedAndRefreshed(t *testing.T) {
	txs := []api.Transaction{
		{TxID: "b", Status: api.Status{Confirmed: true, BlockTime: 100}},
		{TxID: "a", Status: api.Status{Confirmed: true, BlockTime: 100}},
		{TxID: "c", Status: api.Status{Confirmed: true, BlockTime: 200}},
		{TxID: "p", Status: api.Status{Confirmed: false}},
		{TxID: "old", Status: api.Status{Confirmed: true, BlockTime: 50}},
	}
	var state wallet.WalletStateSnapshot
	mock := NewMockWalletManager()
	mock.GetStateFn = func() wallet.WalletStateSnapshot { return state }
	state = wallet.WalletStateSnapshot{Status: wallet.SyncStatusSynced, Transactions: txs}

	m := NewMainDashboardModel(mock, nil)
	m.width, m.height = 120, 40
	m.loading = false

	if m.recentTxTotal != 5 {
		t.Fatalf("recentTxTotal = %d, want 5", m.recentTxTotal)
	}
	wantOrder := []string{"p", "c", "b", "a"}
	if len(m.recentTxs) != len(wantOrder) {
		t.Fatalf("recentTxs len = %d, want %d", len(m.recentTxs), len(wantOrder))
	}
	for i, want := range wantOrder {
		if m.recentTxs[i].TxID != want {
			t.Fatalf("recentTxs[%d] = %q, want %q", i, m.recentTxs[i].TxID, want)
		}
	}

	// Changing the backing state is picked up on ScreenActiveMsg (screen switch).
	state = wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		Transactions: []api.Transaction{{TxID: "fresh", Status: api.Status{Confirmed: false}}},
	}
	updated, _ := m.Update(ScreenActiveMsg{})
	m = updated.(MainDashboardModel)
	if m.recentTxTotal != 1 || len(m.recentTxs) != 1 || m.recentTxs[0].TxID != "fresh" {
		t.Fatalf("after ScreenActiveMsg: total=%d txs=%v", m.recentTxTotal, m.recentTxs)
	}

	// StateChangedMsg also refreshes the cached list.
	updated, _ = m.Update(StateChangedMsg{State: wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		Transactions: []api.Transaction{{TxID: "z", Status: api.Status{Confirmed: true, BlockTime: 999}}},
	}})
	m = updated.(MainDashboardModel)
	if m.recentTxTotal != 1 || len(m.recentTxs) != 1 || m.recentTxs[0].TxID != "z" {
		t.Fatalf("after StateChangedMsg: total=%d txs=%v", m.recentTxTotal, m.recentTxs)
	}
}

func pendingDashboardTxs() []api.Transaction {
	return []api.Transaction{
		{TxID: "p1", Status: api.Status{Confirmed: false}},
		{TxID: "p2", Status: api.Status{Confirmed: false}},
	}
}

func dashboardWithTransactions(w *MockWalletManager, width, height int, txs []api.Transaction) MainDashboardModel {
	state := wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		Balance:      100000,
		BlockHeight:  100,
		Transactions: txs,
	}
	w.GetStateFn = func() wallet.WalletStateSnapshot { return state }
	m := NewMainDashboardModel(w, nil)
	m.width, m.height = width, height
	m.loading = false
	return m
}

func TestDashboard_PendingHeaderChip(t *testing.T) {
	confirmed := api.Transaction{TxID: "c", Status: api.Status{Confirmed: true, BlockTime: 100}}
	for _, size := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"120x40", 120, 40}} {
		t.Run(size.name, func(t *testing.T) {
			zero := dashboardWithTransactions(NewMockWalletManager(), size.w, size.h,
				[]api.Transaction{confirmed})
			twoTxs := append([]api.Transaction{confirmed}, pendingDashboardTxs()...)
			two := dashboardWithTransactions(NewMockWalletManager(), size.w, size.h, twoTxs)

			zeroView := zero.View()
			twoView := two.View()
			zeroPlain := stripANSI(zeroView)
			twoPlain := stripANSI(twoView)

			if strings.Contains(zeroPlain, "pending") {
				t.Fatalf("zero pending view shows a pending label:\n%s", zeroPlain)
			}
			if !strings.Contains(twoPlain, "○ 2 pending") {
				t.Fatalf("two pending view missing header chip:\n%s", twoPlain)
			}
			if got, want := requireLineCount(t, twoView), requireLineCount(t, zeroView); got != want {
				t.Fatalf("pending header changed line count from %d to %d", want, got)
			}
			assertFits(t, twoView, size.w)

			stealth := two
			stealth.stealth = true
			stealthPlain := stripANSI(stealth.View())
			if !strings.Contains(stealthPlain, "○ 2 pending") {
				t.Fatalf("stealth hides the pending count:\n%s", stealthPlain)
			}
			if strings.Contains(stealthPlain, "0.00100000") || strings.Contains(stealthPlain, "₿") {
				t.Fatalf("stealth shows amounts:\n%s", stealthPlain)
			}
		})
	}
}

func TestDashboard_PendingLandingHighlight(t *testing.T) {
	txs := []api.Transaction{
		{TxID: "c", Status: api.Status{Confirmed: true, BlockTime: 100}},
		{TxID: "p1", Status: api.Status{Confirmed: false}},
		{TxID: "p2", Status: api.Status{Confirmed: false}},
	}
	state := wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		Balance:      100000,
		BlockHeight:  100,
		Transactions: txs,
	}
	mock := NewMockWalletManager()
	mock.GetStateFn = func() wallet.WalletStateSnapshot { return state }
	m := NewMainDashboardModel(mock, nil)
	m.width, m.height = 120, 40
	m.loading = false

	baseRaw := m.View()
	hl := m.highlightPendingTx("p1")
	if got := hl.pendingHighlightRow(len(hl.recentTxs)); got != 1 {
		t.Fatalf("highlight row = %d, want 1 (the broadcast tx)", got)
	}
	if got := m.highlightPendingTx("missing").pendingHighlightRow(len(m.recentTxs)); got != 0 {
		t.Fatalf("fallback highlight row = %d, want 0 (first pending)", got)
	}

	hlRaw := hl.View()
	if stripANSI(hlRaw) != stripANSI(baseRaw) {
		t.Fatalf("highlight changed row text:\nbase:\n%s\nhighlighted:\n%s",
			stripANSI(baseRaw), stripANSI(hlRaw))
	}
	if hlRaw == baseRaw {
		t.Fatal("highlight did not style any row")
	}
	baseLines := strings.Split(baseRaw, "\n")
	hlLines := strings.Split(hlRaw, "\n")
	changed := 0
	for i := range hlLines {
		if hlLines[i] != baseLines[i] {
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("highlight changed %d rows, want 1", changed)
	}

	cleared, _ := hl.Update(keyRune('x'))
	dash := cleared.(MainDashboardModel)
	if dash.highlightPendingTxID != "" {
		t.Fatal("key press did not clear the landing highlight")
	}
	if dash.View() != baseRaw {
		t.Fatal("cleared highlight view differs from baseline")
	}

	synced, _ := hl.Update(StateChangedMsg{State: state})
	dash = synced.(MainDashboardModel)
	if dash.highlightPendingTxID != "" {
		t.Fatal("sync did not clear the landing highlight")
	}
	if dash.View() != baseRaw {
		t.Fatal("post-sync highlight view differs from baseline")
	}
}

func TestDashboard_AddressCacheRefreshesOnSyncAndActivation(t *testing.T) {
	tx := api.Transaction{
		TxID:   "t1",
		Vin:    []api.Vin{{Prevout: &api.Vout{ScriptpubkeyAddress: "new_addr", Value: 5000}}},
		Status: api.Status{Confirmed: true, BlockTime: 100},
	}
	state := wallet.WalletStateSnapshot{
		Status:       wallet.SyncStatusSynced,
		Transactions: []api.Transaction{tx},
	}
	var accounts []wallet.AccountData
	mock := NewMockWalletManager()
	mock.GetStateFn = func() wallet.WalletStateSnapshot { return state }
	mock.GetAccountsFn = func() []wallet.AccountData { return accounts }

	m := NewMainDashboardModel(mock, nil)
	m.width, m.height = 120, 40
	m.loading = false
	if got := m.analyzeTransactionSimple(tx, m.ourAddresses).Type; got != "↓ IN" {
		t.Fatalf("before refresh type = %q, want IN", got)
	}

	accounts = []wallet.AccountData{{
		Addresses: []wallet.AddressData{{Address: "new_addr"}},
	}}
	updated, _ := m.Update(StateChangedMsg{State: state})
	m = updated.(MainDashboardModel)
	if got := m.analyzeTransactionSimple(tx, m.ourAddresses).Type; got != "↑ OUT" {
		t.Fatalf("after sync type = %q, want OUT", got)
	}

	accounts = []wallet.AccountData{{
		Addresses: []wallet.AddressData{{Address: "other_addr"}},
	}}
	updated, _ = m.Update(ScreenActiveMsg{})
	m = updated.(MainDashboardModel)
	if got := m.analyzeTransactionSimple(tx, m.ourAddresses).Type; got != "↓ IN" {
		t.Fatalf("after activation type = %q, want IN", got)
	}
}
