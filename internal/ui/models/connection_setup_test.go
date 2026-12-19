package models

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/wallet"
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

func newConnectionConfigManager(t *testing.T, cfg *config.AppConfig) *config.ConfigManager {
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

func newTestConnectionSetupModel(t *testing.T, returnToSettings bool) ConnectionSetupModel {
	t.Helper()
	cm, err := config.NewConfigManager(t.TempDir())
	if err != nil {
		t.Fatalf("failed to create config manager: %v", err)
	}
	return NewConnectionSetupModel(cm, returnToSettings)
}

func TestNewConnectionSetupModel_InitialState(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	if m.step != StepChooseBackend {
		t.Errorf("expected initial step StepChooseBackend, got %d", m.step)
	}
	if m.cursor != 0 {
		t.Error("expected cursor=0")
	}
	if m.buttonState != ButtonConnect {
		t.Errorf("expected buttonState ButtonConnect, got %d", m.buttonState)
	}
	if !m.useSSL {
		t.Error("expected useSSL=true by default")
	}
	if m.network != "testnet" {
		t.Errorf("expected network=testnet, got %q", m.network)
	}
	if m.returnToSettings {
		t.Error("expected returnToSettings=false")
	}
}

func TestConnectionSetup_ReturnToSettingsFlag(t *testing.T) {
	m := newTestConnectionSetupModel(t, true)
	if !m.returnToSettings {
		t.Error("expected returnToSettings=true when created with flag")
	}
}

func TestConnectionSetup_EscFromChooseBackend_Quits(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	_, cmd := m.Update(keyCode(tea.KeyEsc))
	if cmd == nil {
		t.Fatal("expected a command from esc")
	}
	msg := extractMsg(cmd)
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected tea.QuitMsg from esc at StepChooseBackend, got %T", msg)
	}
}

func TestConnectionSetup_EscFromChooseBackend_ReturnsToSettings(t *testing.T) {
	m := newTestConnectionSetupModel(t, true)
	_, cmd := m.Update(keyCode(tea.KeyEsc))
	assertNavigatesTo(t, cmd, StateSettings)
}

func TestConnectionSetup_SelectElectrum(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	// Cursor starts at 0 (Electrum). Press enter to select.
	model, _ := m.Update(keyCode(tea.KeyEnter))
	updated := model.(ConnectionSetupModel)
	if updated.step != StepConfigureElectrum {
		t.Errorf("expected step StepConfigureElectrum, got %d", updated.step)
	}
}

func TestConnectionSetup_CursorNavigation(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)

	// Move down
	model, _ := m.Update(keyCode(tea.KeyDown))
	updated := model.(ConnectionSetupModel)
	if updated.cursor != 1 {
		t.Errorf("expected cursor=1 after down, got %d", updated.cursor)
	}

	// Move down again (should not exceed bounds)
	model, _ = updated.Update(keyCode(tea.KeyDown))
	updated = model.(ConnectionSetupModel)
	if updated.cursor != 1 {
		t.Errorf("expected cursor=1 (clamped), got %d", updated.cursor)
	}

	// Move up
	model, _ = updated.Update(keyCode(tea.KeyUp))
	updated = model.(ConnectionSetupModel)
	if updated.cursor != 0 {
		t.Errorf("expected cursor=0 after up, got %d", updated.cursor)
	}
}

func TestConnectionSetup_EscFromConfigureElectrum_GoesBack(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	// Enter Electrum config
	model, _ := m.Update(keyCode(tea.KeyEnter))
	updated := model.(ConnectionSetupModel)
	if updated.step != StepConfigureElectrum {
		t.Fatalf("precondition: expected StepConfigureElectrum, got %d", updated.step)
	}
	// Press esc to go back
	model, _ = updated.Update(keyCode(tea.KeyEsc))
	updated = model.(ConnectionSetupModel)
	if updated.step != StepChooseBackend {
		t.Errorf("expected StepChooseBackend after esc, got %d", updated.step)
	}
}

func TestConnectionSetup_WindowSizeMsg(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 50})
	updated := model.(ConnectionSetupModel)
	if updated.width != 100 {
		t.Errorf("expected width=100, got %d", updated.width)
	}
	if updated.height != 50 {
		t.Errorf("expected height=50, got %d", updated.height)
	}
}

func TestConnectionSetup_View_ShowsBackendOptions(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	view := m.View()
	expected := []string{
		"Connection Setup",
		"Electrum Server",
		"Bitcoin Core RPC",
	}
	for _, s := range expected {
		if !strings.Contains(view, s) {
			t.Errorf("connection setup view should contain %q", s)
		}
	}
}

func TestConnectionSetup_CtrlC_Quits(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil {
		t.Fatal("expected a command from ctrl+c")
	}
	msg := extractMsg(cmd)
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Errorf("expected tea.QuitMsg from ctrl+c, got %T", msg)
	}
}

