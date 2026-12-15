package models

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
)

func testElectrumBackend(network, host string, port int) *backend.BackendConfig {
	return &backend.BackendConfig{
		Type:    backend.BackendTypeElectrum,
		Network: network,
		Electrum: &backend.ElectrumConfig{
			Host:   host,
			Port:   port,
			UseSSL: true,
		},
	}
}

func newSwitcherConfigManager(t *testing.T, cfg *config.AppConfig) *config.ConfigManager {
	t.Helper()
	cm, err := config.NewConfigManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if cfg != nil {
		if cfg.Version == 0 {
			cfg.Version = 1
		}
		if err := cm.Save(cfg); err != nil {
			t.Fatalf("save config: %v", err)
		}
	}
	return cm
}

func newSwitcherForTest(t *testing.T, network string, cfg *config.AppConfig) (ServerSwitcherModel, *config.ConfigManager, *MockWalletManager) {
	t.Helper()
	cm := newSwitcherConfigManager(t, cfg)
	mock := NewMockWalletManager()
	mock.GetNetworkFn = func() string { return network }
	m := NewServerSwitcherModel(mock, cm, StateSettings)
	m.width, m.height = 80, 24
	return m, cm, mock
}

func switcherEntryByName(m ServerSwitcherModel, name string) (switcherEntry, bool) {
	for _, e := range m.entries {
		if e.server.Name == name {
			return e, true
		}
	}
	return switcherEntry{}, false
}

func switcherHasHost(m ServerSwitcherModel, host string) bool {
	for _, e := range m.entries {
		if strings.EqualFold(e.server.Host, host) {
			return true
		}
	}
	return false
}

func selectSwitcherName(t *testing.T, m *ServerSwitcherModel, name string) {
	t.Helper()
	for i, e := range m.entries {
		if e.server.Name == name {
			m.cursor = i
			m.clampCursor()
			return
		}
	}
	t.Fatalf("entry %q not found", name)
}

func TestServerSwitcher_FiltersByWalletNetwork(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "main.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "Saved Main", Host: "saved-main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Saved Test", Host: "saved-test.example", Port: 40002, UseSSL: true, Network: "testnet"},
		},
		RecentServers: []backend.SavedServer{
			// Legacy entries with no network: only known public servers are offered.
			{Name: "Legacy Main", Host: "electrum.blockstream.info", Port: 50002, UseSSL: true},
			{Name: "Legacy Test", Host: "mempool.space", Port: 40002, UseSSL: true},
			{Name: "Legacy Unknown", Host: "unknown.example", Port: 50001},
			{Name: "Recent Main", Host: "recent-main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Recent Test", Host: "recent-test.example", Port: 40002, UseSSL: true, Network: "testnet"},
		},
	}

	mainModel, _, _ := newSwitcherForTest(t, "mainnet", cfg)
	if _, ok := switcherEntryByName(mainModel, "Saved Main"); !ok {
		t.Fatal("mainnet saved server missing")
	}
	if _, ok := switcherEntryByName(mainModel, "Recent Main"); !ok {
		t.Fatal("mainnet recent server missing")
	}
	if _, ok := switcherEntryByName(mainModel, "Legacy Main"); !ok {
		t.Fatal("legacy public mainnet recent server should be offered")
	}
	for _, name := range []string{"Saved Test", "Recent Test", "Legacy Test", "Legacy Unknown"} {
		if _, ok := switcherEntryByName(mainModel, name); ok {
			t.Fatalf("mainnet switcher offered %q", name)
		}
	}
	for _, host := range []string{"saved-test.example", "recent-test.example", "mempool.space", "unknown.example"} {
		if switcherHasHost(mainModel, host) {
			t.Fatalf("mainnet switcher offered host %q", host)
		}
	}
	for _, e := range mainModel.entries {
		if !e.server.MatchesNetwork("mainnet") {
			t.Fatalf("mainnet switcher entry %+v does not belong to mainnet", e.server)
		}
	}

	testModel, _, _ := newSwitcherForTest(t, "testnet4", cfg)
	if _, ok := switcherEntryByName(testModel, "Saved Test"); !ok {
		t.Fatal("testnet saved server missing")
	}
	if _, ok := switcherEntryByName(testModel, "Recent Test"); !ok {
		t.Fatal("testnet recent server missing")
	}
	if _, ok := switcherEntryByName(testModel, "Legacy Test"); !ok {
		t.Fatal("legacy public testnet recent server should be offered")
	}
	for _, name := range []string{"Saved Main", "Recent Main", "Legacy Main", "Legacy Unknown"} {
		if _, ok := switcherEntryByName(testModel, name); ok {
			t.Fatalf("testnet switcher offered %q", name)
		}
	}
	for _, host := range []string{"saved-main.example", "recent-main.example", "electrum.blockstream.info", "unknown.example"} {
		if switcherHasHost(testModel, host) {
			t.Fatalf("testnet switcher offered host %q", host)
		}
	}
	for _, e := range testModel.entries {
		if !e.server.MatchesNetwork("testnet") {
			t.Fatalf("testnet switcher entry %+v does not belong to testnet", e.server)
		}
	}
}

