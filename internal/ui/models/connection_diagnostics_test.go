package models

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/wallet"
)

const testCertFingerprint = "00112233445566778899aabbccddeeff" +
	"0123456789abcdef0123456789abcdef"

func loadedDiagnostics() ConnectionDiagnostics {
	return ConnectionDiagnostics{
		BackendType:     string(backend.BackendTypeElectrum),
		Host:            "electrum.example.com",
		Port:            50002,
		Software:        "ElectrumX 1.16.0",
		Protocol:        "1.4",
		CertFingerprint: testCertFingerprint,
		BlockHeight:     890123,
		LastSync:        time.Now().Add(-5 * time.Minute),
		Latency:         42 * time.Millisecond,
		Connected:       true,
	}
}

func openDiagnostics(t *testing.T, m SettingsModel) (SettingsModel, tea.Cmd) {
	t.Helper()
	model, cmd := m.Update(settingsKey("x"))
	updated, ok := model.(SettingsModel)
	if !ok {
		t.Fatalf("update returned %T, want SettingsModel", model)
	}
	if !updated.showConnectionDiagnostics {
		t.Fatal("x did not open the connection diagnostics panel")
	}
	return updated, cmd
}

func TestFormatLatency(t *testing.T) {
	cases := []struct {
		d    time.Duration
		want string
	}{
		{0, "—"},
		{500 * time.Nanosecond, "<1 µs"},
		{850 * time.Microsecond, "850 µs"},
		{42 * time.Millisecond, "42 ms"},
		{1500 * time.Millisecond, "1.5 s"},
	}
	for _, tc := range cases {
		if got := formatLatency(tc.d); got != tc.want {
			t.Errorf("formatLatency(%v) = %q, want %q", tc.d, got, tc.want)
		}
	}
}

func TestFormatCertFingerprint(t *testing.T) {
	if got, want := formatCertFingerprint("aa:bb:cc:dd:ee:ff:00:11"), "AABB CCDD EEFF 0011"; got != want {
		t.Fatalf("formatCertFingerprint = %q, want %q", got, want)
	}
	if got := formatCertFingerprint(""); got != "" {
		t.Fatalf("empty fingerprint = %q, want empty", got)
	}
	groups := formatCertFingerprint(testCertFingerprint)
	if strings.Contains(groups, ":") || strings.Contains(groups, "00112233") {
		t.Fatalf("fingerprint not grouped in fours: %q", groups)
	}
	lines := wrapFingerprint(groups, 55, diagnosticsPinLines)
	if len(lines) == 0 || len(lines) > diagnosticsPinLines {
		t.Fatalf("wrapped fingerprint lines = %d, want 1..%d", len(lines), diagnosticsPinLines)
	}
	for _, line := range lines {
		if len([]rune(line)) > 55 {
			t.Fatalf("fingerprint line %q is wider than 55", line)
		}
	}
}

func TestSettings_ConnectionDiagnosticsPanel(t *testing.T) {
	calls := 0
	mock := NewMockWalletManager()
	mock.GetConnectionDiagnosticsFn = func() ConnectionDiagnostics {
		calls++
		return loadedDiagnostics()
	}

	m := NewSettingsModel(mock, nil)
	m.width, m.height = 80, 24

	m, cmd := openDiagnostics(t, m)
	if cmd == nil {
		t.Fatal("opening diagnostics did not return a command")
	}
	if !m.diagnosticsLoading {
		t.Fatal("diagnostics should start in loading state")
	}

	loading := m.View()
	_ = m.View()
	if calls != 0 {
		t.Fatalf("View called GetConnectionDiagnostics %d times, want 0", calls)
	}
	if !strings.Contains(stripANSI(loading), "Checking…") {
		t.Fatalf("loading view missing Checking… placeholder:\n%s", stripANSI(loading))
	}
	assertFits(t, loading, 80)
	loadingLines := requireLineCount(t, loading)
	for _, label := range []string{"Backend", "Server", "Software", "Protocol", "Block height", "Last sync", "Latency", "TLS pin"} {
		if !strings.Contains(stripANSI(loading), label) {
			t.Fatalf("loading view missing row %q:\n%s", label, stripANSI(loading))
		}
	}

	msg := extractMsg(cmd)
	diagMsg, ok := msg.(ConnectionDiagnosticsMsg)
	if !ok {
		t.Fatalf("command returned %T, want ConnectionDiagnosticsMsg", msg)
	}
	if calls != 1 {
		t.Fatalf("GetConnectionDiagnostics called %d times, want 1", calls)
	}
	model, _ := m.Update(diagMsg)
	m = model.(SettingsModel)

	loaded := m.View()
	loadedPlain := stripANSI(loaded)
	if strings.Contains(loadedPlain, "Checking…") {
		t.Fatalf("loaded view still shows Checking…:\n%s", loadedPlain)
	}
	for _, want := range []string{
		"Electrum",
		"electrum.example.com:50002",
		"ElectrumX 1.16.0",
		"1.4",
		"890123",
		"5m ago",
		"42 ms",
		"0011 2233",
	} {
		if !strings.Contains(loadedPlain, want) {
			t.Fatalf("loaded view missing %q:\n%s", want, loadedPlain)
		}
	}
	assertFits(t, loaded, 80)
	if got := requireLineCount(t, loaded); got != loadingLines {
		t.Fatalf("loaded view has %d lines, loading had %d", got, loadingLines)
	}

	model, _ = m.Update(ConnectionDiagnosticsMsg{Diagnostics: ConnectionDiagnostics{Err: "connection refused"}})
	errorModel := model.(SettingsModel)
	errorView := errorModel.View()
	errorPlain := stripANSI(errorView)
	if !strings.Contains(errorPlain, "Error: connection refused") {
		t.Fatalf("error view missing error text:\n%s", errorPlain)
	}
	assertFits(t, errorView, 80)
	if got := requireLineCount(t, errorView); got != loadingLines {
		t.Fatalf("error view has %d lines, loading had %d", got, loadingLines)
	}
}