func TestConnectionSetup_RPCConfigIncludesCookieFile(t *testing.T) {
	m := newTestConnectionSetupModel(t, false)
	m.step = StepConfigureRPC
	m.selectedBackendType = backend.BackendTypeRPC
	m.network = "testnet"
	m.hostInput.SetValue("127.0.0.1")
	m.portInput.SetValue("8332")
	m.cookieInput.SetValue("~/.bitcoin/.cookie")

	model, _ := m.Update(keyCode(tea.KeyEnter))
	updated := model.(ConnectionSetupModel)
	if updated.step != StepTestConnection {
		t.Fatalf("expected cookie-only RPC form to pass validation, got step %d", updated.step)
	}
	cfg := updated.buildBackendConfig()
	if cfg.RPC == nil || cfg.RPC.CookieFile != "~/.bitcoin/.cookie" {
		t.Fatalf("expected CookieFile in RPC config, got %+v", cfg.RPC)
	}
	if cfg.Type != backend.BackendTypeRPC {
		t.Fatalf("expected RPC backend, got %s", cfg.Type)
	}
}

func TestConnectionSetup_RecentServersFilteredByNetworkAndRemovalPreservesOthers(t *testing.T) {
	cfg := &config.AppConfig{
		Version:         1,
		Backend:         testElectrumBackend("mainnet", "main.example", 50002),
		AutoLockMinutes: 15,
		StealthMode:     true,
		RecentServers: []backend.SavedServer{
			{Name: "Main Recent", Host: "main-recent.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Test Recent", Host: "test-recent.example", Port: 40002, UseSSL: true, Network: "testnet"},
			{Name: "Legacy Main Public", Host: "electrum.blockstream.info", Port: 50002, UseSSL: true},
			{Name: "Legacy Test Public", Host: "mempool.space", Port: 40002, UseSSL: true},
			{Name: "Legacy Unknown", Host: "unknown.example", Port: 50001},
		},
	}
	cm := newConnectionConfigManager(t, cfg)
	m := NewConnectionSetupModel(cm, false)

	names := func(servers []backend.SavedServer) []string {
		out := make([]string, len(servers))
		for i, s := range servers {
			out[i] = s.Name
		}
		return out
	}
	if got := names(m.recentServers); len(got) != 2 || got[0] != "Test Recent" || got[1] != "Legacy Test Public" {
		t.Fatalf("default testnet recent servers = %v", got)
	}

	m.setNetwork("mainnet")
	if got := names(m.recentServers); len(got) != 2 || got[0] != "Main Recent" || got[1] != "Legacy Main Public" {
		t.Fatalf("mainnet recent servers = %v", got)
	}

	// Removing asks for confirmation first; another key cancels.
	m.step = StepConfigureElectrum
	m.cursor = len(backend.PublicElectrumServers["mainnet"])
	m.customServer = false
	model, _ := m.Update(keyRunes("x"))
	m = model.(ConnectionSetupModel)
	if m.pendingRemove == nil || m.pendingRemove.Host != "main-recent.example" {
		t.Fatalf("pendingRemove = %+v, want main-recent.example", m.pendingRemove)
	}
	if got := names(m.recentServers); len(got) != 2 {
		t.Fatalf("x deleted without confirmation: %v", got)
	}
	model, _ = m.Update(keyRunes("n"))
	m = model.(ConnectionSetupModel)
	if m.pendingRemove != nil || len(m.recentServers) != 2 {
		t.Fatalf("cancel changed recent servers: pending=%v servers=%v", m.pendingRemove, names(m.recentServers))
	}

	model, _ = m.Update(keyRunes("x"))
	m = model.(ConnectionSetupModel)
	model, _ = m.Update(keyRunes("y"))
	m = model.(ConnectionSetupModel)
	if m.pendingRemove != nil {
		t.Fatal("confirmation still pending after y")
	}
	if got := names(m.recentServers); len(got) != 1 || got[0] != "Legacy Main Public" {
		t.Fatalf("recent servers after delete = %v", got)
	}

	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, rs := range loaded.RecentServers {
		if rs.Host == "main-recent.example" {
			t.Fatal("deleted recent server still in config")
		}
	}
	if len(loaded.RecentServers) != 4 {
		t.Fatalf("config recent count = %d, want 4", len(loaded.RecentServers))
	}
	if loaded.AutoLockMinutes != 15 || !loaded.StealthMode {
		t.Fatalf("deleting a recent server changed other config: %+v", loaded)
	}

	// Other networks' recent entries remain available in the model.
	m.setNetwork("testnet")
	if got := names(m.recentServers); len(got) != 2 || got[0] != "Test Recent" || got[1] != "Legacy Test Public" {
		t.Fatalf("testnet recent servers after mainnet delete = %v", got)
	}
}

