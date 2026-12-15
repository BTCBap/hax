package models

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
)

func writeSendFeeConfig(t *testing.T, cfg *config.AppConfig) *config.ConfigManager {
	t.Helper()
	dir := t.TempDir()
	cm, err := config.NewConfigManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	return cm
}

func electrumSendConfig(host string) *config.AppConfig {
	return &config.AppConfig{
		Version: 1,
		Backend: &backend.BackendConfig{
			Type:    backend.BackendTypeElectrum,
			Network: "mainnet",
			Electrum: &backend.ElectrumConfig{
				Host: host,
				Port: 50001,
			},
		},
	}
}

// enterSendFeeStep drives the send flow through UTXO selection so the fee
// step entry path resolves the server label.
func enterSendFeeStep(t *testing.T, cm *config.ConfigManager) SendModel {
	t.Helper()
	m := NewSendModel(NewMockWalletManager(), 100_000, testUTXOs())
	m.configManager = cm
	m.step = SendStepUTXOSelection
	m.recipients = []Recipient{{
		Address: "tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx",
		Amount:  10_000,
	}}
	m.utxos = testUTXOs()
	m.utxoSelected = []bool{true, true, true}
	m.cursor = 0

	updated, _ := m.Update(keyCode(tea.KeyTab))
	sm := asSendModel(t, updated)
	if sm.step != SendStepFee {
		t.Fatalf("expected fee step after tab, got %v", sm.step)
	}
	return sm
}

func TestSend_FeeStepShowsFeeSource(t *testing.T) {
	tests := []struct {
		name       string
		cfg        *config.AppConfig
		wantServer string
	}{
		{
			name:       "electrum host",
			cfg:        electrumSendConfig("electrum.example.com"),
			wantServer: "electrum.example.com",
		},
		{
			name: "bitcoin core rpc",
			cfg: &config.AppConfig{
				Version: 1,
				Backend: &backend.BackendConfig{
					Type:    backend.BackendTypeRPC,
					Network: "mainnet",
					RPC: &backend.RPCConfig{
						Host:     "127.0.0.1",
						Port:     8332,
						Username: "rpcuser",
						Password: "rpcsecret",
					},
				},
			},
			wantServer: "127.0.0.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cm := writeSendFeeConfig(t, tt.cfg)
			m := enterSendFeeStep(t, cm)
			m.width, m.height = 80, 24

			loadingView := stripANSI(m.View())
			if !strings.Contains(loadingView, "Estimates from "+tt.wantServer) {
				t.Fatalf("loading fee step should name its source:\n%s", loadingView)
			}

			updated, _ := m.Update(FeeEstimatesMsg{Estimates: testFeeEstimates()})
			sm := asSendModel(t, updated)
			if sm.feeUpdatedAt.IsZero() {
				t.Fatal("receiving estimates should record when they arrived")
			}
			sm.feeUpdatedAt = time.Now().Add(-12 * time.Second)

			view := stripANSI(sm.View())
			want := "Estimates from " + tt.wantServer + " · updated 12s ago"
			if !strings.Contains(view, want) {
				t.Fatalf("fee step missing %q:\n%s", want, view)
			}
			for _, secret := range []string{"rpcuser", "rpcsecret"} {
				if strings.Contains(view, secret) {
					t.Fatalf("fee step leaked credentials %q:\n%s", secret, view)
				}
			}
		})
	}
}

func TestSend_FeeSourceNeverShowsCredentials(t *testing.T) {
	t.Run("configured rpc credentials", func(t *testing.T) {
		cm := writeSendFeeConfig(t, &config.AppConfig{
			Version: 1,
			Backend: &backend.BackendConfig{
				Type:    backend.BackendTypeRPC,
				Network: "mainnet",
				RPC: &backend.RPCConfig{
					Host:     "node.example.com",
					Port:     8332,
					Username: "alice",
					Password: "hunter2",
				},
			},
		})
		m := enterSendFeeStep(t, cm)
		m.width = 80
		view := stripANSI(m.View())
		if !strings.Contains(view, "Estimates from node.example.com") {
			t.Fatalf("fee step should show the RPC host:\n%s", view)
		}
		for _, secret := range []string{"alice", "hunter2"} {
			if strings.Contains(view, secret) {
				t.Fatalf("fee step leaked credential %q:\n%s", secret, view)
			}
		}
	})

	t.Run("userinfo in host value", func(t *testing.T) {
		m := enterSendFeeStep(t, nil)
		m.feeServerName = "user:pass@electrum.example.com:50001"
		m.width = 80
		view := stripANSI(m.View())
		if !strings.Contains(view, "Estimates from electrum.example.com:50001") {
			t.Fatalf("fee step should show the host without userinfo:\n%s", view)
		}
		for _, secret := range []string{"user", "pass", "@"} {
			if strings.Contains(view, secret) {
				t.Fatalf("fee step leaked %q:\n%s", secret, view)
			}
		}
	})

	t.Run("malformed config falls back without leaking", func(t *testing.T) {
		cm := writeSendFeeConfig(t, electrumSendConfig("user:pass@electrum.example.com"))
		m := enterSendFeeStep(t, cm)
		m.width = 80
		view := stripANSI(m.View())
		if strings.Contains(view, "user") || strings.Contains(view, "pass") {
			t.Fatalf("fee step leaked credentials from a rejected config:\n%s", view)
		}
	})
}

func TestSend_FeeSourceTruncatesToWidth(t *testing.T) {
	m := enterSendFeeStep(t, nil)
	m.feeServerName = strings.Repeat("very-long-server-name-", 8) + "example.com"
	m.feeUpdatedAt = time.Now().Add(-12 * time.Second)
	m.width, m.height = 80, 24
	view := m.View()
	assertFits(t, view, 80)
	if !strings.Contains(stripANSI(view), "Estimates from very-long-server-name-") {
		t.Fatalf("fee step should keep the truncated source line:\n%s", stripANSI(view))
	}
}

func TestSend_FeeSourceBitcoinCoreLabel(t *testing.T) {
	m := enterSendFeeStep(t, nil)
	m.feeServerName = "Bitcoin Core"
	m.width = 80
	if !strings.Contains(stripANSI(m.View()), "Estimates from Bitcoin Core") {
		t.Fatalf("fee step should show the Bitcoin Core fallback label:\n%s", stripANSI(m.View()))
	}
}
