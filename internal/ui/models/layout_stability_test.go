package models

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

type viewPosition struct {
	line int
	col  int
}

func requireTextPosition(t *testing.T, view, text string) viewPosition {
	t.Helper()
	lines := strings.Split(stripANSI(view), "\n")
	line, col, ok := findChoiceLine(lines, text)
	if !ok {
		t.Fatalf("%q not found in view:\n%s", text, stripANSI(view))
	}
	return viewPosition{line: line, col: col}
}

func requireLineCount(t *testing.T, view string) int {
	t.Helper()
	return len(strings.Split(stripANSI(view), "\n"))
}

// requireHelperOnSelectedLine checks that helper sits on the same row as name.
func requireHelperOnSelectedLine(t *testing.T, view, name, helper string) {
	t.Helper()
	lines := strings.Split(stripANSI(view), "\n")
	line, _, ok := findChoiceLine(lines, name)
	if !ok {
		t.Fatalf("%q not found in view:\n%s", name, stripANSI(view))
	}
	if !strings.Contains(lines[line], helper) {
		t.Fatalf("helper %q is not on the row of %q:\n%s", helper, name, stripANSI(view))
	}
}

// The backup word check asks for words with single- and double-digit numbers.
// Its title, progress, prompt, input and help must stay on the same rows and
// columns no matter which word is asked, whether an answer was typed, or
// whether the wrong-word error is shown.
func TestSeedQuizLayoutStable(t *testing.T) {
	cases := []struct {
		name  string
		pos   int
		input string
		err   error
	}{
		{name: "word 3 empty", pos: 0},
		{name: "word 3 typed", pos: 0, input: "zoo"},
		{name: "word 3 error", pos: 0, err: fmt.Errorf("that is not word #3; check your backup or press esc to see the seed again")},
		{name: "word 12 empty", pos: 1},
		{name: "word 12 typed", pos: 1, input: "zoo"},
		{name: "word 12 error", pos: 1, err: fmt.Errorf("that is not word #12; check your backup or press esc to see the seed again")},
	}

	var wantTitle, wantPrompt, wantProgress, wantInput viewPosition
	var wantLines int
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newBackupModel(t)
			m.backupWords = []int{2, 11} // word #3 and word #12
			m.backupPos = tc.pos
			m.backupInput.SetValue(tc.input)
			m.err = tc.err

			view := m.View()
			title := requireTextPosition(t, view, "Check your backup")
			progress := requireTextPosition(t, view, " of 2")
			prompt := requireTextPosition(t, view, "Enter word #")
			input := requireTextPosition(t, view, "> ")
			lines := requireLineCount(t, view)

			if progress.line != title.line {
				t.Fatalf("progress at %+v is not on the title line %+v", progress, title)
			}

			if i == 0 {
				wantTitle, wantProgress = title, progress
				wantPrompt, wantInput, wantLines = prompt, input, lines
				return
			}
			if title != wantTitle {
				t.Fatalf("title moved from %+v to %+v", wantTitle, title)
			}
			if progress != wantProgress {
				t.Fatalf("progress moved from %+v to %+v", wantProgress, progress)
			}
			if prompt != wantPrompt {
				t.Fatalf("prompt moved from %+v to %+v", wantPrompt, prompt)
			}
			if input != wantInput {
				t.Fatalf("input moved from %+v to %+v", wantInput, input)
			}
			if lines != wantLines {
				t.Fatalf("view has %d lines, want %d", lines, wantLines)
			}
		})
	}
}

func TestUnlockPasswordLayoutStable(t *testing.T) {
	cases := []struct {
		name  string
		input string
		err   error
	}{
		{name: "empty", input: ""},
		{name: "typed", input: "secret"},
		{name: "error", input: "", err: fmt.Errorf("incorrect password")},
		{name: "typed with error", input: "secret", err: fmt.Errorf("incorrect password")},
	}

	var wantTitle, wantPrompt, wantInput viewPosition
	var wantLines int
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := NewUnlockModel(NewMockWalletManager())
			m.width = 80
			m.height = 24
			m.walletList = []string{"my-wallet"}
			m.walletName = "my-wallet"
			m.passwordInput.Focus()
			m.passwordInput.SetValue(tc.input)
			m.err = tc.err

			view := m.View()
			title := requireTextPosition(t, view, "Unlock Wallet")
			prompt := requireTextPosition(t, view, "Password:")
			input := requireTextPosition(t, view, "> ")
			lines := requireLineCount(t, view)

			if i == 0 {
				wantTitle, wantPrompt = title, prompt
				wantInput, wantLines = input, lines
				return
			}
			if title != wantTitle {
				t.Fatalf("title moved from %+v to %+v", wantTitle, title)
			}
			if prompt != wantPrompt {
				t.Fatalf("password prompt moved from %+v to %+v", wantPrompt, prompt)
			}
			if input != wantInput {
				t.Fatalf("password input moved from %+v to %+v", wantInput, input)
			}
			if lines != wantLines {
				t.Fatalf("view has %d lines, want %d", lines, wantLines)
			}
		})
	}
}

// Moving through every input and output of the visualizer must not change
// the line count or move either header.
func TestTxFlowLayoutStable(t *testing.T) {
	v := TxFlowView{Flow: txFlowFixture(9, 4), Width: 80, Height: 24}
	base := v.View()
	wantLines := requireLineCount(t, base)
	wantInputs := requireTextPosition(t, base, "Inputs")
	wantOutputs := requireTextPosition(t, base, "Outputs")

	for _, side := range []TxFlowSide{FlowInput, FlowOutput} {
		v.SwitchSide(side)
		for i := 0; i < len(v.itemsFor(side)); i++ {
			view := v.View()
			if got := requireLineCount(t, view); got != wantLines {
				t.Fatalf("%s cursor %d: %d lines, want %d", sideName(side), i, got, wantLines)
			}
			if got := requireTextPosition(t, view, "Inputs"); got != wantInputs {
				t.Fatalf("%s cursor %d: Inputs header moved from %+v to %+v",
					sideName(side), i, wantInputs, got)
			}
			if got := requireTextPosition(t, view, "Outputs"); got != wantOutputs {
				t.Fatalf("%s cursor %d: Outputs header moved from %+v to %+v",
					sideName(side), i, wantOutputs, got)
			}

			v.MoveDown()
		}
	}
}

func TestSendAmountLayoutStable(t *testing.T) {
	cases := []struct {
		name  string
		input string
		err   error
	}{
		{name: "empty", input: ""},
		{name: "typed", input: "0.001"},
		{name: "error", input: "", err: fmt.Errorf("amount is too low")},
		{name: "typed with error", input: "0.001", err: fmt.Errorf("amount is too low")},
	}

	var wantHeader, wantPrompt viewPosition
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestSend(t)
			advanceToAmount(&m)
			m.width = 100
			m.height = 40
			m.amountInput.SetValue(tc.input)
			m.err = tc.err

			view := m.View()
			header := requireTextPosition(t, view, "Send Bitcoin")
			prompt := requireTextPosition(t, view, "Enter amount in BTC:")

			if i == 0 {
				wantHeader, wantPrompt = header, prompt
				return
			}
			if header != wantHeader {
				t.Fatalf("header moved from %+v to %+v", wantHeader, header)
			}
			if prompt != wantPrompt {
				t.Fatalf("amount prompt moved from %+v to %+v", wantPrompt, prompt)
			}
		})
	}
}

