package models

import (
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/BTCBap/hax/internal/wallet"
)

// hwiPanelDevices is the two-device fixture for the shared hardware-wallet
// selection panel snapshots.
func hwiPanelDevices() []wallet.HardwareDevice {
	return []wallet.HardwareDevice{
		{Type: wallet.HWTypeColdcard, Model: "Coldcard Mk4", Fingerprint: "cafebabe", Path: "usb:1-1"},
		{Type: wallet.HWTypeTrezor, Model: "Trezor One", Fingerprint: "abcd1234", Path: "udp:127.0.0.1:21324", NeedsPin: true},
	}
}

func hwiPanelError() error {
	return &wallet.HWIError{Code: wallet.HWIErrDeviceLocked}
}

func TestHWIDevicePanel_Send(t *testing.T) {
	states := []struct {
		name  string
		setup func(*SendModel)
	}{
		{"loading", func(m *SendModel) { m.loading = true }},
		{"error", func(m *SendModel) { m.hwiError = hwiPanelError() }},
		{"empty", func(m *SendModel) {}},
		{"two_devices", func(m *SendModel) {
			m.hwiDevices = hwiPanelDevices()
			m.selectedHWDevice = 1
		}},
	}

	for _, tc := range states {
		t.Run(tc.name, func(t *testing.T) {
			m := newTestSend(t)
			m.width, m.height = 80, 24
			m.loading = false
			tc.setup(&m)
			teatest.RequireEqualOutput(t, []byte(m.viewHWIDeviceSelection()))
		})
	}
}

func TestHWIDevicePanel_WalletSetup(t *testing.T) {
	states := []struct {
		name  string
		setup func(*WalletSetupModel)
	}{
		{"loading", func(m *WalletSetupModel) { m.hwiLoading = true }},
		{"error", func(m *WalletSetupModel) { m.hwiError = hwiPanelError() }},
		{"empty", func(m *WalletSetupModel) {}},
		{"two_devices", func(m *WalletSetupModel) {
			m.hwiDevices = hwiPanelDevices()
			m.selectedHWDevice = 1
		}},
	}

	for _, tc := range states {
		t.Run(tc.name, func(t *testing.T) {
			m := NewWalletSetupModel(NewMockWalletManager(), nil)
			m.width, m.height = 80, 24
			tc.setup(&m)
			teatest.RequireEqualOutput(t, []byte(m.viewHWIDeviceSelection()))
		})
	}
}