func TestSettings_ConnectionDiagnosticsRPCNoTLS(t *testing.T) {
	mock := NewMockWalletManager()
	mock.GetConnectionDiagnosticsFn = func() ConnectionDiagnostics {
		return ConnectionDiagnostics{
			BackendType: string(backend.BackendTypeRPC),
			Host:        "127.0.0.1",
			Port:        8332,
			Software:    "/Satoshi:27.0.0/",
			Protocol:    "main",
			BlockHeight: 900000,
			Connected:   true,
		}
	}
	m := NewSettingsModel(mock, nil)
	m.width, m.height = 80, 24
	m, cmd := openDiagnostics(t, m)
	model, _ := m.Update(extractMsg(cmd))
	m = model.(SettingsModel)
	plain := stripANSI(m.View())
	if !strings.Contains(plain, "Bitcoin Core RPC") {
		t.Fatalf("RPC backend type missing:\n%s", plain)
	}
	if !strings.Contains(plain, "TLS pin:") || !strings.Contains(plain, "n/a") {
		t.Fatalf("empty TLS pin should show n/a:\n%s", plain)
	}
}

func TestSettings_ConnectionDiagnosticsRefreshAndClose(t *testing.T) {
	calls := 0
	mock := NewMockWalletManager()
	mock.GetConnectionDiagnosticsFn = func() ConnectionDiagnostics {
		calls++
		return ConnectionDiagnostics{BackendType: "electrum", Connected: true}
	}
	m := NewSettingsModel(mock, nil)
	m.width, m.height = 80, 24
	m, cmd := openDiagnostics(t, m)
	model, _ := m.Update(extractMsg(cmd))
	m = model.(SettingsModel)
	if calls != 1 {
		t.Fatalf("initial load called %d times, want 1", calls)
	}

	model, refreshCmd := m.Update(settingsKey("r"))
	m = model.(SettingsModel)
	if refreshCmd == nil || !m.diagnosticsLoading {
		t.Fatal("r should restart the diagnostics probe")
	}
	if !strings.Contains(stripANSI(m.View()), "Checking…") {
		t.Fatal("refresh should show Checking… before the result arrives")
	}
	model, _ = m.Update(extractMsg(refreshCmd))
	m = model.(SettingsModel)
	if calls != 2 {
		t.Fatalf("refresh called %d times, want 2", calls)
	}

	model, _ = m.Update(settingsKey("esc"))
	m = model.(SettingsModel)
	if m.showConnectionDiagnostics {
		t.Fatal("esc should close the diagnostics panel")
	}
}

func TestSettings_ConnectionDiagnosticsKeepMockValues(t *testing.T) {
	var got wallet.ConnectionDiagnostics
	mock := NewMockWalletManager()
	mock.GetConnectionDiagnosticsFn = func() wallet.ConnectionDiagnostics {
		got = ConnectionDiagnostics{
			BackendType:     "electrum",
			Host:            "node.example",
			Port:            443,
			Software:        "Fulcrum 1.9.1",
			Protocol:        "1.4",
			CertFingerprint: "AABBCCDD",
			BlockHeight:     100,
			LastSync:        time.Now().Add(-2 * time.Hour),
			Latency:         850 * time.Microsecond,
			Connected:       true,
		}
		return got
	}
	m := NewSettingsModel(mock, nil)
	m.width, m.height = 80, 24
	m, cmd := openDiagnostics(t, m)
	model, _ := m.Update(extractMsg(cmd))
	m = model.(SettingsModel)
	plain := stripANSI(m.View())
	for _, want := range []string{"node.example:443", "Fulcrum 1.9.1", "1.4", "100", "2h ago", "850 µs", "AABB CCDD"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("panel missing mock value %q:\n%s", want, plain)
		}
	}
}