func TestSendAmountEchoLayoutStable(t *testing.T) {
	cases := []struct {
		name  string
		input string
	}{
		{name: "empty", input: ""},
		{name: "valid", input: "1234567"},
		{name: "invalid", input: "12x"},
	}

	var wantLines int
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestSend(t)
			advanceToAmount(&m)
			m.usesBTC = false
			m.width = 80
			m.height = 24
			m.amountInput.SetValue(tc.input)

			view := m.View()
			lines := requireLineCount(t, view)
			requireTextPosition(t, view, "Enter amount in satoshis:")
			requireTextPosition(t, view, "enter continue")

			if tc.name == "valid" && !strings.Contains(stripANSI(view), "= 1,234,567 sats") {
				t.Fatalf("grouped echo missing from view:\n%s", stripANSI(view))
			}

			if i == 0 {
				wantLines = lines
				return
			}
			if lines != wantLines {
				t.Fatalf("view has %d lines, want %d", lines, wantLines)
			}
		})
	}
}

func TestConnectionRPCFormLayoutStable(t *testing.T) {
	cases := []string{"", "node.example.com", "a-very-long-host-name.example.onion"}
	var wantHost, wantUser, wantCookie viewPosition
	var wantLines int
	for i, host := range cases {
		m := NewConnectionSetupModel(nil, false)
		m.width = 80
		m.height = 40
		m.step = StepConfigureRPC
		m.hostInput.SetValue(host)

		view := m.View()
		hostLabel := requireTextPosition(t, view, "Host:")
		userLabel := requireTextPosition(t, view, "Username:")
		cookieLabel := requireTextPosition(t, view, "Cookie file:")
		lines := requireLineCount(t, view)

		if i == 0 {
			wantHost, wantUser, wantCookie, wantLines = hostLabel, userLabel, cookieLabel, lines
			continue
		}
		if hostLabel != wantHost {
			t.Fatalf("host field moved from %+v to %+v", wantHost, hostLabel)
		}
		if userLabel != wantUser {
			t.Fatalf("username field moved from %+v to %+v", wantUser, userLabel)
		}
		if cookieLabel != wantCookie {
			t.Fatalf("cookie field moved from %+v to %+v", wantCookie, cookieLabel)
		}
		if lines != wantLines {
			t.Fatalf("view has %d lines, want %d", lines, wantLines)
		}
	}
}

// Every step the create flow can show must have a step number; a missing case
// renders "Step 0/0" and makes the progress bar jump backwards.
func TestCreateFlowProgressHasNoZeroStep(t *testing.T) {
	steps := []WalletSetupStep{
		StepChooseNetwork, StepChooseAction, StepChooseWalletType,
		StepEnterName, StepEnterPassword, StepConfirmPassword,
		StepChooseScriptType, StepChooseKeySource,
		StepEnterPassphrase, StepConfirmPassphrase, StepChooseWordCount,
		StepShowMnemonic, StepConfirmMnemonic,
		StepHWISetup, StepHardwareWalletConnect, StepHardwareWalletReview,
	}
	m := NewWalletSetupModel(NewMockWalletManager(), nil)
	m.width, m.height = 100, 40
	for _, step := range steps {
		m.step = step
		view := stripANSI(m.View())
		if strings.Contains(view, "Step 0/0") {
			t.Fatalf("step %d renders Step 0/0:\n%s", step, view)
		}
	}
}

// utxoLayoutModel builds a coins screen with three distinguishable rows:
// a confirmed change coin, an unconfirmed coin, and a dust coin. Addresses
// come from the cached transactions, exactly as the screen reads them.
func utxoLayoutModel(t *testing.T, width, height int) UTXOsModel {
	t.Helper()
	changeAddr := "tb1qchange000000000000000000000000000000000"
	receiveAddr := "tb1qreceive00000000000000000000000000000000"
	now := time.Now().Unix()
	txA := strings.Repeat("aa", 32)
	txB := strings.Repeat("bb", 32)
	txC := strings.Repeat("cc", 32)

	txs := []api.Transaction{
		{
			TxID:   txA,
			Vout:   []api.Vout{{ScriptpubkeyAddress: changeAddr, Value: 50_000}},
			Status: api.Status{Confirmed: true, BlockHeight: 90, BlockTime: now - 7200},
		},
		{
			TxID:   txB,
			Vout:   []api.Vout{{ScriptpubkeyAddress: changeAddr, Value: 300}},
			Status: api.Status{Confirmed: true, BlockHeight: 91, BlockTime: now - 10800},
		},
		{
			TxID:   txC,
			Vout:   []api.Vout{{ScriptpubkeyAddress: receiveAddr, Value: 30_000}},
			Status: api.Status{Confirmed: false},
		},
	}
	utxos := []api.UTXO{
		{TxID: txA, Vout: 0, Value: 50_000, Status: api.Status{Confirmed: true, BlockHeight: 90}},
		{TxID: txB, Vout: 0, Value: 300, Status: api.Status{Confirmed: true, BlockHeight: 91}},
		{TxID: txC, Vout: 0, Value: 30_000, Status: api.Status{Confirmed: false}},
	}
	labels := map[string]string{txA: "coin-alpha", txB: "coin-beta", txC: "coin-gamma"}
	mock := NewMockWalletManager()
	mock.GetStateFn = func() wallet.WalletStateSnapshot {
		return wallet.WalletStateSnapshot{BlockHeight: 100, Transactions: txs, UTXOs: utxos}
	}
	mock.GetAccountsFn = func() []wallet.AccountData {
		return []wallet.AccountData{{Addresses: []wallet.AddressData{
			{Address: receiveAddr},
			{Address: changeAddr, Change: true},
		}}}
	}
	mock.GetTransactionLabelFn = func(txid string) string { return labels[txid] }

	m := NewUTXOsModel(mock, nil)
	m.width, m.height = width, height
	m.itemsPerPage = m.rowsPerPage()
	m.utxos = utxos
	m.sortAndUpdateTable()
	return m
}

func TestUTXOsLayoutStableAcrossCursor(t *testing.T) {
	m := utxoLayoutModel(t, 80, 24)
	base := m.View()
	wantLines := requireLineCount(t, base)
	wantSummary := requireTextPosition(t, base, "coins")
	wantMempool := requireTextPosition(t, base, "mempool ")
	wantFrozen := requireTextPosition(t, base, "frozen ")
	wantMarker := requireTextPosition(t, base, "›")
	if !strings.Contains(stripANSI(base), "3 coins · 0.00080300 BTC · mempool 0.00030000 · frozen 0.00000000 (0)") {
		t.Fatalf("unexpected summary line:\n%s", stripANSI(base))
	}

	// Sorted by value: alpha, gamma, beta.
	rows := []struct {
		label  string
		helper string
	}{
		{"coin-alpha", "change"},
		{"coin-gamma", "unconfirmed"},
		{"coin-beta", "dust"},
	}
	wantLabels := make([]viewPosition, len(rows))
	for i, row := range rows {
		wantLabels[i] = requireTextPosition(t, base, row.label)
	}
	wantHelper := requireTextPosition(t, base, rows[0].helper)

	for i, row := range rows {
		m.selectedIdx = i
		view := m.View()
		if got := requireLineCount(t, view); got != wantLines {
			t.Fatalf("row %d: %d lines, want %d", i, got, wantLines)
		}
		if got := requireTextPosition(t, view, "coins"); got != wantSummary {
			t.Fatalf("row %d: summary moved from %+v to %+v", i, wantSummary, got)
		}
		if got := requireTextPosition(t, view, "mempool "); got != wantMempool {
			t.Fatalf("row %d: mempool segment moved from %+v to %+v", i, wantMempool, got)
		}
		if got := requireTextPosition(t, view, "frozen "); got != wantFrozen {
			t.Fatalf("row %d: frozen segment moved from %+v to %+v", i, wantFrozen, got)
		}
		if got := requireTextPosition(t, view, "›"); got.col != wantMarker.col {
			t.Fatalf("row %d: marker moved from x=%d to x=%d", i, wantMarker.col, got.col)
		}
		for j, other := range rows {
			if got := requireTextPosition(t, view, other.label); got != wantLabels[j] {
				t.Fatalf("row %d: %q moved from %+v to %+v", i, other.label, wantLabels[j], got)
			}
		}
		if got := requireTextPosition(t, view, row.helper); got.col != wantHelper.col {
			t.Fatalf("row %d: helper moved from x=%d to x=%d", i, wantHelper.col, got.col)
		}
	}
}

