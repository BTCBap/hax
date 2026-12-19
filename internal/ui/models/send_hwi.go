package models

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

// enumerateHWIDevices lists connected hardware wallets via HWI
func (m SendModel) enumerateHWIDevices() tea.Cmd {
	walletMgr := m.walletManager
	session := walletSessionOf(walletMgr)

	return func() tea.Msg {
		devices, err := walletMgr.ListHardwareWallets()
		return HWIEnumerateMsg{Devices: devices, Err: err, Session: session}
	}
}

// signWithHWI signs the PSBT using the selected hardware wallet
func (m SendModel) signWithHWI(device wallet.HardwareDevice) tea.Cmd {
	walletMgr := m.walletManager
	session := walletSessionOf(walletMgr)
	psbtBase64 := m.psbtBase64

	return func() tea.Msg {
		signedPSBT, err := walletMgr.SignPSBTWithHardwareWallet(psbtBase64, device)
		if err != nil {
			return HWISignMsg{Err: err, Session: session}
		}

		// Parse the signed PSBT to count signatures. It must describe the
		// same unsigned transaction the user reviewed: a compromised HWI
		// or device could otherwise return signatures over other outputs.
		original, err := walletMgr.ImportPSBTFromBase64(psbtBase64)
		if err != nil {
			return HWISignMsg{Err: fmt.Errorf("failed to read the PSBT that was sent: %w", err), Session: session}
		}
		result, err := walletMgr.ImportPSBTFromBase64(signedPSBT)
		if err != nil {
			return HWISignMsg{Err: fmt.Errorf("failed to parse signed PSBT: %w", err), Session: session}
		}
		if !wallet.SameUnsignedTransaction(original.Packet, result.Packet) {
			return HWISignMsg{Err: fmt.Errorf("hardware wallet returned a different transaction; refusing it"), Session: session}
		}

		sigsAdded := wallet.CountPSBTSigners(result.Packet)

		return HWISignMsg{
			SignedPSBT: signedPSBT,
			SigsAdded:  sigsAdded,
			Err:        nil,
			Session:    session,
		}
	}
}

// findMatchingDevice returns the index of the first enumerated device whose
// fingerprint matches the wallet's stored hardware config (single-sig) or any
// hardware cosigner (multisig). Returns 0 if no match is found.
func (m SendModel) findMatchingDevice(devices []wallet.HardwareDevice) int {
	if hwConfig := m.walletManager.GetHardwareWalletConfig(); hwConfig != nil && hwConfig.Fingerprint != "" {
		for i, dev := range devices {
			if dev.Fingerprint == hwConfig.Fingerprint {
				return i
			}
		}
	}
	if msConfig := m.walletManager.GetMultisigConfig(); msConfig != nil {
		for i, dev := range devices {
			for _, cosigner := range msConfig.Cosigners {
				if cosigner.DeviceType != "" && cosigner.DeviceType != "local" && dev.Fingerprint == cosigner.Fingerprint {
					return i
				}
			}
		}
	}
	return 0
}

func (m SendModel) viewHWIDeviceSelection() string {
	return renderHWIDevicePanel(
		"🔌 Hardware Wallet Signing",
		"Select device to sign with (via HWI)",
		"\nThe device will prompt you to confirm the transaction.\n"+
			"Review all details on your hardware wallet screen.",
		"sign",
		m.loading,
		m.spinner,
		m.hwiError,
		m.hwiDevices,
		m.selectedHWDevice,
		m.width, m.height,
	)
}

// renderHWITroubleshootingHints formats troubleshooting hints as a bulleted list
func renderHWITroubleshootingHints(hints []string) string {
	if len(hints) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(styles.WarningText.Render("Troubleshooting:") + "\n")
	for _, hint := range hints {
		b.WriteString(styles.DimText.Render("  • "+hint) + "\n")
	}
	b.WriteString("\n")
	return b.String()
}

// hwiErrorHints extracts troubleshooting hints from an error, returning general
// device connection hints if the error is not an *wallet.HWIError
func hwiErrorHints(err error) []string {
	if hwiErr, ok := err.(*wallet.HWIError); ok {
		return hwiErr.TroubleshootingHints()
	}
	return wallet.DeviceConnectionHints()
}
