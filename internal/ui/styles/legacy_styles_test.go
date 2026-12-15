package styles

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"charm.land/lipgloss/v2"
)

type legacyInlineStyle struct {
	name     string
	sample   string
	build    func() lipgloss.Style
	wantDark map[bool]string
}

func sha256Hex(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// legacyInlineStyles keeps the inline lipgloss constructions used by models
// before they were moved into the shared theme. The rendered bytes are pinned
// in both themes so the refactor cannot change visible output.
func legacyInlineStyles() []legacyInlineStyle {
	return []legacyInlineStyle{
		{
			name:   "HighlightText",
			sample: "🔐 Unlock Wallet",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(BitcoinOrange).Bold(true) },
		},
		{
			name:   "BoldStyle",
			sample: "Cosigner Name",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Bold(true) },
		},
		{
			name:   "AccentTextStyle",
			sample: "tb1qexampleaddress",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(PastelOrange) },
		},
		{
			name:   "DangerTextStyle",
			sample: "⚠ import failed",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(PastelPink).Bold(true) },
		},
		{
			name:   "InfoTextStyle",
			sample: "[Y] Yes, show my seed phrase    [N] No, go back",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(ElectricBlue) },
		},
		{
			name:   "FingerprintStyle",
			sample: "7a3c9f21",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(NeonPurple) },
		},
		{
			name:   "CosignerFieldLabelStyle",
			sample: "Fingerprint:",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(14).Foreground(ElectricBlue) },
		},
		{
			name:   "SecondaryTextStyle",
			sample: "More info: https://github.com/bitcoin-core/HWI",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TextSecondary) },
		},
		{
			name:   "DimItalicStyle",
			sample: "Write this down and store it securely. Never share it.",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(DimText.GetForeground()).Italic(true) },
		},
		{
			name:   "PageIndicatorStyle",
			sample: "Page 2/5",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(PastelPurple).Bold(true) },
		},
		{
			name:   "KeyColumnStyle",
			sample: "Lost password",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(PastelOrange).Width(24) },
		},
		{
			name:   "PlainStyle",
			sample: "plain input",
			build:  func() lipgloss.Style { return lipgloss.NewStyle() },
		},
		{
			name:   "PlaceholderStyle",
			sample: "Enter address",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(Placeholder) },
		},
		{
			name:   "NetworkBadgeStyle",
			sample: "TESTNET4",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Bold(true).Foreground(PrimaryBg).Background(Amber).Padding(0, 1)
			},
		},
		{
			name:   "RetrustBoxStyle",
			sample: "Trust the new key?\nServer: example",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(ErrorText.GetForeground()).Padding(0, 1)
			},
		},
		{
			name:   "VerifyAddressBoxStyle",
			sample: "Verify on device\nABC123",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(ErrorRed).Padding(0, 1)
			},
		},
		{
			name:   "MnemonicBoxStyle",
			sample: "1. word  2. another  3. sample  4. words",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.DoubleBorder()).
					BorderForeground(BitcoinOrange).Padding(1, 2)
			},
		},
		{
			name:   "ProgressBarBoxStyle",
			sample: "Step 1/4\n█████ 50%",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(NeonOrange).Padding(1, 2).MarginBottom(2)
			},
		},
		{
			name:   "HelpViewportBoxStyle",
			sample: "HELP CONTENT\nshortcut descriptions",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(DarkGray).Padding(1, 2)
			},
		},
		{
			name:   "SecurityWarningBoxStyle",
			sample: "SECURITY\nDO\nDON'T",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(PastelPink).Padding(1, 2)
			},
		},
		{
			name:   "ReceiveAddressBoxStyle",
			sample: "tb1qaddress\nBalance: 1 BTC",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(PastelOrange).Padding(1, 2)
			},
		},
		{
			name:   "SearchBoxStyle",
			sample: "🔍 Search: coffee",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(PastelPink).Padding(0, 1)
			},
		},
		{
			name:   "StepBarStyle",
			sample: "1 Recipient  ›  2 Amount",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Padding(0, 2) },
		},
		{
			name:   "TxFlowTextStyle",
			sample: "payment",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TextSecondary) },
		},
		{
			name:   "TxFlowSelectedStyle",
			sample: "payment",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TxFlowAccent).Bold(true) },
		},
		{
			name:   "TxFlowMutedStyle",
			sample: "op_return",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TextMuted) },
		},
		{
			name:   "TxFlowChangeStyle",
			sample: "change",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TxFlowChange) },
		},
		{
			name:   "TxFlowFeeStyle",
			sample: "fee",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TxFlowFee) },
		},
		{
			name:   "TxFlowFeeBoldStyle",
			sample: "fee",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(TxFlowFee).Bold(true) },
		},
		{
			name:   "EditBoxStyle",
			sample: "✏️  Edit Label: coffee",
			build: func() lipgloss.Style {
				return lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).
					BorderForeground(BitcoinOrange).Padding(0, 1)
			},
		},
		{
			name:   "CosignerSignedStyle",
			sample: "Local (can sign)",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(PastelGreen) },
		},
		{
			name:   "SectionTitleStyle",
			sample: "Export Backup",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Foreground(BitcoinGold).Bold(true) },
		},
		{
			name:   "FixedWidth8",
			sample: " • USED ",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(8) },
		},
		{
			name:   "FixedWidth12",
			sample: "Address #12",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(12) },
		},
		{
			name:   "FixedWidth13",
			sample: "tb1qexampleaddress",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(13) },
		},
		{
			name:   "FixedWidth14",
			sample: "Strong password",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(14) },
		},
		{
			name:   "FixedWidth23",
			sample: "tb1qexampleaddress",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(23) },
		},
		{
			name:   "FixedWidth33",
			sample: "m/48'/1'/0'/2'",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(33) },
		},
		{
			name:   "FixedWidth43",
			sample: "Wallet name:\nmy-wallet",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(43) },
		},
		{
			name:   "FixedWidth63",
			sample: "Seed phrase:\nabandon abandon abandon",
			build:  func() lipgloss.Style { return lipgloss.NewStyle().Width(63) },
		},
	}
}