func TestUTXOsFilterLayoutStable(t *testing.T) {
	m := utxoLayoutModel(t, 80, 24)
	base := m.View()
	wantLines := requireLineCount(t, base)
	wantSummary := requireTextPosition(t, base, "coins")
	wantMempool := requireTextPosition(t, base, "mempool ")
	wantFrozen := requireTextPosition(t, base, "frozen ")
	assertFits(t, base, 80)

	model, _ := m.Update(keyRune('/'))
	m = model.(UTXOsModel)
	inFilter := m.View()
	if got := requireLineCount(t, inFilter); got != wantLines {
		t.Fatalf("filter mode changed line count from %d to %d", wantLines, got)
	}
	if !strings.Contains(stripANSI(inFilter), "/ ") {
		t.Fatalf("filter mode missing input line:\n%s", stripANSI(inFilter))
	}
	for _, anchor := range []struct {
		text string
		want viewPosition
	}{{"coins", wantSummary}, {"mempool ", wantMempool}, {"frozen ", wantFrozen}} {
		if got := requireTextPosition(t, inFilter, anchor.text); got != anchor.want {
			t.Fatalf("filter mode moved %q from %+v to %+v", anchor.text, anchor.want, got)
		}
	}
	assertFits(t, inFilter, 80)

	m = typeUTXOFilterText(m, "coin-alpha")
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(UTXOsModel)
	filtered := m.View()
	if got := requireLineCount(t, filtered); got != wantLines {
		t.Fatalf("active filter changed line count from %d to %d", wantLines, got)
	}
	for _, anchor := range []struct {
		text string
		want viewPosition
	}{{"coins", wantSummary}, {"mempool ", wantMempool}, {"frozen ", wantFrozen}} {
		if got := requireTextPosition(t, filtered, anchor.text); got != anchor.want {
			t.Fatalf("active filter moved %q from %+v to %+v", anchor.text, anchor.want, got)
		}
	}
	assertFits(t, filtered, 80)
}

func TestUTXOsSortKeysChangeHeader(t *testing.T) {
	m := utxoLayoutModel(t, 80, 24)
	view := m.View()
	valueHeader := requireTextPosition(t, view, "Value ↓")
	wantLines := requireLineCount(t, view)

	m.setSort(utxoSortAge)
	m.sortAndUpdateTable()
	view = m.View()
	if got := requireLineCount(t, view); got != wantLines {
		t.Fatalf("age sort changed line count from %d to %d", wantLines, got)
	}
	if got := requireTextPosition(t, view, "Age ↓"); got.line != valueHeader.line {
		t.Fatalf("age header on line %d, want the header row at line %d", got.line, valueHeader.line)
	}
	if strings.Contains(stripANSI(view), "Value ↓") {
		t.Fatalf("value header still marked after age sort:\n%s", stripANSI(view))
	}

	m.setSort(utxoSortAge)
	m.sortAndUpdateTable()
	if !strings.Contains(stripANSI(m.View()), "Age ↑") {
		t.Fatalf("second age sort did not flip the indicator:\n%s", stripANSI(m.View()))
	}
}

func TestUTXOsAndSendFeeFitAtSupportedSizes(t *testing.T) {
	sizes := []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"120x40", 120, 40}}
	for _, size := range sizes {
		t.Run(size.name, func(t *testing.T) {
			um := utxoLayoutModel(t, size.w, size.h)
			uview := um.View()
			assertFits(t, uview, size.w)
			if got := requireLineCount(t, uview); got > size.h {
				t.Fatalf("utxos view has %d lines, terminal is %d high", got, size.h)
			}

			sm := newTestSend(t)
			advanceToFee(&sm)
			sm.width, sm.height = size.w, size.h
			sm.feeEstimates = testFeeEstimates()
			sm.estimatedSize = 141
			sview := sm.View()
			assertFits(t, sview, size.w)
			if got := requireLineCount(t, sview); got > size.h {
				t.Fatalf("send fee view has %d lines, terminal is %d high", got, size.h)
			}
		})
	}
}

func TestSendFeeHelperColumnStartsAtSameX(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"120x40", 120, 40}} {
		t.Run(size.name, func(t *testing.T) {
			m := newTestSend(t)
			advanceToFee(&m)
			m.width, m.height = size.w, size.h
			m.feeEstimates = testFeeEstimates()
			m.estimatedSize = 141

			helpers := []string{"~10 min", "~30 min", "~1 hour", "enter a rate"}
			view := m.View()
			want := requireTextPosition(t, view, helpers[0])
			wantLines := requireLineCount(t, view)
			for _, helper := range helpers[1:] {
				if got := requireTextPosition(t, view, helper); got.col != want.col {
					t.Fatalf("%q helper starts at x=%d, want %d:\n%s",
						helper, got.col, want.col, stripANSI(view))
				}
			}
			for cursor := 0; cursor < 4; cursor++ {
				m.cursor = cursor
				view = m.View()
				if got := requireLineCount(t, view); got != wantLines {
					t.Fatalf("cursor %d: %d lines, want %d", cursor, got, wantLines)
				}
				for _, helper := range helpers {
					if got := requireTextPosition(t, view, helper); got.col != want.col {
						t.Fatalf("cursor %d: %q helper moved to x=%d, want %d",
							cursor, helper, got.col, want.col)
					}
				}
			}
		})
	}
}

func TestConnectionChooseBackendLayoutStable(t *testing.T) {
	m := NewConnectionSetupModel(nil, false)
	m.width, m.height = 80, 24
	m.step = StepChooseBackend

	base := m.View()
	wantLines := requireLineCount(t, base)
	wantTitle := requireTextPosition(t, base, "Connection Setup")
	wantSubtitle := requireTextPosition(t, base, "Choose how to connect")
	wantHelp := requireTextPosition(t, base, "↑/↓ navigate")

	names := []string{"Electrum Server", "Bitcoin Core RPC"}
	descs := []string{
		"Direct protocol connection (Recommended)",
		"Connect to your own Bitcoin Core node",
	}
	wantNames := make([]viewPosition, len(names))
	for i, name := range names {
		wantNames[i] = requireTextPosition(t, base, name)
	}

	for cursor := range names {
		m.cursor = cursor
		view := m.View()

		if got := requireLineCount(t, view); got != wantLines {
			t.Fatalf("cursor %d: %d lines, want %d", cursor, got, wantLines)
		}
		if got := requireTextPosition(t, view, "Connection Setup"); got != wantTitle {
			t.Fatalf("cursor %d: title moved from %+v to %+v", cursor, wantTitle, got)
		}
		if got := requireTextPosition(t, view, "Choose how to connect"); got != wantSubtitle {
			t.Fatalf("cursor %d: subtitle moved from %+v to %+v", cursor, wantSubtitle, got)
		}
		if got := requireTextPosition(t, view, "↑/↓ navigate"); got != wantHelp {
			t.Fatalf("cursor %d: help moved from %+v to %+v", cursor, wantHelp, got)
		}
		for i, name := range names {
			if got := requireTextPosition(t, view, name); got != wantNames[i] {
				t.Fatalf("cursor %d: %q moved from %+v to %+v",
					cursor, name, wantNames[i], got)
			}
		}
		requireHelperOnSelectedLine(t, view, names[cursor], descs[cursor])
		assertFits(t, view, 80)
	}
}

