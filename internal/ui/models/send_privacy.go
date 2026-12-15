package models

import (
	"strings"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
	"github.com/btcsuite/btcd/txscript"
)

// refreshPrivacyCheck rebuilds the review's privacy findings for the current
// PSBT. It only runs for transactions hax builds itself, not fee bumps or
// imported PSBTs.
func (m *SendModel) refreshPrivacyCheck() {
	m.privacyFindings = nil
	m.privacyChecked = false
	if m.walletManager == nil || m.psbtResult == nil || m.psbtImported || m.bump != nil {
		return
	}
	if len(m.psbtResult.SelectedUTXOs) == 0 {
		return
	}

	used := map[string]bool{}
	own := map[string]bool{}
	for _, account := range m.walletManager.GetAccounts() {
		for _, addr := range account.Addresses {
			if addr.Address == "" {
				continue
			}
			own[addr.Address] = true
			if addr.Used {
				used[addr.Address] = true
			}
		}
	}

	params, paramsErr := wallet.ParamsForNetwork(m.walletManager.GetNetwork())
	changeAddr := m.psbtResult.ChangeAddress
	var outputs []wallet.PrivacyOutput
	if m.psbtResult.Packet != nil && m.psbtResult.Packet.UnsignedTx != nil && paramsErr == nil {
		for _, out := range m.psbtResult.Packet.UnsignedTx.TxOut {
			addr := ""
			if _, addrs, _, err := txscript.ExtractPkScriptAddrs(out.PkScript, params); err == nil && len(addrs) > 0 {
				addr = addrs[0].EncodeAddress()
			}
			isChange := m.psbtResult.HasChange && changeAddr != "" && addr == changeAddr
			isOwn := own[addr] || isChange
			outputs = append(outputs, wallet.PrivacyOutput{
				Address:  addr,
				Value:    api.Satoshi(out.Value),
				IsChange: isChange,
				IsOwn:    isOwn,
			})
		}
	}

	inputs := append([]wallet.UTXOWithPath(nil), m.psbtResult.SelectedUTXOs...)
	m.privacyFindings = wallet.CheckTransactionPrivacy(wallet.PrivacyInput{
		Inputs:        inputs,
		Outputs:       outputs,
		UsedAddresses: used,
	})
	m.privacyChecked = true
}

// buildPrivacySection renders the review's privacy findings, or a single dim
// line when the transaction has none.
func (m SendModel) buildPrivacySection(boxWidth int) string {
	if !m.privacyChecked {
		return ""
	}
	if len(m.privacyFindings) == 0 {
		return styles.DimText.Render("Privacy: no common leaks found")
	}
	rows := []string{styles.HighlightText.Render("Privacy:")}
	for _, f := range m.privacyFindings {
		if f.Severity == "warn" {
			rows = append(rows, styles.WarningText.Render("! "+f.Message))
		} else {
			rows = append(rows, styles.DimText.Render("i "+f.Message))
		}
	}
	return styles.InfoBoxStyle.Width(boxWidth + 2).Render(strings.Join(rows, "\n"))
}
