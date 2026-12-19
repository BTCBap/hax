package models

import (
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

// ConnectionDiagnosticsMsg carries a finished diagnostics probe.
type ConnectionDiagnosticsMsg struct {
	Diagnostics ConnectionDiagnostics
	// Session is the wallet session that requested the probe.
	Session int
}

const (
	diagnosticsLabelWidth   = 13
	diagnosticsPinLines     = 3
	diagnosticsErrorLines   = 3
	diagnosticsDesiredWidth = 70
)

func (m SettingsModel) fetchConnectionDiagnostics() tea.Cmd {
	wm := m.walletManager
	session := walletSessionOf(wm)
	return func() tea.Msg {
		if wm == nil {
			return ConnectionDiagnosticsMsg{
				Diagnostics: wallet.ConnectionDiagnostics{Err: "wallet unavailable"},
				Session:     session,
			}
		}
		return ConnectionDiagnosticsMsg{Diagnostics: wm.GetConnectionDiagnostics(), Session: session}
	}
}

func (m SettingsModel) updateConnectionDiagnostics(msg tea.KeyPressMsg) (screenModel, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		m.showConnectionDiagnostics = false
		return m, nil
	case "r", "R":
		m.diagnosticsLoading = true
		m.connectionDiagnostics = ConnectionDiagnostics{}
		return m, m.fetchConnectionDiagnostics()
	}
	return m, nil
}

// formatLatency renders a round-trip duration in a compact human form.
func formatLatency(d time.Duration) string {
	if d <= 0 {
		return "—"
	}
	switch {
	case d < time.Millisecond:
		if us := d.Microseconds(); us > 0 {
			return fmt.Sprintf("%d µs", us)
		}
		return "<1 µs"
	case d < time.Second:
		return fmt.Sprintf("%d ms", d.Milliseconds())
	default:
		return fmt.Sprintf("%.1f s", d.Seconds())
	}
}

// formatCertFingerprint normalizes a certificate fingerprint to uppercase
// hex digits grouped in fours, separated by single spaces.
func formatCertFingerprint(fp string) string {
	fp = sanitizeLine(fp)
	var hexDigits []rune
	for _, r := range fp {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			hexDigits = append(hexDigits, unicode.ToUpper(r))
		}
	}
	if len(hexDigits) == 0 {
		return ""
	}
	groups := make([]string, 0, (len(hexDigits)+3)/4)
	for i := 0; i < len(hexDigits); i += 4 {
		end := min(i+4, len(hexDigits))
		groups = append(groups, string(hexDigits[i:end]))
	}
	return strings.Join(groups, " ")
}

// wrapFingerprint wraps grouped fingerprint text into at most maxLines lines
// of width cells. The number of lines is fixed so panel height never moves.
func wrapFingerprint(groups string, width, maxLines int) []string {
	if maxLines < 1 {
		maxLines = 1
	}
	if width < 1 {
		width = 1
	}
	if groups == "" {
		return nil
	}
	lines := wrapWords(groups, width)
	if len(lines) > maxLines {
		lines = lines[:maxLines]
		last := lines[maxLines-1]
		if width > 1 {
			last = truncateRunes(last, width-1, "")
		} else {
			last = ""
		}
		lines[maxLines-1] = last + "…"
	}
	return lines
}

func diagnosticsContentWidth(width int) int {
	if width <= 0 {
		width = 80
	}
	return max(1, min(diagnosticsDesiredWidth, panelContentWidth(width)))
}

func diagnosticsValue(s string) string {
	s = sanitizeLine(strings.TrimSpace(s))
	if s == "" {
		return "—"
	}
	return s
}

func diagnosticsRow(label, value string, valueStyle lipgloss.Style) string {
	return styles.DimText.Render(padCell(label+":", diagnosticsLabelWidth)) + "  " +
		valueStyle.Render(value)
}