func TestConnectionElectrumLayoutStable(t *testing.T) {
	m := NewConnectionSetupModel(nil, false)
	m.width, m.height = 80, 24
	m.step = StepConfigureElectrum
	m.recentServers = []backend.SavedServer{
		{Name: "My Node", Host: "10.0.0.1", Port: 50001},
		{Name: "Tor Node", Host: "tor.onion", Port: 50002, UseTor: true},
	}

	publicServers := backend.PublicElectrumServers[m.network]
	total := len(publicServers) + len(m.recentServers) + 1

	base := m.View()
	wantLines := requireLineCount(t, base)
	fixed := []string{
		"Electrum Server", "Select a server or enter custom",
		"Recent Servers", "Custom Server", "Proxy Settings", "↑/↓ navigate",
	}
	wantFixed := make([]viewPosition, len(fixed))
	for i, text := range fixed {
		wantFixed[i] = requireTextPosition(t, base, text)
	}

	names := make([]string, 0, total)
	descs := make([]string, 0, total)
	for _, server := range publicServers {
		names = append(names, server.Name)
		descs = append(descs, fmt.Sprintf("%s:%d", server.Host, server.Port))
	}
	for _, rs := range m.recentServers {
		names = append(names, rs.Name)
		desc := fmt.Sprintf("%s:%d", rs.Host, rs.Port)
		if rs.UseTor {
			desc += ", Tor"
		}
		descs = append(descs, desc)
	}
	names = append(names, "Custom Server")
	descs = append(descs, "enter host and port")

	wantNames := make([]viewPosition, len(names))
	for i, name := range names {
		wantNames[i] = requireTextPosition(t, base, name)
	}

	for cursor := 0; cursor < total; cursor++ {
		m.cursor = cursor
		m.customServer = cursor == total-1
		view := m.View()

		if got := requireLineCount(t, view); got != wantLines {
			t.Fatalf("cursor %d: %d lines, want %d", cursor, got, wantLines)
		}
		for i, text := range fixed {
			if got := requireTextPosition(t, view, text); got != wantFixed[i] {
				t.Fatalf("cursor %d: %q moved from %+v to %+v",
					cursor, text, wantFixed[i], got)
			}
		}
		for i, name := range names {
			if got := requireTextPosition(t, view, name); got != wantNames[i] {
				t.Fatalf("cursor %d: %q moved from %+v to %+v",
					cursor, name, wantNames[i], got)
			}
		}
		requireHelperOnSelectedLine(t, view, names[cursor], descs[cursor])
		assertFits(t, view, 80)
	}
}

func TestSendUTXOSelectionLayoutStable(t *testing.T) {
	m := newTestSend(t)
	advanceToUTXOSelection(&m)
	m.width, m.height = 80, 24

	base := m.View()
	wantLines := requireLineCount(t, base)
	wantHeader := requireTextPosition(t, base, "Send Bitcoin")
	wantStep := requireTextPosition(t, base, "Select UTXOs")
	wantSelection := requireTextPosition(t, base, "Selected: 3 UTXOs")
	wantHelp := requireTextPosition(t, base, "↑/↓ navigate")

	names := []string{
		"aaaa1111...bbbb2222:0",
		"bbbb2222...cccc3333:1",
		"cccc3333...dddd4444:0",
	}
	helpers := []string{"confirmed", "confirmed", "unconfirmed"}
	wantNames := make([]viewPosition, len(names))
	for i, name := range names {
		wantNames[i] = requireTextPosition(t, base, name)
	}

	var wantHelperCol int
	for cursor := range names {
		m.cursor = cursor
		view := m.View()

		if got := requireLineCount(t, view); got != wantLines {
			t.Fatalf("cursor %d: %d lines, want %d", cursor, got, wantLines)
		}
		for i, name := range names {
			if got := requireTextPosition(t, view, name); got != wantNames[i] {
				t.Fatalf("cursor %d: %q moved from %+v to %+v",
					cursor, name, wantNames[i], got)
			}
		}
		if got := requireTextPosition(t, view, "Send Bitcoin"); got != wantHeader {
			t.Fatalf("cursor %d: header moved from %+v to %+v", cursor, wantHeader, got)
		}
		if got := requireTextPosition(t, view, "Select UTXOs"); got != wantStep {
			t.Fatalf("cursor %d: step moved from %+v to %+v", cursor, wantStep, got)
		}
		if got := requireTextPosition(t, view, "Selected: 3 UTXOs"); got != wantSelection {
			t.Fatalf("cursor %d: selection summary moved from %+v to %+v", cursor, wantSelection, got)
		}
		if got := requireTextPosition(t, view, "↑/↓ navigate"); got != wantHelp {
			t.Fatalf("cursor %d: help moved from %+v to %+v", cursor, wantHelp, got)
		}

		requireHelperOnSelectedLine(t, view, names[cursor], helpers[cursor])
		helper := requireTextPosition(t, view, helpers[cursor])
		if cursor == 0 {
			wantHelperCol = helper.col
		} else if helper.col != wantHelperCol {
			t.Fatalf("cursor %d: helper starts at x=%d, want %d", cursor, helper.col, wantHelperCol)
		}
		assertFits(t, view, 80)
	}
}

func TestHardwareDeviceMenusLayoutStable(t *testing.T) {
	devices := []wallet.HardwareDevice{
		{Type: "trezor", Model: "Trezor One", Fingerprint: "abcd1234", NeedsPin: true},
		{Type: "ledger", Model: "Ledger Nano X", Fingerprint: "deadbeef1234", NeedsPass: true},
		{
			Type:        "coldcard",
			Model:       "Coldcard Mk4",
			Fingerprint: "cafebabe",
			Error: "Could not connect to device: the user did not confirm the request " +
				"on the device screen before the transport closed unexpectedly",
		},
		{Type: "bitbox", Model: "BitBox02", Fingerprint: "12345678"},
	}

	// The picked device rows only fit unclipped inside the picker panel at the
	// wide layout; at 80 columns the panel truncates their right edge instead.
	t.Run("send", func(t *testing.T) {
		m := newTestSend(t)
		m.width, m.height = 110, 34
		m.showPSBTExport = true
		m.showHWIDevices = true
		m.hwiDevices = devices
		assertDeviceMenuStable(t, devices, "Connected devices:", func(selected int) string {
			m.selectedHWDevice = selected
			return m.View()
		})
	})

	t.Run("wallet setup", func(t *testing.T) {
		m := NewWalletSetupModel(NewMockWalletManager(), nil)
		m.width, m.height = 110, 34
		m.step = StepHardwareWalletConnect
		m.hwiDevices = devices
		assertDeviceMenuStable(t, devices, "Found 4 device(s):", func(selected int) string {
			m.selectedHWDevice = selected
			return m.View()
		})
	})

	t.Run("multisig import", func(t *testing.T) {
		m := NewWalletSetupModel(NewMockWalletManager(), nil)
		m.width, m.height = 110, 34
		m.isMultisig = true
		m.step = StepMultisigEnterCosigners
		m.showHWIDevices = true
		m.hwiDevices = devices
		assertDeviceMenuStable(t, devices, "Connected devices:", func(selected int) string {
			m.selectedHWDevice = selected
			return m.View()
		})
	})
}

