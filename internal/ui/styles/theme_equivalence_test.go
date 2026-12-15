package styles

import (
	"testing"

	"charm.land/lipgloss/v2"
)

func sharedStyleFor(name string) (lipgloss.Style, bool) {
	switch name {
	case "HighlightText":
		return HighlightText, true
	case "BoldStyle":
		return BoldStyle, true
	case "AccentTextStyle":
		return AccentTextStyle, true
	case "DangerTextStyle":
		return DangerTextStyle, true
	case "InfoTextStyle":
		return InfoTextStyle, true
	case "FingerprintStyle":
		return FingerprintStyle, true
	case "CosignerFieldLabelStyle":
		return CosignerFieldLabelStyle, true
	case "SecondaryTextStyle":
		return SecondaryTextStyle, true
	case "DimItalicStyle":
		return DimItalicStyle, true
	case "PageIndicatorStyle":
		return PageIndicatorStyle, true
	case "KeyColumnStyle":
		return KeyColumnStyle, true
	case "PlainStyle":
		return PlainStyle, true
	case "PlaceholderStyle":
		return PlaceholderStyle, true
	case "NetworkBadgeStyle":
		return NetworkBadgeStyle, true
	case "RetrustBoxStyle":
		return RetrustBoxStyle, true
	case "VerifyAddressBoxStyle":
		return VerifyAddressBoxStyle.BorderForeground(ErrorRed), true
	case "MnemonicBoxStyle":
		return MnemonicBoxStyle, true
	case "ProgressBarBoxStyle":
		return ProgressBarBoxStyle, true
	case "HelpViewportBoxStyle":
		return HelpViewportBoxStyle, true
	case "SecurityWarningBoxStyle":
		return SecurityWarningBoxStyle, true
	case "ReceiveAddressBoxStyle":
		return ReceiveAddressBoxStyle, true
	case "SearchBoxStyle":
		return SearchBoxStyle, true
	case "StepBarStyle":
		return StepBarStyle, true
	case "TxFlowTextStyle":
		return TxFlowTextStyle, true
	case "TxFlowSelectedStyle":
		return TxFlowSelectedStyle, true
	case "TxFlowMutedStyle":
		return TxFlowMutedStyle, true
	case "TxFlowChangeStyle":
		return TxFlowChangeStyle, true
	case "TxFlowFeeStyle":
		return TxFlowFeeStyle, true
	case "TxFlowFeeBoldStyle":
		return TxFlowFeeBoldStyle, true
	case "EditBoxStyle":
		return EditBoxStyle, true
	case "CosignerSignedStyle":
		return CosignerSignedStyle, true
	case "SectionTitleStyle":
		return SectionTitleStyle, true
	case "FixedWidth8":
		return FixedWidth(8), true
	case "FixedWidth12":
		return FixedWidth(12), true
	case "FixedWidth13":
		return FixedWidth(13), true
	case "FixedWidth14":
		return FixedWidth(14), true
	case "FixedWidth23":
		return FixedWidth(23), true
	case "FixedWidth33":
		return FixedWidth(33), true
	case "FixedWidth43":
		return FixedWidth(43), true
	case "FixedWidth63":
		return FixedWidth(63), true
	}
	return lipgloss.Style{}, false
}

func TestSharedStylesMatchLegacyInlineRendering(t *testing.T) {
	defer SetDarkBackground(true)
	for _, dark := range []bool{true, false} {
		SetDarkBackground(dark)
		for _, tc := range legacyInlineStyles() {
			shared, ok := sharedStyleFor(tc.name)
			if !ok {
				t.Fatalf("no shared style mapped for %s", tc.name)
			}
			want := tc.build().Render(tc.sample)
			got := shared.Render(tc.sample)
			if got != want {
				t.Errorf("%s (%s theme) rendered %q, want %q",
					tc.name, map[bool]string{true: "dark", false: "light"}[dark], got, want)
			}
		}
	}
}

func TestReusedStylesMatchLegacyInline(t *testing.T) {
	defer SetDarkBackground(true)
	for _, dark := range []bool{true, false} {
		SetDarkBackground(dark)
		legacyDo := lipgloss.NewStyle().Foreground(PastelGreen).Bold(true).Render("DO")
		if got := SuccessText.Render("DO"); got != legacyDo {
			t.Errorf("SuccessText DO (%v) rendered %q, want %q", dark, got, legacyDo)
		}
	}
}
