package wallet

import (
	"testing"

	"github.com/BTCBap/hax/internal/backend"
)

type diagnosticsBackend struct {
	mockBroadcastBackend
	height    int64
	heightErr error
	calls     int
}

func (b *diagnosticsBackend) Endpoint() (string, int) { return "node.example", 50002 }
func (b *diagnosticsBackend) ServerInfo() (string, string) {
	return "ElectrumX 1.16.0", "1.4"
}
func (b *diagnosticsBackend) CertFingerprint() string { return "AA:BB" }
func (b *diagnosticsBackend) GetBlockHeight() (int64, error) {
	b.calls++
	if b.heightErr != nil {
		return 0, b.heightErr
	}
	return b.height, nil
}

func TestGetConnectionDiagnostics(t *testing.T) {
	b := &diagnosticsBackend{height: 900123}
	m, err := NewWalletManager(t.TempDir(), b)
	if err != nil {
		t.Fatal(err)
	}
	m.state.MarkSynced(899999)
	wantSync := m.GetState().LastSyncAt

	diag := m.GetConnectionDiagnostics()
	if b.calls != 1 {
		t.Fatalf("GetBlockHeight called %d times, want 1", b.calls)
	}
	if diag.BackendType != string(backend.BackendTypeElectrum) {
		t.Errorf("BackendType = %q", diag.BackendType)
	}
	if diag.Host != "node.example" || diag.Port != 50002 {
		t.Errorf("server = %s:%d", diag.Host, diag.Port)
	}
	if diag.Software != "ElectrumX 1.16.0" || diag.Protocol != "1.4" {
		t.Errorf("server info = %q %q", diag.Software, diag.Protocol)
	}
	if diag.CertFingerprint != "AA:BB" {
		t.Errorf("CertFingerprint = %q", diag.CertFingerprint)
	}
	if diag.BlockHeight != 900123 {
		t.Errorf("BlockHeight = %d, want 900123", diag.BlockHeight)
	}
	if !diag.LastSync.Equal(wantSync) {
		t.Errorf("LastSync = %v, want %v", diag.LastSync, wantSync)
	}
	if diag.Latency < 0 {
		t.Errorf("Latency = %v", diag.Latency)
	}
	if !diag.Connected || diag.Err != "" {
		t.Errorf("Connected = %v, Err = %q", diag.Connected, diag.Err)
	}
}

func TestGetConnectionDiagnosticsHeightErrorKeepsLastSync(t *testing.T) {
	b := &diagnosticsBackend{heightErr: errDropped}
	m, err := NewWalletManager(t.TempDir(), b)
	if err != nil {
		t.Fatal(err)
	}
	m.state.MarkSynced(899999)

	diag := m.GetConnectionDiagnostics()
	if diag.Err == "" {
		t.Fatal("expected error from GetBlockHeight")
	}
	if diag.BlockHeight != 899999 {
		t.Errorf("BlockHeight = %d, want cached 899999", diag.BlockHeight)
	}
	if diag.LastSync.IsZero() {
		t.Error("LastSync should come from wallet state")
	}
}