func assertDeviceMenuStable(t *testing.T, devices []wallet.HardwareDevice, listHeader string, render func(int) string) {
	t.Helper()

	options := hardwareDeviceChoices(devices)
	base := render(0)
	wantLines := requireLineCount(t, base)
	wantHelp := requireTextPosition(t, base, "↑/↓")
	wantActions := requireTextPosition(t, base, listHeader)

	wantNames := make([]viewPosition, len(options))
	wantRows := make([]int, len(options))
	var wantStatusCol int
	statusColSet := false
	for i, opt := range options {
		wantNames[i] = requireTextPosition(t, base, opt.name)
		if opt.status != "" {
			status := requireTextPosition(t, base, stripANSI(opt.status))
			if status.line != wantNames[i].line {
				t.Fatalf("device %d: status is on line %d, name on line %d",
					i, status.line, wantNames[i].line)
			}
			if !statusColSet {
				wantStatusCol = status.col
				statusColSet = true
			} else if status.col != wantStatusCol {
				t.Fatalf("device %d: status starts at x=%d, want %d",
					i, status.col, wantStatusCol)
			}
		}
		lines := strings.Split(stripANSI(base), "\n")
		wantRows[i] = ansi.StringWidth(lines[wantNames[i].line])
	}

	var wantHelperCol int
	helperColSet := false
	for selected := range options {
		view := render(selected)

		if got := requireLineCount(t, view); got != wantLines {
			t.Fatalf("device %d: %d lines, want %d", selected, got, wantLines)
		}
		if got := requireTextPosition(t, view, "↑/↓"); got != wantHelp {
			t.Fatalf("device %d: help moved from %+v to %+v", selected, wantHelp, got)
		}
		if got := requireTextPosition(t, view, listHeader); got != wantActions {
			t.Fatalf("device %d: list header moved from %+v to %+v", selected, wantActions, got)
		}

		lines := strings.Split(stripANSI(view), "\n")
		for i, opt := range options {
			namePos := requireTextPosition(t, view, opt.name)
			if namePos != wantNames[i] {
				t.Fatalf("device %d: %q moved from %+v to %+v",
					selected, opt.name, wantNames[i], namePos)
			}
			// Status is visible on every row, including non-selected ones.
			if opt.status != "" {
				status := requireTextPosition(t, view, stripANSI(opt.status))
				if status.line != namePos.line {
					t.Fatalf("device %d: status is on line %d, name on line %d",
						selected, status.line, namePos.line)
				}
				if status.col != wantStatusCol {
					t.Fatalf("device %d: status starts at x=%d, want %d",
						selected, status.col, wantStatusCol)
				}
			}
			if got := ansi.StringWidth(lines[namePos.line]); got != wantRows[i] {
				t.Fatalf("device %d: row %d is %d cells wide, want %d",
					selected, i, got, wantRows[i])
			}
		}

		opt := options[selected]
		nameLine := wantNames[selected].line
		if opt.needsPin {
			requireHelperOnSelectedLine(t, view, opt.name, devicePinHelper)
			helper := requireTextPosition(t, view, devicePinHelper)
			if !helperColSet {
				wantHelperCol = helper.col
				helperColSet = true
			} else if helper.col != wantHelperCol {
				t.Fatalf("device %d: helper starts at x=%d, want %d",
					selected, helper.col, wantHelperCol)
			}
		}
		for i, line := range lines {
			if i != nameLine && strings.Contains(line, devicePinHelper) {
				t.Fatalf("device %d: helper shown on non-selected line %d:\n%s",
					selected, i, strings.Join(lines, "\n"))
			}
		}
		assertFits(t, view, 110)
	}
}

func TestHardwareDeviceMenuStatusStyles(t *testing.T) {
	longError := "Could not connect to device: the user did not confirm the request " +
		"on the device screen before the transport closed unexpectedly"
	devices := []wallet.HardwareDevice{
		{Type: "trezor", Model: "Trezor One", Fingerprint: "abcd1234", NeedsPin: true},
		{Type: "ledger", Model: "Ledger Nano X", Fingerprint: "deadbeef", NeedsPass: true},
		{Type: "coldcard", Model: "Coldcard Mk4", Fingerprint: "cafebabe", Error: longError},
	}

	menu := renderDeviceMenu(hardwareDeviceChoices(devices), 0)
	for _, want := range []string{
		styles.WarningText.Render("⚠ needs PIN"),
		styles.DimText.Render("(needs passphrase)"),
		styles.ErrorText.Render(truncateDisplay(strings.Join(strings.Fields(longError), " "), deviceStatusWidth)),
	} {
		if !strings.Contains(menu, want) {
			t.Fatalf("device menu is missing status %q:\n%q", stripANSI(want), menu)
		}
	}

	plain := stripANSI(menu)
	if !strings.Contains(plain, "…") {
		t.Fatalf("long device error is not truncated:\n%s", plain)
	}
	if strings.Contains(plain, longError) {
		t.Fatalf("full device error should not be shown:\n%s", plain)
	}
}

func TestPSBTFileBrowserLayoutStable(t *testing.T) {
	m := newTestSend(t)
	m.width, m.height = 80, 24
	m.showFileBrowser = true
	m.psbtFiles = []string{"/tmp/a.psbt", "/home/me/Desktop/b.psbt"}

	base := m.View()
	wantLines := requireLineCount(t, base)
	wantHeader := requireTextPosition(t, base, "Import PSBT")
	wantList := requireTextPosition(t, base, "Found PSBT files")
	wantHelp := requireTextPosition(t, base, "↑/↓ navigate")

	names := []string{"a.psbt", "b.psbt"}
	helpers := []string{"tmp", "Desktop"}
	wantNames := make([]viewPosition, len(names))
	for i, name := range names {
		wantNames[i] = requireTextPosition(t, base, name)
	}

	var wantHelperCol int
	for cursor := range names {
		m.fileBrowserCursor = cursor
		view := m.View()

		if got := requireLineCount(t, view); got != wantLines {
			t.Fatalf("cursor %d: %d lines, want %d", cursor, got, wantLines)
		}
		if got := requireTextPosition(t, view, "Import PSBT"); got != wantHeader {
			t.Fatalf("cursor %d: header moved from %+v to %+v", cursor, wantHeader, got)
		}
		if got := requireTextPosition(t, view, "Found PSBT files"); got != wantList {
			t.Fatalf("cursor %d: list header moved from %+v to %+v", cursor, wantList, got)
		}
		if got := requireTextPosition(t, view, "↑/↓ navigate"); got != wantHelp {
			t.Fatalf("cursor %d: help moved from %+v to %+v", cursor, wantHelp, got)
		}
		for i, name := range names {
			if got := requireTextPosition(t, view, name); got != wantNames[i] {
				t.Fatalf("cursor %d: %q moved from %+v to %+v",
					cursor, name, wantNames[i], got)
			}
		}

		requireHelperOnSelectedLine(t, view, names[cursor], helpers[cursor])
		helper := requireTextPosition(t, view, helpers[cursor])
		if cursor == 0 {
			wantHelperCol = helper.col
		} else if helper.col != wantHelperCol {
			t.Fatalf("cursor %d: helper starts at x=%d, want %d", cursor, helper.col, wantHelperCol)
		}
		assertFits(t, view, 80)
	}
}

