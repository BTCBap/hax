package models

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

// Restore flow view functions

func (m WalletSetupModel) viewRestoreChooseMethod() string {
	title := styles.TitleStyle.Render("Restore Wallet")

	options := []choiceOption{
		{name: "From Seed Phrase", desc: "Single-sig wallet from 12/24 word seed"},
		{name: "Import Multisig (Manual)", desc: "Enter cosigner xpubs one by one"},
		{name: "Import from Descriptor", desc: "Watch-only wallet from a Sparrow, Coldcard or Core descriptor"},
		{name: "From Wallet File", desc: "Open existing .wallet file"},
	}

	menu := renderChoiceMenuFit(options, m.cursor, m.width)

	help := styles.RenderHelp(
		styles.HK("↑/↓", "navigate"),
		styles.HK("enter", "select"),
		styles.HK("esc", "back"),
	)
	content := title + "\n\n" + menu + "\n" + help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreEnterName() string {
	title := styles.TitleStyle.Render("Restore from Seed" + m.stepCounterSuffix())
	instruction := styles.NormalText.Render("Wallet name:")
	help := styles.RenderHelp(styles.HK("enter", "continue"), styles.HK("esc", "back"))

	content := title + "\n" +
		renderFormField(instruction, m.nameInput) + "\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreEnterMnemonic() string {
	title := styles.TitleStyle.Render("Restore from Seed" + m.stepCounterSuffix())
	info := styles.DimText.Render("12 or 24 words, space separated")
	instruction := styles.NormalText.Render("Seed phrase:")
	help := styles.RenderHelp(styles.HK("enter", "continue"), styles.HK("esc", "back"))

	content := title + "\n" +
		info + "\n" +
		styles.FixedWidth(63).Render(instruction+"\n"+m.mnemonicInput.View()) + "\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreChooseScriptType() string {
	title := styles.TitleStyle.Render("Restore from Seed" + m.stepCounterSuffix())
	info := styles.DimText.Render("Select the address format used by your original wallet")
	warning := styles.WarningText.Render("⚠ Must match your original wallet's format")

	options := []choiceOption{
		{name: "Legacy (P2PKH)", desc: "Addresses start with 1 or m/n m/44'/..."},
		{name: "Nested SegWit (P2SH-P2WPKH)", desc: "Addresses start with 3 or 2 m/49'/..."},
		{name: "Native SegWit (Bech32)", desc: "Addresses start with bc1q/tb1q m/84'/...", check: " ✓"}, // Mark Native SegWit as recommended
		{name: "Taproot (P2TR)", desc: "Addresses start with bc1p/tb1p m/86'/..."},
	}

	menu := renderChoiceMenu(options, m.cursor)

	// Show custom path input if active
	customPathSection := renderCustomPathSection(m.showCustomPath, m.customPathInput, m.err, lipgloss.Width(menu))

	pathNote := ""
	if m.customDerivationPath != "" {
		pathNote = styles.DimText.Render("  Custom path: "+m.customDerivationPath) + "\n"
	}

	help := styles.RenderHelp(
		styles.HK("↑/↓", "navigate"),
		styles.HK("enter", "select"),
		styles.HK("p", "custom path"),
		styles.HK("esc", "back"),
	)

	content := title + "\n" +
		info + "\n" +
		warning + "\n\n" +
		menu +
		pathNote +
		customPathSection +
		help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreEnterPassword() string {
	title := styles.TitleStyle.Render("Restore from Seed" + m.stepCounterSuffix())
	warning := styles.WarningText.Render("⚠ Password encrypts your wallet")
	instruction := styles.NormalText.Render("Password:")
	help := styles.RenderHelp(styles.HK("enter", "continue"), styles.HK("esc", "back"))

	content := title + "\n" +
		warning + "\n" +
		renderFormField(instruction, m.passwordInput) + "\n" +
		styles.FixedWidth(14).Render(renderPasswordStrength(m.passwordInput.Value())) + "\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreConfirmPassword() string {
	title := styles.TitleStyle.Render("Restore from Seed" + m.stepCounterSuffix())
	instruction := styles.NormalText.Render("Confirm password:")
	help := styles.RenderHelp(styles.HK("enter", "restore"), styles.HK("esc", "back"))

	content := title + "\n" +
		renderFormField(instruction, m.confirmPasswordInput) + "\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreChooseFile() string {
	title := styles.TitleStyle.Render("Restore from File")
	dirInfo := styles.DimText.Render("~/.hax")

	if len(m.existingWallets) == 0 {
		noWallets := styles.WarningText.Render("No wallet files found")
		help := styles.RenderHelp(styles.HK("esc", "back"))

		content := title + "\n" +
			dirInfo + "\n" +
			noWallets + "\n" +
			help

		return styles.CenterHorizontal(content, m.width)
	}

	info := styles.NormalText.Render(fmt.Sprintf("Found %d wallet(s):", len(m.existingWallets)))

	menu := ""
	for i, walletName := range m.existingWallets {
		cursor := " "
		if m.cursor == i {
			cursor = "▶"
			menu += styles.SelectedItemStyle.Render(cursor+" "+walletName) + "\n"
		} else {
			menu += styles.UnselectedItemStyle.Render(cursor+" "+walletName) + "\n"
		}
	}

	help := styles.RenderHelp(
		styles.HK("↑/↓", "navigate"),
		styles.HK("enter", "select"),
		styles.HK("esc", "back"),
	)

	content := title + "\n" +
		dirInfo + "\n" +
		info + "\n" +
		menu +
		help

	return styles.CenterHorizontal(content, m.width)
}

func (m WalletSetupModel) viewRestoreFilePassword() string {
	var title, subtitle string
	if m.hasLastWallet {
		// Auto-login mode - show welcome back message
		title = styles.TitleStyle.Render("Welcome ₿ack")
		subtitle = styles.DimText.Render("Unlocking: " + m.selectedWallet)
	} else {
		title = styles.TitleStyle.Render("Unlock Wallet")
		subtitle = styles.DimText.Render(m.selectedWallet)
	}

	instruction := styles.NormalText.Render("Password:")
	help := styles.RenderHelp(styles.HK("enter", "unlock"), styles.HK("esc", "back"))

	content := title + "\n" +
		subtitle + "\n" +
		renderFormField(instruction, m.passwordInput) + "\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}

// =============================================================================
// Descriptor Import Views
// =============================================================================

func (m WalletSetupModel) viewMultisigImportDescriptor() string {
	title := styles.TitleStyle.Render("Import from Descriptor")

	info := styles.DimText.Render(
		"Paste output descriptor from Sparrow, Coldcard, or other wallets.\n" +
			"Creates a watch-only wallet (no seed). Supports single-sig and multisig.")

	help := styles.RenderHelp(styles.HK("enter", "import"), styles.HK("esc", "back"))

	content := title + "\n\n" +
		info + "\n\n" +
		"Descriptor: " + styles.FixedWidth(63).Render(m.descriptorInput.View()) + "\n\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}

const (
	descriptorReviewDetailLines      = 5
	descriptorReviewWarningLines     = 3
	descriptorReviewVisibleCosigners = 3
)

// descriptorDerivationPath formats a stored key origin as a display path,
// dropping the master fingerprint and using apostrophe hardened markers.
func descriptorDerivationPath(keyOrigin string) string {
	parts := strings.Split(keyOrigin, "/")
	if len(parts) < 2 {
		return "unknown"
	}
	var b strings.Builder
	b.WriteString("m")
	for _, part := range parts[1:] {
		if part == "" {
			continue
		}
		b.WriteByte('/')
		if strings.HasSuffix(part, "h") || strings.HasSuffix(part, "H") {
			b.WriteString(part[:len(part)-1])
			b.WriteByte('\'')
		} else {
			b.WriteString(part)
		}
	}
	if b.Len() <= 2 {
		return "unknown"
	}
	return b.String()
}

func renderDescriptorReviewField(label, value string, width int) string {
	if width <= 0 {
		width = 80
	}
	available := width - lipgloss.Width(label)
	if available < 1 {
		available = 1
	}
	return styles.BoldText.Render(label) + truncateDisplay(sanitizeLine(value), available)
}

func renderDescriptorReviewCosigner(index int, cs wallet.MultisigCosignerConfig, width int) string {
	fp := cs.Fingerprint
	if fp == "" {
		fp = "unknown"
	}
	xpubShort := cs.Xpub
	if len(xpubShort) > 30 {
		xpubShort = xpubShort[:15] + "..." + xpubShort[len(xpubShort)-15:]
	}
	return truncateDisplay(fmt.Sprintf("  %d. [%s] %s", index+1, fp, xpubShort), width)
}

func (m WalletSetupModel) viewMultisigImportReview() string {
	title := styles.TitleStyle.Render("Review Imported Descriptor")
	network := m.network
	if network == "" {
		network = wallet.NetworkMainnet
	}
	if badge := renderNetworkBadge(network); badge != "" {
		title += "  " + badge
	}

	lineWidth := m.width
	if lineWidth <= 0 {
		lineWidth = 80
	}

	summaryLines := make([]string, 3)
	details := make([]string, descriptorReviewDetailLines)

	if m.descriptorIsMultisig && m.parsedDescriptor != nil {
		config := m.parsedDescriptor

		var scriptTypeName string
		switch config.ScriptType {
		case int(wallet.MultisigNativeSegwit):
			scriptTypeName = "Native SegWit (P2WSH)"
		case int(wallet.MultisigNestedSegwit):
			scriptTypeName = "Nested SegWit (P2SH-P2WSH)"
		case int(wallet.MultisigLegacy):
			scriptTypeName = "Legacy (P2SH)"
		default:
			scriptTypeName = "Unknown"
		}

		summaryLines[0] = styles.BoldText.Render("Type: ") + fmt.Sprintf("%d-of-%d Multisig", config.M, config.N)
		summaryLines[1] = styles.BoldText.Render("Script: ") + scriptTypeName
		summaryLines[2] = styles.BoldText.Render("Cosigners: ") + fmt.Sprintf("%d", config.N)

		details[0] = styles.BoldText.Render("Cosigners:")
		shownCosigners := len(config.Cosigners)
		if shownCosigners > descriptorReviewVisibleCosigners {
			shownCosigners = descriptorReviewVisibleCosigners - 1
		}
		for i := 0; i < shownCosigners && i < descriptorReviewVisibleCosigners && i+1 < len(details) && i < len(config.Cosigners); i++ {
			details[i+1] = renderDescriptorReviewCosigner(i, config.Cosigners[i], lineWidth)
		}
		if len(config.Cosigners) > descriptorReviewVisibleCosigners {
			details[descriptorReviewVisibleCosigners] = fmt.Sprintf("  … and %d more",
				len(config.Cosigners)-shownCosigners)
		}
		details[descriptorReviewDetailLines-1] = renderDescriptorReviewField("First address: ", "", lineWidth)

	} else if m.parsedSingleSig != nil {
		cfg := m.parsedSingleSig

		var addrTypeName string
		switch cfg.AddressType {
		case wallet.AddressTypeTaproot:
			addrTypeName = "Taproot (P2TR)"
		case wallet.AddressTypeSegWitNative:
			addrTypeName = "Native SegWit (P2WPKH)"
		case wallet.AddressTypeSegWitNested:
			addrTypeName = "Nested SegWit (P2SH-P2WPKH)"
		case wallet.AddressTypeLegacy:
			addrTypeName = "Legacy (P2PKH)"
		default:
			addrTypeName = "Unknown"
		}

		fp := cfg.Fingerprint
		if fp == "" {
			fp = "unknown"
		}

		xpubShort := cfg.Xpub
		if len(xpubShort) > 40 {
			xpubShort = xpubShort[:20] + "..." + xpubShort[len(xpubShort)-20:]
		}

		summaryLines[0] = styles.BoldText.Render("Type: ") + "Single-sig (Watch-only)"
		summaryLines[1] = styles.BoldText.Render("Script: ") + addrTypeName
		summaryLines[2] = styles.BoldText.Render("Fingerprint: ") + fp

		details[0] = renderDescriptorReviewField("Xpub: ", xpubShort, lineWidth)
		details[1] = renderDescriptorReviewField("Derivation: ", descriptorDerivationPath(cfg.KeyOrigin), lineWidth)
		details[2] = renderDescriptorReviewField("First address: ", m.descriptorFirstAddress, lineWidth)

	} else {
		return styles.CenterHorizontal(title+"\n\nNo descriptor parsed", m.width)
	}

	warningsSection := make([]string, descriptorReviewWarningLines)
	if len(m.descriptorWarnings) > 0 {
		warningsSection[0] = styles.WarningText.Render("Warnings:")
		maxWarnings := descriptorReviewWarningLines - 1
		shown := len(m.descriptorWarnings)
		if shown > maxWarnings {
			shown = maxWarnings - 1
		}
		for i := 0; i < shown && i+1 < len(warningsSection) && i < len(m.descriptorWarnings); i++ {
			text := strings.Join(strings.Fields(sanitizeLine(m.descriptorWarnings[i])), " ")
			warningsSection[i+1] = styles.DimText.Render(truncateDisplay("  • "+text, lineWidth))
		}
		if len(m.descriptorWarnings) > maxWarnings {
			remaining := len(m.descriptorWarnings) - shown
			warningsSection[maxWarnings] = styles.DimText.Render(
				truncateDisplay(fmt.Sprintf("  • … and %d more warnings", remaining), lineWidth))
		}
	}

	note := styles.DimText.Render(truncateDisplay("Watch-only: no seed phrase is stored, signing needs your device.", lineWidth))
	instructions := styles.NormalText.Render("Wallet name:")
	help := styles.RenderHelp(styles.HK("enter", "create wallet"), styles.HK("esc", "back"))

	content := title + "\n\n" +
		styles.InfoBoxStyle.Render(strings.Join(summaryLines, "\n")) + "\n\n" +
		strings.Join(details, "\n") + "\n" +
		note + "\n\n" +
		strings.Join(warningsSection, "\n") + "\n\n" +
		renderFormField(instructions, m.nameInput) + "\n\n" +
		help

	return styles.CenterHorizontal(content, m.width)
}