func (m SettingsModel) viewConnectionDiagnostics() string {
	contentWidth := diagnosticsContentWidth(m.width)
	valueWidth := max(1, contentWidth-diagnosticsLabelWidth-2)
	loading := m.diagnosticsLoading
	diag := m.connectionDiagnostics

	value := func(s string) string {
		if loading {
			return "Checking…"
		}
		return diagnosticsValue(s)
	}
	rawValue := func(s string) string {
		if loading {
			return "Checking…"
		}
		s = sanitizeLine(strings.TrimSpace(s))
		if s == "" {
			return "—"
		}
		return s
	}

	backendType := ""
	switch diag.BackendType {
	case "electrum":
		backendType = "Electrum"
	case "rpc":
		backendType = "Bitcoin Core RPC"
	default:
		backendType = diag.BackendType
	}

	server := ""
	if diag.Host != "" {
		server = net.JoinHostPort(diag.Host, strconv.Itoa(diag.Port))
	}

	status := ""
	if !loading {
		if diag.Connected {
			status = "Connected"
		} else {
			status = "Disconnected"
		}
	}

	blockHeight := ""
	if !loading && diag.BlockHeight > 0 {
		blockHeight = fmt.Sprintf("%d", diag.BlockHeight)
	}

	lastSync := ""
	if !loading {
		if diag.LastSync.IsZero() {
			lastSync = "never"
		} else {
			lastSync = formatAge(time.Since(diag.LastSync))
		}
	}

	latency := ""
	if !loading && diag.Latency > 0 {
		latency = formatLatency(diag.Latency)
	}

	pinLines := []string{""}
	if loading {
		pinLines = []string{"Checking…"}
	} else if grouped := formatCertFingerprint(diag.CertFingerprint); grouped == "" {
		pinLines = []string{"n/a"}
	} else {
		pinLines = wrapFingerprint(grouped, valueWidth, diagnosticsPinLines)
	}

	pinContinuation := func(i int) string {
		if i < 0 || i >= len(pinLines) {
			return ""
		}
		return pinLines[i]
	}

	lines := []string{
		styles.SectionTitleStyle.Render("Connection Diagnostics"),
		"",
		diagnosticsRow("Backend", value(backendType), styles.HighlightText),
		diagnosticsRow("Server", value(server), styles.HighlightText),
		diagnosticsRow("Status", value(status), styles.NormalText),
		diagnosticsRow("Software", rawValue(diag.Software), styles.NormalText),
		diagnosticsRow("Protocol", rawValue(diag.Protocol), styles.NormalText),
		diagnosticsRow("Block height", value(blockHeight), styles.NormalText),
		diagnosticsRow("Last sync", value(lastSync), styles.NormalText),
		diagnosticsRow("Latency", value(latency), styles.NormalText),
		diagnosticsRow("TLS pin", pinContinuation(0), styles.HighlightText),
	}
	indent := strings.Repeat(" ", diagnosticsLabelWidth+2)
	for i := 1; i < diagnosticsPinLines; i++ {
		chunk := pinContinuation(i)
		if chunk != "" {
			chunk = styles.HighlightText.Render(chunk)
		}
		lines = append(lines, indent+chunk)
	}
	lines = append(lines, "")

	errorLines := make([]string, diagnosticsErrorLines)
	if !loading && diag.Err != "" {
		wrapped := wrapWords(sanitizeLine("Error: "+diag.Err), contentWidth)
		for i := 0; i < len(wrapped) && i < diagnosticsErrorLines; i++ {
			line := wrapped[i]
			if i == diagnosticsErrorLines-1 && len(wrapped) > diagnosticsErrorLines {
				line = truncateRunes(line, max(1, contentWidth-1), "") + "…"
			}
			errorLines[i] = styles.ErrorText.Render(line)
		}
	}
	lines = append(lines, errorLines...)
	lines = append(lines, "")
	lines = append(lines, styles.RenderHelp(
		styles.HK("r", "refresh"),
		styles.HK("esc", "close"),
	))

	for i, line := range lines {
		lines[i] = padCell(line, contentWidth)
	}
	return centeredPanel(strings.Join(lines, "\n"), m.width, m.height)
}