func TestFeesHistogramStableOnTallTerminal(t *testing.T) {
	base := feesTestModel(t)
	base.width, base.height = 120, 40
	base.histogramLoaded = true
	base.histogram = []backend.FeeHistogramBin{
		{FeeRate: 60, VSize: 2_000_000},
		{FeeRate: 1, VSize: 500_000},
	}
	baseView := base.View()
	wantHeight := requireLineCount(t, baseView)
	wantTitle := requireTextPosition(t, baseView, "Mempool by fee rate")
	wantHint := requireTextPosition(t, baseView, "r refresh")

	states := []struct {
		name    string
		prepare func(FeesModel) FeesModel
	}{
		{"loading", func(m FeesModel) FeesModel {
			m.histogramLoaded = false
			m.histogram = nil
			return m
		}},
		{"data", func(m FeesModel) FeesModel { return m }},
		{"unsupported", func(m FeesModel) FeesModel {
			m.histogramErr = backend.ErrHistogramUnsupported
			return m
		}},
		{"error", func(m FeesModel) FeesModel {
			m.histogramErr = fmt.Errorf("histogram unavailable")
			return m
		}},
	}
	for _, state := range states {
		t.Run(state.name, func(t *testing.T) {
			view := state.prepare(base).View()
			if got := requireLineCount(t, view); got != wantHeight {
				t.Fatalf("%d lines, want %d", got, wantHeight)
			}
			if got := requireTextPosition(t, view, "Mempool by fee rate"); got != wantTitle {
				t.Fatalf("histogram title moved from %+v to %+v", wantTitle, got)
			}
			if got := requireTextPosition(t, view, "r refresh"); got != wantHint {
				t.Fatalf("hint moved from %+v to %+v", wantHint, got)
			}
		})
	}
}

func TestSendCompleteExplorerOffLayoutStable(t *testing.T) {
	base := newSentTestModel(t, wallet.NetworkTestnet, 80)
	off := newSentTestModel(t, wallet.NetworkTestnet, 80)
	off.explorerURL = "off"

	baseView := base.View()
	offView := off.View()
	wantLines := requireLineCount(t, baseView)
	if got := requireLineCount(t, offView); got != wantLines {
		t.Fatalf("explorer off view has %d lines, want %d", got, wantLines)
	}
	if strings.Contains(stripANSI(offView), "mempool.space") {
		t.Fatalf("explorer off view contains mempool.space:\n%s", stripANSI(offView))
	}

	updated, _ := off.Update(keyCode(tea.KeyEnter))
	sent := *updated.(*SendModel)
	statusView := sent.View()
	if got := requireLineCount(t, statusView); got != wantLines {
		t.Fatalf("explorer off status view has %d lines, want %d", got, wantLines)
	}
	if !strings.Contains(stripANSI(statusView), "Explorer links are off in config") {
		t.Fatalf("explorer off status missing:\n%s", stripANSI(statusView))
	}
}

func newSwitcherLayoutModel(w *MockWalletManager, network string) ServerSwitcherModel {
	w.GetNetworkFn = func() string { return network }
	m := NewServerSwitcherModel(w, nil, StateMainDashboard)
	m.width, m.height = 80, 24
	return m
}

func switcherLayoutConfig() *config.AppConfig {
	return &config.AppConfig{
		Version: 1,
		Backend: &backend.BackendConfig{
			Type:     backend.BackendTypeElectrum,
			Network:  "mainnet",
			Electrum: &backend.ElectrumConfig{Host: "active.example", Port: 50002, UseSSL: true},
		},
		SavedServers: []backend.SavedServer{
			{Name: "Local Fulcrum with a long name", Host: "fulcrum.local.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Tor Node", Host: "abcdefghijklmnopqrstuvwxyz0123456789.onion", Port: 50002, UseSSL: true, UseTor: true, Network: "mainnet"},
		},
		RecentServers: []backend.SavedServer{
			{Name: "Recent Main", Host: "recent.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Recent Test", Host: "recent-test.example", Port: 40002, UseSSL: true, Network: "testnet"},
		},
	}
}

func TestServerSwitcherLayoutStable(t *testing.T) {
	m := newSwitcherLayoutModel(NewMockWalletManager(), "mainnet")
	m.cfg = switcherLayoutConfig()
	m.rebuildEntries()
	m.clampCursor()

	base := m.View()
	if got := requireLineCount(t, base); got != switcherViewHeight {
		t.Fatalf("list lines = %d, want %d", got, switcherViewHeight)
	}
	wantTitle := requireTextPosition(t, base, "Server Switcher")
	wantSubtitle := requireTextPosition(t, base, "Choose an Electrum server")
	wantCurrent := requireTextPosition(t, base, "Current:")
	wantDetail := requireTextPosition(t, base, "Selected:")
	wantHelp := requireTextPosition(t, base, "↑/↓ navigate")
	assertFits(t, base, 80)
	if strings.Contains(stripANSI(base), "TESTNET4") || strings.Contains(strings.ToUpper(stripANSI(base)), "MAINNET") {
		t.Fatalf("mainnet switcher shows a network badge:\n%s", stripANSI(base))
	}

	// Scrolling the cursor changes rows in place without moving the frame.
	for i := range m.entries {
		m.cursor = i
		m.clampCursor()
		view := m.View()
		if got := requireLineCount(t, view); got != switcherViewHeight {
			t.Fatalf("cursor %d: %d lines, want %d", i, got, switcherViewHeight)
		}
		for _, check := range []struct {
			text string
			want viewPosition
		}{
			{"Server Switcher", wantTitle},
			{"Choose an Electrum server", wantSubtitle},
			{"Current:", wantCurrent},
			{"Selected:", wantDetail},
			{"↑/↓ navigate", wantHelp},
		} {
			if got := requireTextPosition(t, view, check.text); got != check.want {
				t.Fatalf("cursor %d: %q moved from %+v to %+v", i, check.text, check.want, got)
			}
		}
		assertFits(t, view, 80)
	}

	// Error, status and confirm prompts share the fixed prompt row.
	promptLine := wantDetail.line + 1
	for name, mutate := range map[string]func(*ServerSwitcherModel){
		"error": func(m *ServerSwitcherModel) {
			m.err = "Server not changed: connection refused by the selected server endpoint"
		},
		"status": func(m *ServerSwitcherModel) {
			m.status = "Added Local Fulcrum"
		},
		"confirm": func(m *ServerSwitcherModel) {
			m.mode = modeSwitcherConfirmRemove
			m.pendingRemove = m.cfg.SavedServers[0]
			m.pendingRemoveIndex = 0
		},
	} {
		t.Run("list_"+name, func(t *testing.T) {
			c := m
			mutate(&c)
			view := c.View()
			if got := requireLineCount(t, view); got != switcherViewHeight {
				t.Fatalf("lines = %d, want %d", got, switcherViewHeight)
			}
			var prompt string
			switch name {
			case "error":
				prompt = "Server not changed"
			case "status":
				prompt = "Added Local Fulcrum"
			default:
				prompt = "Remove saved server"
			}
			if pos := requireTextPosition(t, view, prompt); pos.line != promptLine {
				t.Fatalf("%s prompt line = %d, want %d", name, pos.line, promptLine)
			}
			if pos := requireTextPosition(t, view, "Server Switcher"); pos != wantTitle {
				t.Fatalf("title moved to %+v", pos)
			}
			if pos := requireTextPosition(t, view, "Selected:"); pos != wantDetail {
				t.Fatalf("detail line moved to %+v", pos)
			}
			assertFits(t, view, 80)
		})
	}

	// Add/edit form keeps every field and help line in place while typing or
	// showing an error.
	form := newSwitcherLayoutModel(NewMockWalletManager(), "mainnet")
	form.openForm(false)
	empty := form.View()
	if got := requireLineCount(t, empty); got != switcherViewHeight {
		t.Fatalf("form lines = %d, want %d", got, switcherViewHeight)
	}
	wantName := requireTextPosition(t, empty, "Name:")
	wantHost := requireTextPosition(t, empty, "Host:")
	wantPort := requireTextPosition(t, empty, "Port:")
	wantTotals := requireTextPosition(t, empty, "Use Tor")
	wantFormHelp := requireTextPosition(t, empty, "↑/↓ field")
	for _, variant := range []struct {
		name   string
		mutate func(*ServerSwitcherModel)
	}{
		{"typed", func(m *ServerSwitcherModel) {
			m.formName.SetValue("A very long saved server name that exceeds the cell")
			m.formHost.SetValue("a-very-long-host-name.example.onion")
			m.formPort.SetValue("65535")
		}},
		{"error", func(m *ServerSwitcherModel) {
			m.err = "Invalid host: host must not contain credentials or another host"
		}},
	} {
		c := form
		variant.mutate(&c)
		view := c.View()
		if got := requireLineCount(t, view); got != switcherViewHeight {
			t.Fatalf("form %s lines = %d, want %d", variant.name, got, switcherViewHeight)
		}
		for _, check := range []struct {
			text string
			want viewPosition
		}{
			{"Name:", wantName},
			{"Host:", wantHost},
			{"Port:", wantPort},
			{"Use Tor", wantTotals},
			{"↑/↓ field", wantFormHelp},
		} {
			if got := requireTextPosition(t, view, check.text); got != check.want {
				t.Fatalf("form %s: %q moved from %+v to %+v", variant.name, check.text, check.want, got)
			}
		}
		assertFits(t, view, 80)
	}

	// Re-trust prompt fits at 80x24 and keeps its frame when an error appears.
	pin := newSwitcherLayoutModel(NewMockWalletManager(), "mainnet")
	pin.mode = modeSwitcherPinPrompt
	pin.pinMismatch = &backend.PinMismatchError{
		Server:    "new.example:50003",
		Pinned:    strings.Repeat("a", 64),
		Presented: strings.Repeat("b", 64),
	}
	pinView := pin.View()
	if got := requireLineCount(t, pinView); got != switcherViewHeight {
		t.Fatalf("pin lines = %d, want %d", got, switcherViewHeight)
	}
	wantPinTitle := requireTextPosition(t, pinView, "Server Key Changed")
	wantTrust := requireTextPosition(t, pinView, "Trust the new key")
	assertFits(t, pinView, 80)
	if !strings.Contains(stripANSI(pinView), "Previously trusted") || !strings.Contains(stripANSI(pinView), "Now presented") {
		t.Fatalf("pin prompt missing fingerprints:\n%s", stripANSI(pinView))
	}
	pin.err = "Could not update trusted key: disk full"
	pinErrView := pin.View()
	if got := requireLineCount(t, pinErrView); got != switcherViewHeight {
		t.Fatalf("pin error lines = %d, want %d", got, switcherViewHeight)
	}
	if got := requireTextPosition(t, pinErrView, "Server Key Changed"); got != wantPinTitle {
		t.Fatalf("pin title moved to %+v", got)
	}
	if got := requireTextPosition(t, pinErrView, "Trust the new key"); got != wantTrust {
		t.Fatalf("pin prompt moved to %+v", got)
	}
	assertFits(t, pinErrView, 80)

	// Testnet is badged; mainnet stays unbadged.
	testnet := newSwitcherLayoutModel(NewMockWalletManager(), "testnet4")
	testnetView := testnet.View()
	if !strings.Contains(stripANSI(testnetView), "TESTNET4") {
		t.Fatalf("testnet switcher missing TESTNET4 badge:\n%s", stripANSI(testnetView))
	}
	if strings.Contains(strings.ToLower(stripANSI(testnetView)), "real bitcoin") {
		t.Fatalf("switcher contains a mainnet label:\n%s", stripANSI(testnetView))
	}
	assertFits(t, testnetView, 80)

}

