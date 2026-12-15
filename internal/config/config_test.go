package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/backend"
)

func newTestConfigManager(t *testing.T) *ConfigManager {
	t.Helper()
	cm, err := NewConfigManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return cm
}

func TestConfigWithoutBackendStillLoads(t *testing.T) {
	cm := newTestConfigManager(t)
	// This is the config written during onboarding before a server exists.
	if err := cm.Save(&AppConfig{Version: 1, FirstRunComplete: true, LastWalletName: "w"}); err != nil {
		t.Fatalf("saving a partial config failed: %v", err)
	}
	info, err := os.Stat(cm.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("config mode = %o, want 600", perm)
		}
	}
	got, err := cm.Load()
	if err != nil {
		t.Fatalf("loading a partial config failed: %v", err)
	}
	if got == nil || got.LastWalletName != "w" || !got.FirstRunComplete {
		t.Fatalf("config = %+v", got)
	}
}

func TestLoadNormalizesNetworkAlias(t *testing.T) {
	cm := newTestConfigManager(t)
	raw := `{
  "version": 1,
  "backend": {
    "type": "electrum",
    "network": "testnet4",
    "electrum": {"host": "electrum.example.com", "port": 50002, "use_ssl": true}
  }
}`
	if err := os.WriteFile(cm.ConfigPath(), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Backend.Network != "testnet" {
		t.Fatalf("network = %q, want testnet", got.Backend.Network)
	}
}

func TestLoadRejectsCredentialRedirectionHost(t *testing.T) {
	cm := newTestConfigManager(t)
	raw := `{
  "version": 1,
  "backend": {
    "type": "rpc",
    "network": "mainnet",
    "rpc": {"host": "127.0.0.1@attacker.example", "port": 8332, "username": "u", "password": "p"}
  }
}`
	if err := os.WriteFile(cm.ConfigPath(), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Load(); err == nil {
		t.Fatal("config with userinfo in the host was accepted")
	}
}

func TestLoadRejectsOversizedConfig(t *testing.T) {
	cm := newTestConfigManager(t)
	data := strings.Repeat(" ", maxConfigSize+1)
	if err := os.WriteFile(cm.ConfigPath(), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cm.Load(); err == nil {
		t.Fatal("oversized config was accepted")
	}
}

func TestSaveRejectsInvalidBackend(t *testing.T) {
	cm := newTestConfigManager(t)
	cfg := &AppConfig{
		Version: 1,
		Backend: &backend.BackendConfig{
			Type:    backend.BackendTypeElectrum,
			Network: "mainnet",
			Electrum: &backend.ElectrumConfig{
				Host: "electrum.example.com",
				Port: 70000,
			},
		},
	}
	if err := cm.Save(cfg); err == nil {
		t.Fatal("config with an invalid port was saved")
	}
	if _, err := os.Stat(filepath.Clean(cm.ConfigPath())); !os.IsNotExist(err) {
		t.Fatalf("invalid config was written to disk: %v", err)
	}
}

func TestValidateExplorerURL(t *testing.T) {
	cm := newTestConfigManager(t)
	tests := []struct {
		name      string
		explorer  string
		wantValid bool
	}{
		{name: "empty default", explorer: "", wantValid: true},
		{name: "off", explorer: "off", wantValid: true},
		{name: "https template", explorer: "https://mempool.example.com/tx/{txid}", wantValid: true},
		{name: "http template", explorer: "http://localhost:8080/tx/{txid}", wantValid: true},
		{name: "missing placeholder", explorer: "https://mempool.example.com/tx/", wantValid: false},
		{name: "bad scheme", explorer: "ftp://mempool.example.com/tx/{txid}", wantValid: false},
		{name: "no scheme", explorer: "mempool.example.com/tx/{txid}", wantValid: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &AppConfig{Version: 1, ExplorerURL: tt.explorer}
			got := cm.Validate(cfg)
			if got.Valid != tt.wantValid {
				t.Fatalf("Validate(explorer_url=%q).Valid = %v, want %v (errors: %+v)",
					tt.explorer, got.Valid, tt.wantValid, got.Errors)
			}
		})
	}
}

func TestLoadExplorerURL(t *testing.T) {
	cm := newTestConfigManager(t)
	raw := `{"version":1,"first_run_complete":true,"explorer_url":"off"}`
	if err := os.WriteFile(cm.ConfigPath(), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.ExplorerURL != "off" {
		t.Fatalf("explorer_url = %q, want off", got.ExplorerURL)
	}

	rawOld := `{"version":1,"first_run_complete":true}`
	if err := os.WriteFile(cm.ConfigPath(), []byte(rawOld), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = cm.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.ExplorerURL != "" {
		t.Fatalf("old config explorer_url = %q, want empty", got.ExplorerURL)
	}
}

func TestLoadOldConfigWithoutSavedServers(t *testing.T) {
	cm := newTestConfigManager(t)
	raw := `{
  "version": 1,
  "first_run_complete": true,
  "last_wallet_name": "old-wallet",
  "backend": {
    "type": "electrum",
    "network": "mainnet",
    "electrum": {"host": "electrum.blockstream.info", "port": 50002, "use_ssl": true}
  },
  "recent_servers": [
    {"name": "Blockstream", "host": "electrum.blockstream.info", "port": 50002, "use_ssl": true}
  ],
  "display_unit": "bitcoin",
  "gap_limit": 30,
  "auto_lock_minutes": 15,
  "stealth_mode": true
}`
	if err := os.WriteFile(cm.ConfigPath(), []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := cm.Load()
	if err != nil {
		t.Fatalf("old config failed to load: %v", err)
	}
	if got.SavedServers != nil {
		t.Fatalf("saved servers = %+v, want nil for old config", got.SavedServers)
	}
	if len(got.RecentServers) != 1 || got.RecentServers[0].Name != "Blockstream" || got.RecentServers[0].Network != "" {
		t.Fatalf("recent servers = %+v", got.RecentServers)
	}
	if got.AutoLockMinutes != 15 || !got.StealthMode || got.GapLimit != 30 || got.DisplayUnit != DisplayUnitBitcoin {
		t.Fatalf("old fields changed: %+v", got)
	}
	// Re-saving an old config keeps the new field omitted.
	if err := cm.Save(got); err != nil {
		t.Fatalf("save: %v", err)
	}
	data, err := os.ReadFile(cm.ConfigPath())
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if _, ok := doc["saved_servers"]; ok {
		t.Fatalf("old config gained saved_servers:\n%s", data)
	}
	recent := doc["recent_servers"].([]any)[0].(map[string]any)
	if _, ok := recent["network"]; ok {
		t.Fatalf("legacy recent server gained a network field:\n%s", data)
	}
}

func TestSavedServersPersistPerNetwork(t *testing.T) {
	cm := newTestConfigManager(t)
	cfg := &AppConfig{
		Version:          1,
		FirstRunComplete: true,
		SavedServers: []backend.SavedServer{
			{Name: "Main", Host: "main.example", Port: 50002, UseSSL: true, Network: "mainnet"},
			{Name: "Test", Host: "test.example", Port: 40002, UseSSL: true, Network: "testnet4"},
		},
	}
	if err := cm.Save(cfg); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := cm.Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(got.SavedServers) != 2 || got.SavedServers[0].Network != "mainnet" || got.SavedServers[1].Network != "testnet" {
		t.Fatalf("saved servers = %+v", got.SavedServers)
	}
}

func TestValidateSavedServersBoundsAndFields(t *testing.T) {
	cases := []struct {
		name    string
		servers []backend.SavedServer
		wantOK  bool
	}{
		{name: "valid", servers: []backend.SavedServer{{Host: "server.example", Port: 50002, Network: "mainnet"}}, wantOK: true},
		{name: "bad host", servers: []backend.SavedServer{{Host: "127.0.0.1@evil.example", Port: 50002}}, wantOK: false},
		{name: "bad port", servers: []backend.SavedServer{{Host: "server.example", Port: 70000}}, wantOK: false},
		{name: "bad network", servers: []backend.SavedServer{{Host: "server.example", Port: 50002, Network: "regtest"}}, wantOK: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cm := newTestConfigManager(t)
			res := cm.Validate(&AppConfig{Version: 1, SavedServers: tc.servers})
			if res.Valid != tc.wantOK {
				t.Fatalf("valid = %v, want %v (errors %+v)", res.Valid, tc.wantOK, res.Errors)
			}
		})
	}

	many := make([]backend.SavedServer, MaxSavedServersTotal+1)
	for i := range many {
		many[i] = backend.SavedServer{Host: "server.example", Port: 50002 + i, Network: "mainnet"}
	}
	cm := newTestConfigManager(t)
	if res := cm.Validate(&AppConfig{Version: 1, SavedServers: many}); res.Valid {
		t.Fatal("config with too many saved servers should be rejected")
	}
}