func TestServerSwitcher_MarksActiveServer(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "saved-main.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "Saved Main", Host: "saved-main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Other", Host: "other.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	m, _, _ := newSwitcherForTest(t, "mainnet", cfg)
	activeCount := 0
	for _, e := range m.entries {
		if e.active {
			activeCount++
			if e.server.Name != "Saved Main" {
				t.Fatalf("active entry = %q, want Saved Main", e.server.Name)
			}
		}
	}
	if activeCount != 1 {
		t.Fatalf("active entries = %d, want 1", activeCount)
	}
}

func TestServerSwitcher_EscClosesWithoutChanges(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "Saved Main", Host: "saved-main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	_, cmd := m.Update(keyCode(tea.KeyEsc))
	if cmd == nil {
		t.Fatal("esc returned no command")
	}
	assertNavigatesTo(t, cmd, StateSettings)
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "old.example" {
		t.Fatalf("esc changed backend to %q", loaded.Backend.Electrum.Host)
	}
}

func TestServerSwitcher_ConnectSavesConfigAndPreservesFields(t *testing.T) {
	cfg := &config.AppConfig{
		Version:          1,
		FirstRunComplete: true,
		LastWalletName:   "wallet",
		Backend:          testElectrumBackend("mainnet", "old.example", 50002),
		DisplayUnit:      config.DisplayUnitBitcoin,
		GapLimit:         30,
		AutoLockMinutes:  15,
		StealthMode:      true,
		ExplorerURL:      "https://mempool.space/tx/{txid}",
		SavedServers: []backend.SavedServer{
			{Name: "New Node", Host: "new.example", Port: 50003, UseSSL: true, Network: "mainnet"},
			{Name: "Test Node", Host: "test.example", Port: 40002, UseSSL: true, Network: "testnet"},
		},
		RecentServers: []backend.SavedServer{
			{Name: "Older", Host: "older.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	selectSwitcherName(t, &m, "New Node")
	var probed *backend.BackendConfig
	m.probe = func(c *backend.BackendConfig) error {
		probed = c
		return nil
	}
	model, cmd := m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	if cmd == nil {
		t.Fatal("enter returned no connect command")
	}
	msg, ok := extractMsg(cmd).(switcherConnectResultMsg)
	if !ok {
		t.Fatalf("connect result = %T", extractMsg(cmd))
	}
	model, cmd = m.Update(msg)
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherConnecting {
		t.Fatalf("mode = %v, want connecting", m.mode)
	}
	if probed == nil || probed.Electrum == nil || probed.Electrum.Host != "new.example" ||
		probed.Electrum.Port != 50003 || probed.Network != "mainnet" {
		t.Fatalf("probed backend = %+v", probed)
	}
	chosenMsg, ok := extractMsg(cmd).(BackendChosenMsg)
	if !ok {
		t.Fatalf("chosen msg = %T", extractMsg(cmd))
	}
	if chosenMsg.Then != StateSettings {
		t.Fatalf("Then = %v, want settings", chosenMsg.Then)
	}
	if chosenMsg.FallbackBackend == nil || chosenMsg.FallbackBackend.Electrum.Host != "old.example" {
		t.Fatalf("fallback backend = %+v", chosenMsg.FallbackBackend)
	}

	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "new.example" || loaded.Backend.Electrum.Port != 50003 ||
		loaded.Backend.Network != "mainnet" {
		t.Fatalf("saved backend = %+v", loaded.Backend)
	}
	if loaded.AutoLockMinutes != 15 || !loaded.StealthMode || loaded.GapLimit != 30 ||
		loaded.DisplayUnit != config.DisplayUnitBitcoin || loaded.ExplorerURL != cfg.ExplorerURL ||
		loaded.LastWalletName != "wallet" {
		t.Fatalf("unrelated config fields changed: %+v", loaded)
	}
	if len(loaded.SavedServers) != 2 || loaded.SavedServers[1].Name != "Test Node" {
		t.Fatalf("saved servers changed: %+v", loaded.SavedServers)
	}
	if len(loaded.RecentServers) < 2 || loaded.RecentServers[0].Host != "new.example" ||
		loaded.RecentServers[0].Network != "mainnet" || loaded.RecentServers[1].Host != "older.example" {
		t.Fatalf("recent servers = %+v", loaded.RecentServers)
	}
}

func TestServerSwitcher_ConnectFailureKeepsCurrentServer(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "New Node", Host: "new.example", Port: 50003, UseSSL: true, Network: "mainnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	m.probe = func(*backend.BackendConfig) error { return errors.New("dial failed") }
	model, cmd := m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(extractMsg(cmd))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherList {
		t.Fatalf("mode = %v, want list", m.mode)
	}
	if !strings.Contains(m.err, "Server not changed") || !strings.Contains(m.err, "dial failed") {
		t.Fatalf("err = %q", m.err)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "old.example" {
		t.Fatalf("failed switch changed backend to %q", loaded.Backend.Electrum.Host)
	}
}

func TestServerSwitcher_PinMismatchReTrustFlow(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "New Node", Host: "new.example", Port: 50003, UseSSL: true, Network: "mainnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	pe := &backend.PinMismatchError{
		Server:    "new.example:50003",
		Pinned:    strings.Repeat("a", 64),
		Presented: strings.Repeat("b", 64),
	}
	probeCalls := 0
	var probedHosts []string
	m.probe = func(c *backend.BackendConfig) error {
		probeCalls++
		probedHosts = append(probedHosts, c.Electrum.Host)
		if probeCalls <= 2 {
			return fmt.Errorf("connection failed: %w", pe)
		}
		return nil
	}
	var trusted *backend.PinMismatchError
	orig := trustPresentedKey
	trustPresentedKey = func(got *backend.PinMismatchError) error {
		trusted = got
		return nil
	}
	defer func() { trustPresentedKey = orig }()

	startConnect := func() switchResult {
		model, cmd := m.Update(keyCode(tea.KeyEnter))
		m = model.(ServerSwitcherModel)
		model, _ = m.Update(extractMsg(cmd))
		m = model.(ServerSwitcherModel)
		return switchResult{mode: m.mode, cmd: cmd}
	}

	// First enter: changed key must show the prompt and not save anything.
	startConnect()
	if m.mode != modeSwitcherPinPrompt {
		t.Fatalf("mode = %v, want pin prompt", m.mode)
	}
	view := stripANSI(m.View())
	for _, want := range []string{"Trust the new key", "Previously trusted", "Now presented", shortFingerprint(pe.Pinned), shortFingerprint(pe.Presented)} {
		if !strings.Contains(view, want) {
			t.Fatalf("pin prompt missing %q:\n%s", want, view)
		}
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "old.example" {
		t.Fatalf("pin prompt changed backend to %q", loaded.Backend.Electrum.Host)
	}

	// Any key other than y cancels and keeps the old server.
	model, cmd := m.Update(keyRunes("n"))
	m = model.(ServerSwitcherModel)
	if cmd != nil {
		// The command may be nil; a navigation would be wrong here.
		if _, ok := extractMsg(cmd).(NavigateMsg); ok {
			t.Fatal("cancelling re-trust navigated away")
		}
	}
	if m.mode != modeSwitcherList || trusted != nil || probeCalls != 1 {
		t.Fatalf("non-y must cancel without trusting: mode=%v trusted=%v calls=%d", m.mode, trusted, probeCalls)
	}
	loaded, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "old.example" {
		t.Fatal("cancelling re-trust changed backend")
	}

	// Re-enter, accept with y: trust then retry the same server once.
	startConnect()
	if m.mode != modeSwitcherPinPrompt {
		t.Fatalf("mode = %v, want pin prompt on second attempt", m.mode)
	}
	model, cmd = m.Update(keyRunes("y"))
	m = model.(ServerSwitcherModel)
	if trusted != pe {
		t.Fatalf("trusted = %+v, want presented mismatch", trusted)
	}
	if cmd == nil {
		t.Fatal("trusting returned no retry command")
	}
	retryMsg, ok := extractMsg(cmd).(switcherConnectResultMsg)
	if !ok || !retryMsg.retry {
		t.Fatalf("retry msg = %#v", retryMsg)
	}
	if probeCalls != 3 || len(probedHosts) < 3 || probedHosts[2] != "new.example" {
		t.Fatalf("retry did not probe the same server: calls=%d hosts=%v", probeCalls, probedHosts)
	}
	model, cmd = m.Update(retryMsg)
	m = model.(ServerSwitcherModel)
	chosen, ok := extractMsg(cmd).(BackendChosenMsg)
	if !ok {
		t.Fatalf("final msg = %T, want BackendChosenMsg", extractMsg(cmd))
	}
	if chosen.FallbackBackend == nil || chosen.FallbackBackend.Electrum.Host != "old.example" {
		t.Fatal("missing fallback backend")
	}
	loaded, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "new.example" {
		t.Fatalf("trusted server not saved, backend = %+v", loaded.Backend)
	}
}

func TestServerSwitcher_PinMismatchPersistsOnRetry(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "New Node", Host: "new.example", Port: 50003, UseSSL: true, Network: "mainnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	pe := &backend.PinMismatchError{Server: "new.example:50003", Pinned: strings.Repeat("a", 64), Presented: strings.Repeat("b", 64)}
	m.probe = func(*backend.BackendConfig) error { return pe }
	orig := trustPresentedKey
	trustPresentedKey = func(*backend.PinMismatchError) error { return nil }
	defer func() { trustPresentedKey = orig }()

	model, cmd := m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(extractMsg(cmd))
	m = model.(ServerSwitcherModel)
	model, cmd = m.Update(keyRunes("y"))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(extractMsg(cmd))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherList || !strings.Contains(m.err, "Server key changed again") {
		t.Fatalf("second mismatch: mode=%v err=%q", m.mode, m.err)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "old.example" {
		t.Fatal("second mismatch changed the backend")
	}
}

func TestServerSwitcher_AddEditRemoveSavedServersPerNetwork(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "Main A", Host: "a.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Test A", Host: "t.example", Port: 40002, UseSSL: true, Network: "testnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)

	// Add a mainnet server through the form.
	model, _ := m.Update(keyRunes("a"))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherForm || !m.CapturesTextInput() {
		t.Fatal("add did not open a text-input form")
	}
	m.formName.SetValue("Added")
	m.formHost.SetValue("added.example")
	m.formPort.SetValue("50003")
	m.formUseSSL = true
	m.formUseTor = true
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherList || !strings.Contains(m.status, "Added Added") {
		t.Fatalf("add failed: mode=%v err=%q status=%q", m.mode, m.err, m.status)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SavedServers) != 3 {
		t.Fatalf("saved count = %d, want 3", len(loaded.SavedServers))
	}
	added := loaded.SavedServers[2]
	if added.Name != "Added" || added.Host != "added.example" || added.Port != 50003 ||
		!added.UseSSL || !added.UseTor || added.Network != "mainnet" {
		t.Fatalf("added server = %+v", added)
	}
	if loaded.SavedServers[1].Name != "Test A" || loaded.SavedServers[1].Network != "testnet" {
		t.Fatalf("testnet server changed on add: %+v", loaded.SavedServers[1])
	}

	// Edit the newly added server, including toggling TLS and Tor.
	selectSwitcherName(t, &m, "Added")
	model, _ = m.Update(keyRunes("e"))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherForm || !m.formEditing {
		t.Fatal("edit did not open the form")
	}
	if m.formName.Value() != "Added" || m.formHost.Value() != "added.example" || m.formPort.Value() != "50003" {
		t.Fatalf("edit form prefilled wrong: %q %q %q", m.formName.Value(), m.formHost.Value(), m.formPort.Value())
	}
	m.formName.SetValue("Edited")
	m.formHost.SetValue("edited.example")
	m.formPort.SetValue("50004")
	for i := 0; i < 3; i++ {
		model, _ = m.Update(keyCode(tea.KeyDown))
		m = model.(ServerSwitcherModel)
	}
	model, _ = m.Update(keyRunes(" "))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(keyCode(tea.KeyDown))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(keyRune(' '))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherList || !strings.Contains(m.status, "Updated Edited") {
		t.Fatalf("edit failed: mode=%v err=%q status=%q", m.mode, m.err, m.status)
	}
	loaded, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	edited := loaded.SavedServers[2]
	if edited.Name != "Edited" || edited.Host != "edited.example" || edited.Port != 50004 ||
		edited.UseSSL || edited.UseTor || edited.Network != "mainnet" {
		t.Fatalf("edited server = %+v", edited)
	}
	if len(loaded.SavedServers) != 3 || loaded.SavedServers[1].Name != "Test A" {
		t.Fatalf("edit affected other servers: %+v", loaded.SavedServers)
	}

	// Removal requires confirmation.
	selectSwitcherName(t, &m, "Edited")
	model, _ = m.Update(keyRunes("x"))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherConfirmRemove {
		t.Fatalf("x did not open confirmation: mode=%v", m.mode)
	}
	if !strings.Contains(stripANSI(m.View()), "Remove saved server") {
		t.Fatal("confirmation prompt missing")
	}
	loaded, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SavedServers) != 3 {
		t.Fatal("x removed a server without confirmation")
	}
	model, _ = m.Update(keyRunes("n"))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherList || !strings.Contains(m.status, "Removal cancelled") {
		t.Fatalf("cancel removal: mode=%v status=%q", m.mode, m.status)
	}
	loaded, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SavedServers) != 3 {
		t.Fatal("cancelled removal changed config")
	}
	model, _ = m.Update(keyRunes("x"))
	m = model.(ServerSwitcherModel)
	model, _ = m.Update(keyRunes("y"))
	m = model.(ServerSwitcherModel)
	loaded, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SavedServers) != 2 {
		t.Fatalf("saved count after remove = %d, want 2", len(loaded.SavedServers))
	}
	for _, s := range loaded.SavedServers {
		if s.Name == "Edited" {
			t.Fatal("edited server was not removed")
		}
	}
	if loaded.SavedServers[1].Name != "Test A" || loaded.SavedServers[1].Network != "testnet" {
		t.Fatalf("removal affected other network: %+v", loaded.SavedServers)
	}
}

func TestServerSwitcher_AddEnforcesPerNetworkLimit(t *testing.T) {
	servers := make([]backend.SavedServer, 0, backend.MaxSavedServersPerNetwork)
	for i := 0; i < backend.MaxSavedServersPerNetwork; i++ {
		servers = append(servers, backend.SavedServer{
			Name:    fmt.Sprintf("Main %d", i),
			Host:    fmt.Sprintf("main%d.example", i),
			Port:    50002 + i,
			UseSSL:  true,
			Network: "mainnet",
		})
	}
	cfg := &config.AppConfig{
		Version:      1,
		Backend:      testElectrumBackend("mainnet", "main0.example", 50002),
		SavedServers: servers,
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	model, _ := m.Update(keyRunes("a"))
	m = model.(ServerSwitcherModel)
	m.formName.SetValue("Overflow")
	m.formHost.SetValue("overflow.example")
	m.formPort.SetValue("59999")
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherForm || !strings.Contains(m.err, "Limit of 20") {
		t.Fatalf("expected per-network limit error, got mode=%v err=%q", m.mode, m.err)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SavedServers) != backend.MaxSavedServersPerNetwork {
		t.Fatalf("saved count = %d, want %d", len(loaded.SavedServers), backend.MaxSavedServersPerNetwork)
	}
}

func TestServerSwitcher_AddRejectsDuplicateEndpoint(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "Main A", Host: "a.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	m, cm, _ := newSwitcherForTest(t, "mainnet", cfg)
	model, _ := m.Update(keyRunes("a"))
	m = model.(ServerSwitcherModel)
	m.formName.SetValue("Duplicate")
	m.formHost.SetValue("A.EXAMPLE")
	m.formPort.SetValue("50002")
	model, _ = m.Update(keyCode(tea.KeyEnter))
	m = model.(ServerSwitcherModel)
	if m.mode != modeSwitcherForm || !strings.Contains(m.err, "already saved") {
		t.Fatalf("expected duplicate error, mode=%v err=%q", m.mode, m.err)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.SavedServers) != 1 {
		t.Fatalf("duplicate added: %+v", loaded.SavedServers)
	}
}

type switchResult struct {
	mode switcherMode
	cmd  tea.Cmd
}

func TestRoot_ServerSwitcherHotkeyGating(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		SavedServers: []backend.SavedServer{
			{Name: "Saved Main", Host: "saved-main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	cm := newSwitcherConfigManager(t, cfg)
	mock := NewMockWalletManager()
	mock.IsUnlockedFn = func() bool { return true }
	mock.GetNetworkFn = func() string { return "mainnet" }
	r := NewRootModel(mock, cm)
	r.width, r.height = 80, 24

	// Opens from an unlocked screen and remembers where to return.
	model, _ := r.Update(NavigateMsg{Target: StateMainDashboard})
	r = model.(RootModel)
	model, _ = r.Update(keyRunes("O"))
	r = model.(RootModel)
	if r.state != StateServerSwitcher || r.serverSwitcherModel == nil {
		t.Fatalf("O did not open the switcher: state=%v", r.state)
	}
	if sw, ok := r.serverSwitcherModel.(ServerSwitcherModel); !ok || sw.returnTo != StateMainDashboard {
		t.Fatalf("switcher returnTo = %+v", r.serverSwitcherModel)
	}

	// Esc closes the switcher and returns to the previous screen.
	model, cmd := r.Update(keyCode(tea.KeyEsc))
	r = model.(RootModel)
	nav, ok := findMsgOfType[NavigateMsg](collectMsgs(cmd))
	if !ok || nav.Target != StateMainDashboard {
		t.Fatalf("esc msgs = %#v, want NavigateMsg dashboard", collectMsgs(cmd))
	}
	model, _ = r.Update(nav)
	r = model.(RootModel)
	if r.state != StateMainDashboard || r.serverSwitcherModel != nil {
		t.Fatalf("after esc: state=%v switcher=%v", r.state, r.serverSwitcherModel)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend.Electrum.Host != "old.example" {
		t.Fatal("opening and closing the switcher changed the backend")
	}

	// Locked wallet: hotkey does nothing.
	mock.IsUnlockedFn = func() bool { return false }
	r = NewRootModel(mock, cm)
	r.width, r.height = 80, 24
	r.state = StateMainDashboard
	r.mainDashboardModel = NewMainDashboardModel(mock, cm)
	model, _ = r.Update(keyRunes("O"))
	if got := model.(RootModel); got.state != StateMainDashboard || got.serverSwitcherModel != nil {
		t.Fatalf("locked wallet opened switcher: state=%v", got.state)
	}

	// Pre-unlock and setup screens never open the switcher, even when unlocked.
	mock.IsUnlockedFn = func() bool { return true }
	lockedStates := []struct {
		state AppState
		model screenModel
	}{
		{StateSplash, NewSplashModel()},
		{StateWalletSetup, NewWalletSetupModel(mock, cm)},
		{StateUnlock, NewUnlockModel(mock)},
		{StateConnectionSetup, NewConnectionSetupModel(cm, false)},
	}
	for _, tc := range lockedStates {
		r = NewRootModel(mock, cm)
		r.state = tc.state
		r.setActiveModel(tc.state, tc.model)
		model, _ = r.Update(keyRunes("O"))
		if got := model.(RootModel); got.state != tc.state || got.serverSwitcherModel != nil {
			t.Fatalf("state %v opened switcher: got state %v", tc.state, got.state)
		}
	}

	// Dashboard re-trust prompt captures text input: hotkey must not fire.
	r = NewRootModel(mock, cm)
	r.state = StateMainDashboard
	dash := NewMainDashboardModel(mock, cm)
	dash.retrustPrompt = &backend.PinMismatchError{Server: "electrum.example:50002"}
	r.mainDashboardModel = dash
	model, _ = r.Update(keyRunes("O"))
	if got := model.(RootModel); got.state != StateMainDashboard || got.serverSwitcherModel != nil {
		t.Fatal("hotkey fired while dashboard re-trust prompt was active")
	}

	// Switcher add form captures text input: O is typed into the field.
	r = NewRootModel(mock, cm)
	r.width, r.height = 80, 24
	model, _ = r.Update(NavigateMsg{Target: StateServerSwitcher})
	r = model.(RootModel)
	model, _ = r.Update(keyRunes("a"))
	r = model.(RootModel)
	model, _ = r.Update(keyRunes("O"))
	r = model.(RootModel)
	sw, ok := r.serverSwitcherModel.(ServerSwitcherModel)
	if !ok {
		t.Fatal("switcher model missing")
	}
	if r.state != StateServerSwitcher || sw.mode != modeSwitcherForm {
		t.Fatalf("O left the form: state=%v mode=%v", r.state, sw.mode)
	}
	if sw.formName.Value() != "O" {
		t.Fatalf("O was not typed into the form field: %q", sw.formName.Value())
	}
}

func TestRoot_BackendChangedClearsPerServerCaches(t *testing.T) {
	cm := newSwitcherConfigManager(t, &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
	})
	mock := NewMockWalletManager()
	mock.IsUnlockedFn = func() bool { return true }
	mock.GetNetworkFn = func() string { return "mainnet" }
	r := NewRootModel(mock, cm)
	r.width, r.height = 80, 24
	r.state = StateSettings
	r.feesModel = NewFeesModel(mock, cm)
	r.settingsModel = NewSettingsModel(mock, cm)
	r.transactionHistoryModel = NewTransactionHistoryModel(mock)
	r.connectionSetupModel = NewConnectionSetupModel(cm, true)
	r.addressesModel = NewAddressesModel(mock, cm)
	r.utxosModel = NewUTXOsModel(mock, cm)
	r.receiveModel = NewReceiveModel(mock)
	r.sendModel = NewSendModel(mock, 500, nil)
	dash := NewMainDashboardModel(mock, cm)
	dash.width, dash.height = 80, 24
	dash.balance = 999
	dash.balanceLoaded = true
	dash.loading = false
	dash.blockHeight = 123
	dash.retrustPrompt = &backend.PinMismatchError{Server: "old.example:50002"}
	dash.retrustErr = errors.New("old trust error")
	dash.recentTxs = []api.Transaction{{TxID: "old"}}
	dash.recentTxTotal = 1
	r.mainDashboardModel = dash

	oldGen, oldStop := r.listenGen, r.listenStop
	out, _ := r.Update(BackendChangedMsg{Then: StateMainDashboard})
	r = out.(RootModel)

	if r.listenGen != oldGen+1 {
		t.Fatalf("listenGen = %d, want %d", r.listenGen, oldGen+1)
	}
	select {
	case <-oldStop:
	default:
		t.Fatal("old listener was not stopped")
	}
	if r.state != StateMainDashboard {
		t.Fatalf("state = %v, want dashboard", r.state)
	}
	if r.feesModel != nil || r.settingsModel != nil || r.transactionHistoryModel != nil ||
		r.connectionSetupModel != nil || r.addressesModel != nil || r.utxosModel != nil ||
		r.receiveModel != nil || r.sendModel != nil {
		t.Fatal("per-server UI models survived a backend change")
	}
	updatedDash, ok := r.mainDashboardModel.(MainDashboardModel)
	if !ok {
		t.Fatalf("dashboard type = %T", r.mainDashboardModel)
	}
	if updatedDash.balance != 0 || updatedDash.balanceLoaded || !updatedDash.loading ||
		updatedDash.blockHeight != 0 || updatedDash.retrustPrompt != nil || updatedDash.retrustErr != nil ||
		len(updatedDash.recentTxs) != 0 || updatedDash.recentTxTotal != 0 {
		t.Fatalf("dashboard kept old server data: %+v", updatedDash)
	}
}

func TestRoot_FailedApplyRestoresFallbackBackend(t *testing.T) {
	oldBackend := testElectrumBackend("mainnet", "old.example", 50002)
	newBackend := testElectrumBackend("mainnet", "new.example", 50003)
	cfg := &config.AppConfig{
		Version:          1,
		FirstRunComplete: true,
		Backend:          newBackend,
		AutoLockMinutes:  15,
		StealthMode:      true,
		ExplorerURL:      "https://mempool.space/tx/{txid}",
		SavedServers: []backend.SavedServer{
			{Name: "New Node", Host: "new.example", Port: 50003, UseSSL: true, Network: "mainnet"},
		},
	}
	cm := newSwitcherConfigManager(t, cfg)
	mock := NewMockWalletManager()
	mock.SetBackendFn = func(backend.BitcoinBackend) error { return errors.New("connection lost") }
	r := NewRootModel(mock, cm)

	msg, ok := r.applySavedBackend(StateSettings, oldBackend)().(BackendChangedMsg)
	if !ok {
		t.Fatal("applySavedBackend did not return BackendChangedMsg")
	}
	if msg.Err == nil || msg.Then != StateSettings {
		t.Fatalf("msg = %+v, want error back to settings", msg)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend == nil || loaded.Backend.Electrum.Host != "old.example" {
		t.Fatalf("config backend = %+v, want previous server", loaded.Backend)
	}
	if loaded.AutoLockMinutes != 15 || !loaded.StealthMode || loaded.ExplorerURL != cfg.ExplorerURL ||
		len(loaded.SavedServers) != 1 {
		t.Fatalf("restore changed unrelated config: %+v", loaded)
	}
}