func TestConnectionSetup_FromSettingsCarriesFallbackBackend(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "main.example", 50002),
		RecentServers: []backend.SavedServer{
			{Name: "Main", Host: "main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	cm := newConnectionConfigManager(t, cfg)
	m := NewConnectionSetupModel(cm, true)
	m.step = StepConnectionComplete
	_, cmd := m.Update(keyCode(tea.KeyEnter))
	msg, ok := cmd().(BackendChosenMsg)
	if !ok || msg.Then != StateSettings {
		t.Fatalf("got %#v, want BackendChosenMsg back to settings", msg)
	}
	if msg.FallbackBackend == nil || msg.FallbackBackend.Electrum == nil ||
		msg.FallbackBackend.Electrum.Host != "main.example" {
		t.Fatalf("fallback backend = %+v, want previous main.example", msg.FallbackBackend)
	}
}

func TestFailedServerSwitchRestoresPreviousConfig(t *testing.T) {
	cfg := &config.AppConfig{
		Version: 1,
		Backend: testElectrumBackend("mainnet", "old.example", 50002),
		RecentServers: []backend.SavedServer{
			{Name: "Old", Host: "old.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	cm := newConnectionConfigManager(t, cfg)
	mock := NewMockWalletManager()
	mock.SetBackendFn = func(backend.BitcoinBackend) error { return errors.New("connection refused") }

	cs := NewConnectionSetupModel(cm, true)
	cs.setNetwork("mainnet")
	cs.step = StepConfigureElectrum
	cs.customServer = true
	cs.selectedBackendType = backend.BackendTypeElectrum
	cs.hostInput.SetValue("new.example")
	cs.portInput.SetValue("50003")
	cs.selectedServer = cs.cursor
	if err := cs.saveConfig(); err != nil {
		t.Fatalf("saveConfig: %v", err)
	}
	cs.step = StepConnectionComplete
	_, chosen := cs.Update(keyCode(tea.KeyEnter))
	chosenMsg := chosen().(BackendChosenMsg)

	r := NewRootModel(mock, cm)
	_, apply := r.Update(chosenMsg)
	if apply == nil {
		t.Fatal("applySavedBackend returned no command")
	}
	applied, ok := apply().(BackendChangedMsg)
	if !ok || applied.Err == nil {
		t.Fatalf("applied = %#v, want a BackendChangedMsg error", applied)
	}
	loaded, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Backend == nil || loaded.Backend.Electrum == nil || loaded.Backend.Electrum.Host != "old.example" {
		t.Fatalf("config kept failed backend: %+v", loaded.Backend)
	}
}

func TestConnectionSetup_KeyChangeShowsRetrustPath(t *testing.T) {
	m := newTestConnectionSetupModel(t, true)
	m.width, m.height = 80, 24
	m.step = StepTestConnection
	pe := &backend.PinMismatchError{Server: "electrum.example:50002", Pinned: "aa", Presented: "bb"}
	model, _ := m.Update(ConnectionTestMsg{Success: true, PinMismatch: pe})
	m = model.(ConnectionSetupModel)
	if m.buttonState != ButtonSuccess || m.pinMismatch != pe {
		t.Fatalf("state = %v pinMismatch=%v, want success with mismatch", m.buttonState, m.pinMismatch)
	}
	view := stripANSI(m.View())
	if !strings.Contains(view, "Server key changed") {
		t.Fatalf("test step does not mention changed key:\n%s", view)
	}
	m.step = StepConnectionComplete
	complete := stripANSI(m.View())
	if !strings.Contains(complete, "Server key changed") ||
		!strings.Contains(complete, "confirm the new key on the dashboard") {
		t.Fatalf("complete step hides changed key:\n%s", complete)
	}
}

func TestConnectionSetup_KeyChangeRoutesToDashboard(t *testing.T) {
	cfg := &config.AppConfig{Version: 1, Backend: testElectrumBackend("mainnet", "new.example", 50002)}
	cm := newConnectionConfigManager(t, cfg)
	pe := &backend.PinMismatchError{Server: "new.example:50002", Pinned: "aa", Presented: "bb"}
	mock := NewMockWalletManager()
	mock.IsUnlockedFn = func() bool { return true }
	mock.GetStateFn = func() wallet.WalletStateSnapshot {
		return wallet.WalletStateSnapshot{Status: wallet.SyncStatusError, LastError: pe}
	}

	r := NewRootModel(mock, cm)
	_, cmd := r.Update(BackendChosenMsg{Then: StateSettings})
	if cmd == nil {
		t.Fatal("no apply command")
	}
	raw := cmd()
	msg, ok := raw.(BackendChangedMsg)
	if !ok {
		t.Fatalf("got %T, want BackendChangedMsg", raw)
	}
	if msg.Err != nil {
		t.Fatalf("err = %v", msg.Err)
	}
	if msg.Then != StateMainDashboard {
		t.Fatalf("Then = %v, want dashboard for re-trust", msg.Then)
	}
}