// The UR import overlay reserves a status line for multi-part progress. Header,
// hint, input and help rows must stay in place across idle, typed and partial
// states at both supported terminal sizes.
func TestSendURInputLayoutStable(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{
		{"80x24", 80, 24},
		{"120x40", 120, 40},
	} {
		t.Run(size.name, func(t *testing.T) {
			build := func(m SendModel) SendModel {
				m.width, m.height = size.w, size.h
				return m
			}
			idle := build(urInputIdleForLayout(NewMockWalletManager()))
			baseView := idle.View()
			wantLines := requireLineCount(t, baseView)
			wantHeader := requireTextPosition(t, baseView, "Import Signed PSBT")
			wantHint := requireTextPosition(t, baseView, "(base64, hex or ur:crypto-psbt/...)")
			wantInput := requireTextPosition(t, baseView, ">")
			wantHelp := requireTextPosition(t, baseView, "esc")
			if strings.Contains(stripANSI(baseView), "Parts:") {
				t.Fatalf("idle UR input shows stale progress:\n%s", stripANSI(baseView))
			}

			typed := build(urInputIdleForLayout(NewMockWalletManager()))
			typed.urInput.SetValue("cHNidP8BAP0CAQAAAcc")

			states := []struct {
				name string
				m    SendModel
				want string
			}{
				{"idle", idle, ""},
				{"typed", typed, ""},
				{"partial", build(urInputPartialForLayout(NewMockWalletManager())), "Parts: 1 received"},
			}
			for _, state := range states {
				view := state.m.View()
				if got := requireLineCount(t, view); got != wantLines {
					t.Fatalf("%s: %d lines, want %d", state.name, got, wantLines)
				}
				if got := requireTextPosition(t, view, "Import Signed PSBT"); got != wantHeader {
					t.Fatalf("%s: header moved from %+v to %+v", state.name, wantHeader, got)
				}
				if got := requireTextPosition(t, view, "(base64, hex or ur:crypto-psbt/...)"); got != wantHint {
					t.Fatalf("%s: hint moved from %+v to %+v", state.name, wantHint, got)
				}
				if got := requireTextPosition(t, view, ">"); got != wantInput {
					t.Fatalf("%s: input moved from %+v to %+v", state.name, wantInput, got)
				}
				if got := requireTextPosition(t, view, "esc"); got != wantHelp {
					t.Fatalf("%s: help moved from %+v to %+v", state.name, wantHelp, got)
				}
				if state.want != "" && !strings.Contains(stripANSI(view), state.want) {
					t.Fatalf("%s: view missing %q:\n%s", state.name, state.want, stripANSI(view))
				}
				assertFits(t, view, size.w)
			}
		})
	}
}

// The fee source line is reserved in every fee step state, so switching
// between loading, loaded, error, and custom keeps the same line count.
func TestSendFeeSourceLayoutStable(t *testing.T) {
	cm := writeSendFeeConfig(t, electrumSendConfig("electrum.example.com"))
	base := enterSendFeeStep(t, cm)

	for _, size := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"120x40", 120, 40}} {
		t.Run(size.name, func(t *testing.T) {
			loaded := base
			loaded.width, loaded.height = size.w, size.h
			updated, _ := loaded.Update(FeeEstimatesMsg{Estimates: testFeeEstimates()})
			loaded = asSendModel(t, updated)
			loaded.feeUpdatedAt = time.Now().Add(-12 * time.Second)

			loading := loaded
			loading.feeEstimates = nil
			loading.feeUpdatedAt = time.Time{}
			loading.err = nil

			errored := loading
			errored.err = fmt.Errorf("fee estimates unavailable: connection refused")

			custom := loaded
			custom.feeLevel = FeeLevelCustom
			custom.customFeeRate = 5

			states := []struct {
				name string
				m    SendModel
			}{
				{"loading", loading},
				{"loaded", loaded},
				{"error", errored},
				{"custom", custom},
			}

			var wantLines int
			for i, state := range states {
				feeView := state.m.viewFeeSelection()
				assertFits(t, feeView, size.w)
				lines := requireLineCount(t, feeView)
				if i == 0 {
					wantLines = lines
				} else if lines != wantLines {
					t.Fatalf("%s fee view has %d lines, want %d", state.name, lines, wantLines)
				}
				if !strings.Contains(stripANSI(feeView), "Estimates from electrum.example.com") {
					t.Fatalf("%s fee view is missing its source line", state.name)
				}
				assertFits(t, state.m.View(), size.w)
			}
			if loadingLines, loadedLines := requireLineCount(t, loading.View()), requireLineCount(t, loaded.View()); loadingLines != loadedLines {
				t.Fatalf("loading view has %d lines, loaded has %d", loadingLines, loadedLines)
			}
		})
	}
}

