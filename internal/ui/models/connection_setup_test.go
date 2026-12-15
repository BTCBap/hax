package models

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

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
		SavedServers: []backend.SavedServer{
			{Name: "Main Saved", Host: "main-saved.example", Port: 50002, UseSSL: true, Network: "mainnet"},
		},
	}
	cm := newSwitcherConfigManager(t, cfg)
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

	// Delete the first mainnet recent entry from the list.
	m.step = StepConfigureElectrum
	m.cursor = len(backend.PublicElectrumServers["mainnet"])
	m.customServer = false
	model, _ := m.Update(keyRunes("x"))
	m = model.(ConnectionSetupModel)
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
	if loaded.AutoLockMinutes != 15 || !loaded.StealthMode || len(loaded.SavedServers) != 1 ||
		loaded.SavedServers[0].Name != "Main Saved" {
		t.Fatalf("deleting a recent server changed other config: %+v", loaded)
	}

	// Other networks' recent entries remain available in the model.
	m.setNetwork("testnet")
	if got := names(m.recentServers); len(got) != 2 || got[0] != "Test Recent" || got[1] != "Legacy Test Public" {
		t.Fatalf("testnet recent servers after mainnet delete = %v", got)
	}
}
