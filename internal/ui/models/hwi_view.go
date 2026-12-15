package models

import (
	"strings"

	"charm.land/bubbles/v2/spinner"

	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

// renderHWIDevicePanel renders the hardware-wallet selection panel shared by
// send signing and multisig cosigner setup. Only the copy, loading flag,
// spinner, error, devices and selection differ between callers.
func renderHWIDevicePanel(
	title, subtitle, instructions, enterLabel string,
	loading bool,
	spin spinner.Model,
	hwiErr error,
	devices []wallet.HardwareDevice,
	selected int,
	width, height int,
) string {
	var content strings.Builder

	if loading {
		content.WriteString(spin.View() + " Detecting hardware wallets...\n")
	} else if hwiErr != nil {
		content.WriteString(styles.RenderErrorBox("⚠ "+hwiErr.Error(), panelContentWidth(width)) + "\n\n")
		content.WriteString(renderHWITroubleshootingHints(hwiErrorHints(hwiErr)))
		content.WriteString(styles.DimText.Render("Press 'r' to retry or 'esc' to go back.") + "\n")
	} else if len(devices) == 0 {
		content.WriteString(styles.DimText.Render("No hardware wallets detected.") + "\n\n")
		content.WriteString(renderHWITroubleshootingHints(wallet.DeviceConnectionHints()))
		content.WriteString(styles.DimText.Render("Press 'r' to retry or 'esc' to go back.") + "\n")
	} else {
		content.WriteString(styles.NormalText.Render("Connected devices:") + "\n\n")
		content.WriteString(renderDeviceMenuFit(hardwareDeviceChoices(devices),
			selected, panelContentWidth(width)))
	}

	help := styles.RenderHelp(
		styles.HK("↑/↓", "select"),
		styles.HK("enter", enterLabel),
		styles.HK("r", "retry"),
		styles.HK("esc", "back"),
	)

	return centeredPanel(styles.TitleStyle.Render(title)+"\n"+
		styles.SubtitleStyle.Render(subtitle)+"\n\n"+
		content.String()+
		styles.DimText.Render(instructions)+"\n\n"+
		help, width, height)
}