func TestAddressesSignLayoutStable(t *testing.T) {
	const signature = "QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAxMjM0NTY3ODk=" +
		"QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVphYmNkZWZnaGlqa2xtbm9wcXJzdHV2d3h5ejAxMjM0NTY3ODk="

	for _, size := range []struct {
		name string
		w, h int
	}{{"80x24", 80, 24}, {"120x40", 120, 40}} {
		t.Run(size.name, func(t *testing.T) {
			mock := NewMockWalletManager()
			mock.SignMessageFn = func(_, msg string) (string, error) {
				if msg == "fail" {
					return "", fmt.Errorf("%s", strings.Repeat("signing rejected by wallet: ", 8))
				}
				return signature, nil
			}
			m := signAddressesModel(mock, size.w, size.h)
			base := m.View()
			baseLines := requireLineCount(t, base)
			assertWithinTerminal(t, base, size.w, size.h)
			if baseLines > size.h {
				t.Fatalf("base addresses view has %d lines, max %d", baseLines, size.h)
			}

			model, _ := m.Update(keyRunes("s"))
			m = model.(AddressesModel)
			inputView := m.View()
			inputLines := requireLineCount(t, inputView)
			titlePos := requireTextPosition(t, inputView, "Sign Message")
			addressPos := requireTextPosition(t, inputView, "Address:")
			rowPos := requireTextPosition(t, inputView, "Message:")
			footerPos := requireTextPosition(t, inputView, "enter sign • esc cancel")
			assertWithinTerminal(t, inputView, size.w, size.h)

			for _, r := range "Hello World from the selected address with enough text to scroll the input" {
				model, _ = m.Update(keyRune(r))
				m = model.(AddressesModel)
			}
			typedView := m.View()
			if got := requireLineCount(t, typedView); got != inputLines {
				t.Fatalf("typing changed line count from %d to %d", inputLines, got)
			}
			if got := requireTextPosition(t, typedView, "Sign Message"); got != titlePos {
				t.Fatalf("typing moved the title from %+v to %+v", titlePos, got)
			}
			if got := requireTextPosition(t, typedView, "Address:"); got != addressPos {
				t.Fatalf("typing moved the address row from %+v to %+v", addressPos, got)
			}
			if got := requireTextPosition(t, typedView, "Message:"); got != rowPos {
				t.Fatalf("typing moved the input row from %+v to %+v", rowPos, got)
			}
			if got := requireTextPosition(t, typedView, "enter sign • esc cancel"); got != footerPos {
				t.Fatalf("typing moved the footer from %+v to %+v", footerPos, got)
			}
			assertWithinTerminal(t, typedView, size.w, size.h)

			model, _ = m.Update(keyCode(tea.KeyEnter))
			m = model.(AddressesModel)
			resultView := m.View()
			if got := requireLineCount(t, resultView); got != inputLines {
				t.Fatalf("result changed line count from %d to %d", inputLines, got)
			}
			if got := requireTextPosition(t, resultView, "Sign Message"); got != titlePos {
				t.Fatalf("result moved the title from %+v to %+v", titlePos, got)
			}
			if got := requireTextPosition(t, resultView, "Address:"); got != addressPos {
				t.Fatalf("result moved the address row from %+v to %+v", addressPos, got)
			}
			sigPos := requireTextPosition(t, resultView, "Signature:")
			if sigPos.line != rowPos.line || sigPos.col != rowPos.col {
				t.Fatalf("signature row at %+v, want %+v", sigPos, rowPos)
			}
			if got := requireTextPosition(t, resultView, "c copy signature"); got.line != footerPos.line {
				t.Fatalf("result footer at line %d, want %d", got.line, footerPos.line)
			}
			if !strings.Contains(stripANSI(resultView), "Signature: "+signature[:20]) {
				t.Fatalf("result does not show the signature prefix:\n%s", stripANSI(resultView))
			}
			assertWithinTerminal(t, resultView, size.w, size.h)

			model, _ = m.Update(keyCode(tea.KeyEsc))
			m = model.(AddressesModel)
			if got := m.View(); got != base {
				t.Fatalf("closing the result did not restore the addresses view")
			}

			model, _ = m.Update(keyRunes("s"))
			m = model.(AddressesModel)
			for _, r := range "fail" {
				model, _ = m.Update(keyRune(r))
				m = model.(AddressesModel)
			}
			model, _ = m.Update(keyCode(tea.KeyEnter))
			m = model.(AddressesModel)
			errorView := m.View()
			if got := requireLineCount(t, errorView); got != inputLines {
				t.Fatalf("error changed line count from %d to %d", inputLines, got)
			}
			if got := requireTextPosition(t, errorView, "Sign Message"); got != titlePos {
				t.Fatalf("error moved the title from %+v to %+v", titlePos, got)
			}
			errPos := requireTextPosition(t, errorView, "signing rejected")
			if errPos.line != rowPos.line {
				t.Fatalf("error row at line %d, want %d", errPos.line, rowPos.line)
			}
			if got := requireTextPosition(t, errorView, "esc close"); got.line != footerPos.line {
				t.Fatalf("error footer at line %d, want %d", got.line, footerPos.line)
			}
			assertWithinTerminal(t, errorView, size.w, size.h)

			hardware := NewMockWalletManager()
			hardware.IsHardwareWalletFn = func() bool { return true }
			hardware.IsWatchOnlyFn = func() bool { return true }
			h := signAddressesModel(hardware, size.w, size.h)
			hBase := h.View()
			hLines := requireLineCount(t, hBase)
			labelPos := requireTextPosition(t, hBase, "No label")
			model, _ = h.Update(keyRunes("s"))
			h = model.(AddressesModel)
			noticeView := h.View()
			if got := requireLineCount(t, noticeView); got != hLines {
				t.Fatalf("notice changed line count from %d to %d", hLines, got)
			}
			noticePos := requireTextPosition(t, noticeView, "Message signing needs a seed wallet")
			if noticePos.line != labelPos.line {
				t.Fatalf("notice at line %d, want label line %d", noticePos.line, labelPos.line)
			}
			assertWithinTerminal(t, noticeView, size.w, size.h)
		})
	}
}

// The spent-from attribution must stay inside the fixed detail reserve.
func TestTxFlowSpentFromLayoutStable(t *testing.T) {
	var wantLines int
	var wantInputs, wantOutputs viewPosition
	for i, spent := range []string{"", "cold coin", strings.Repeat("a very long coin label ", 8)} {
		flow := txFlowFixture(3, 3)
		flow.Inputs[0].SpentFrom = spent
		v := TxFlowView{Flow: flow, Width: 80, Height: 24, Side: FlowInput}
		view := v.View()
		lines := requireLineCount(t, view)
		inputs := requireTextPosition(t, view, "Inputs")
		outputs := requireTextPosition(t, view, "Outputs")
		if i == 0 {
			wantLines, wantInputs, wantOutputs = lines, inputs, outputs
		} else if lines != wantLines || inputs != wantInputs || outputs != wantOutputs {
			t.Fatalf("spent-from %d: layout moved (%d lines, Inputs %+v, Outputs %+v)",
				i, lines, inputs, outputs)
		}
		assertFits(t, view, 80)
		if spent != "" && !strings.Contains(stripANSI(view), "spent from ") {
			t.Fatalf("spent-from %d missing from details:\n%s", i, stripANSI(view))
		}
	}
}