var legacyExpectedHashes = map[string]string{
	"AccentTextStyle/dark=true":          "680cadf9cedb8cb069d4bb2cf81b2327605c9697df9d8892ae25062acbcc0b59",
	"AccentTextStyle/dark=false":         "3af28e75e50b3fa778874d023f357e88ef9cd4bebc693d3ac7523bef42ed189a",
	"BoldStyle/dark=true":                "0d30605a4e5c2487d7f77f9bdbe993d55537a10e2c354e3750cbed4f055b02c4",
	"BoldStyle/dark=false":               "0d30605a4e5c2487d7f77f9bdbe993d55537a10e2c354e3750cbed4f055b02c4",
	"CosignerFieldLabelStyle/dark=true":  "512f4a7605f6b2311a8fad88e3f1f39e208adcbba0bb3d6b0c9e666294df244b",
	"CosignerFieldLabelStyle/dark=false": "6842700042df469f46ba843afc746a92bea1192397e71a03a81f4b560692c2fa",
	"CosignerSignedStyle/dark=true":      "a9325fe9acd74ecc59e32127a16994650a1cf1941a5433a4b5070825d4c42e6c",
	"CosignerSignedStyle/dark=false":     "9683327d696ad23729e4935ea09d394bbd6e7260828ea5bc59a39a42cfb51e2c",
	"DangerTextStyle/dark=true":          "a2e5ac88e23b5dbd18af3b67db2ff9c9af6f2290062c2bf132c639963a617804",
	"DangerTextStyle/dark=false":         "8c99575a84790d62566cfaf98005eeab19de509db32a8308dbd4032378592559",
	"DimItalicStyle/dark=true":           "d8323de0c3728046fa87bb2beecab92a447d12595bb4f90c88bed6f9c988284a",
	"DimItalicStyle/dark=false":          "d182b6d3a3c0c50b816e82bdd48d4c5a880d2e864192b6b67947633b9d0dfd06",
	"EditBoxStyle/dark=true":             "510542d4c4e70a13ed9c259fa5132490e78a65623b1d45e22d5da9387b0d373c",
	"EditBoxStyle/dark=false":            "476bbc730c0d910de848f3d1efe5083bd60741ce7c639edb578da90ce8a89e0f",
	"FingerprintStyle/dark=true":         "1a91d004c14e44ac89b02c7524ca1860b7f23de061129b7eb5d01e8decd731f7",
	"FingerprintStyle/dark=false":        "ef3d583382eaa0828f1f0f8c06ea1b06c57e957b33e9353725b5a53fadad6a58",
	"FixedWidth12/dark=true":             "e8876ce0760bd33061ad3a9ca16e254b69fafb51c68b603009c921fd86023300",
	"FixedWidth12/dark=false":            "e8876ce0760bd33061ad3a9ca16e254b69fafb51c68b603009c921fd86023300",
	"FixedWidth13/dark=true":             "82dc7519e12a38ec0b82f8df886e5b686f6479aac0c31802dd9ef93fe07a9a0b",
	"FixedWidth13/dark=false":            "82dc7519e12a38ec0b82f8df886e5b686f6479aac0c31802dd9ef93fe07a9a0b",
	"FixedWidth14/dark=true":             "372207ca569895a2f8ff9aefb28844340bc67ecce41b88e6683bd2c3eae8a4a6",
	"FixedWidth14/dark=false":            "372207ca569895a2f8ff9aefb28844340bc67ecce41b88e6683bd2c3eae8a4a6",
	"FixedWidth23/dark=true":             "79779948ec2c1a8eee679f29ecd9faff930475805065644f09992bf4358e6bf3",
	"FixedWidth23/dark=false":            "79779948ec2c1a8eee679f29ecd9faff930475805065644f09992bf4358e6bf3",
	"FixedWidth33/dark=true":             "f78dba381168482e1c3eba3d110703b34a091fa2ae94cd2b5777742cc3b4d7d4",
	"FixedWidth33/dark=false":            "f78dba381168482e1c3eba3d110703b34a091fa2ae94cd2b5777742cc3b4d7d4",
	"FixedWidth43/dark=true":             "335b2b1485f151881489569780a49e8544798c41f2b1ff4b2d232d3828d76890",
	"FixedWidth43/dark=false":            "335b2b1485f151881489569780a49e8544798c41f2b1ff4b2d232d3828d76890",
	"FixedWidth63/dark=true":             "b4087a8715e2016d646401a395470330fd9331a3ecb64d39abfed41aed6c3fcc",
	"FixedWidth63/dark=false":            "b4087a8715e2016d646401a395470330fd9331a3ecb64d39abfed41aed6c3fcc",
	"FixedWidth8/dark=true":              "914b3eec0f1c3c50fa85a06100d1f3c1ac0d5a0fbedaadc32de59b7bb9291656",
	"FixedWidth8/dark=false":             "914b3eec0f1c3c50fa85a06100d1f3c1ac0d5a0fbedaadc32de59b7bb9291656",
	"HelpViewportBoxStyle/dark=true":     "d35a93c08fd8b196ddd87f20e786f7137462563258385fa8098554e4f795fed5",
	"HelpViewportBoxStyle/dark=false":    "9ed7fc285b664cf3f6f2acda3202e73b46ccae87ef016f7e97022c75868a9054",
	"HighlightText/dark=true":            "c80641406c3888cece3c31521358664be5799e6e9c5456de02c4ca469e05af86",
	"HighlightText/dark=false":           "f23c69e11144b68828da064045682cd72a71c9c7e0a79a7d23d71c36b7bab200",
	"InfoTextStyle/dark=true":            "02000b6b60ad3c39d5b9c9644e48547cb7cc12ebb6db1430f28de9c9dedf951a",
	"InfoTextStyle/dark=false":           "95890c0ae08e5c819d57e3ca5ca5b9f11dd602f0d88822f24f31a8c7ceb642bf",
	"KeyColumnStyle/dark=true":           "1262567b96c293b39fc209cb83d7b67717ee6d99297772691bd65becdaea8d27",
	"KeyColumnStyle/dark=false":          "a15c822bcabf270693e7ae25473885630e4ef235310802b886ce40c5d530f035",
	"MnemonicBoxStyle/dark=true":         "b6d51a6747f7db2eb85d691df0f0e41db855833fb09710cf6b49ae0ae4f70874",
	"MnemonicBoxStyle/dark=false":        "d04957e53089b86803fb5e3324406918f0e555d7358b9b37ab697e53b32131e1",
	"NetworkBadgeStyle/dark=true":        "5b2d218c8f439dc7b46c662ccf80c5b744d7677cd605c3d498583d77637e9d44",
	"NetworkBadgeStyle/dark=false":       "7376d8bca553f24c77e899c3f90a4b3e32470203345afe9b06e6d28fb2342abf",
	"PageIndicatorStyle/dark=true":       "914e3e1035ce3a9d863afe2f5dfd96416fcb5397368ca828aeafac3c06f48f7c",
	"PageIndicatorStyle/dark=false":      "d4bdd7d9e2dde656558470b20acc33006f4555db980a837a04a89846b7743ae0",
	"PlaceholderStyle/dark=true":         "fa2f35cc23013b45dc9e4e67fe23480df850abec201d1b3fd18a1a8fc2f2ff66",
	"PlaceholderStyle/dark=false":        "b89a7b6b4140757f74ddeef656545fa771d697b69caaccd133765f4563d623f1",
	"PlainStyle/dark=true":               "4830ab6d0bccdc99e7dfc1abd92e4ef9408ea528c9021ede12d8d1d0356189ae",
	"PlainStyle/dark=false":              "4830ab6d0bccdc99e7dfc1abd92e4ef9408ea528c9021ede12d8d1d0356189ae",
	"ProgressBarBoxStyle/dark=true":      "7d623a4d45ac614ec8e43c81b81c047a2a09c8fc7e2dc6d39ca3a239c18ca7e8",
	"ProgressBarBoxStyle/dark=false":     "905d87a95993cf88d3ab883e42629ddd7bcfe41b0a18cfabccae5f19a1befdf1",
	"ReceiveAddressBoxStyle/dark=true":   "fd506b50f85d401eaa50f8f605044d5f8561431d78c3758296910cca7fa14ebf",
	"ReceiveAddressBoxStyle/dark=false":  "0e7ecfe0cd5846a5029fa728c4570ff68c41319c27a27c1840599f1c054865f1",
	"RetrustBoxStyle/dark=true":          "1a6059632e4fb58fdc806fe0f14f31e66a9e4c1c37d772233bd8b42e8bcfd25d",
	"RetrustBoxStyle/dark=false":         "34a2cb8bc079b4c6c407a44a7d7dbb09cc8c9dd947bb7103fb229100acc74f72",
	"SearchBoxStyle/dark=true":           "98c4a70caea8a2e30752f11b23d9a21b4c1b8b21f7d79d13e5213a1e3b8c3625",
	"SearchBoxStyle/dark=false":          "518ee8f85a4c994b1f8ad8c5dde0ac25a8e7a5fed9d92022577a700ad0be172e",
	"SecondaryTextStyle/dark=true":       "ff7e3d9f707c96d2f38ca0790e6da28fc061cd667cec11c0424b9e23861ce286",
	"SecondaryTextStyle/dark=false":      "679841b3b1c7691957349caebf2783bee9805ffdf01ccedf57af3f55c6bda5e5",
	"SectionTitleStyle/dark=true":        "57753def62d0b57796fa66c7d2b144e0ed73869c2b6caf01678745feeaf0ecb9",
	"SectionTitleStyle/dark=false":       "95a611729f4337ce95cf7f0c23c858666749ccd22b6c1e7cd723b962dc961109",
	"SecurityWarningBoxStyle/dark=true":  "e407bf659dece8829365cee89877518e7a2b7666162abb592d26109d11ab564f",
	"SecurityWarningBoxStyle/dark=false": "3c0efc9461d7439c3432b3ed6fc68810124e2449823a2e9b0ba7a5751c60bb44",
	"StepBarStyle/dark=true":             "b8cd878c48ec3e6135555a742cc89eaf18c3f8fa79740e9cd670eee4e7a964ea",
	"StepBarStyle/dark=false":            "b8cd878c48ec3e6135555a742cc89eaf18c3f8fa79740e9cd670eee4e7a964ea",
	"TxFlowChangeStyle/dark=true":        "bdcd35416731a2b0d6bd8fb4c76debed1f240f2185119cb2592132be766cfc8a",
	"TxFlowChangeStyle/dark=false":       "2c4005a6b5597cc96817d208ec8dd32f9772f5e852d4086ff75666f130bb7837",
	"TxFlowFeeBoldStyle/dark=true":       "622e5400f03bbc0aaaa8dea28fdc435b9c3515b53c4e99324f62d656d59a0484",
	"TxFlowFeeBoldStyle/dark=false":      "73c611912587f8dd79ef0605cbee94a9cdcd4904e4db8309e85a56048dd3f01c",
	"TxFlowFeeStyle/dark=true":           "ef0cd85b29ff96ee59a04b4bad65df4b25980660048e0ee71a2ae8295ff83efc",
	"TxFlowFeeStyle/dark=false":          "63eb8636acc60982467d065f118413ec0a31f9bfc994a4140051eb0005bc7c17",
	"TxFlowMutedStyle/dark=true":         "f545dab74f7d1a12b577624f5dd1a7f0c8d39a1888c5fbe94b6f14a54adb349c",
	"TxFlowMutedStyle/dark=false":        "81a2a68d638c25d4393cb44aea5bf7e1bea94643094561d650097be56632a479",
	"TxFlowSelectedStyle/dark=true":      "ca369565287fd97922959b033220d21c36b5d176a42d7f19c7ded0bb8b399893",
	"TxFlowSelectedStyle/dark=false":     "1ca87f708fa7c0c7c938b2f933f5f69ec5f6b3a71be598acbb175c6fc61364a7",
	"TxFlowTextStyle/dark=true":          "1fb70939eab2076665ec6d3217554ad3b5c1b384597d14520acfcb0da6c69086",
	"TxFlowTextStyle/dark=false":         "1b707d5e658107e9635817f5491709365759b0f905a7a68adb7302d9691599ee",
	"VerifyAddressBoxStyle/dark=true":    "9ef9ec0b279d3da2682fe4d7e8f7f7e97b5c65e1e042dc05d58916106fa391d0",
	"VerifyAddressBoxStyle/dark=false":   "2454dc17d1039978735586ef5674760cbe4ca90a350e095846fe89f8e5387e9b",
}

func TestLegacyInlineStyleCharacterization(t *testing.T) {
	defer SetDarkBackground(true)
	for _, dark := range []bool{true, false} {
		SetDarkBackground(dark)
		for _, tc := range legacyInlineStyles() {
			got := sha256Hex(tc.build().Render(tc.sample))
			key := fmt.Sprintf("%s/dark=%v", tc.name, dark)
			if want := legacyExpectedHashes[key]; got != want {
				t.Errorf("%s (%s theme) rendered %s, want %s", tc.name, map[bool]string{true: "dark", false: "light"}[dark], got, want)
			}
		}
	}
}
