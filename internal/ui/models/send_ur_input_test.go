package models

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/BTCBap/hax/internal/ur"
)

// encodePSBTURParts returns enough UR parts to complete the decoder for b64.
func encodePSBTURParts(t *testing.T, b64 string, maxFrag int) []string {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	encoder, err := ur.EncodePSBTMultiPart(raw, maxFrag)
	if err != nil {
		t.Fatalf("EncodePSBTMultiPart: %v", err)
	}
	if encoder.Segments() < 2 {
		t.Fatalf("PSBT %d bytes with fragment %d did not produce a multi-part UR", len(raw), maxFrag)
	}
	probe := ur.NewDecoder()
	var parts []string
	for i := 0; i < 200 && !probe.Complete(); i++ {
		part := encoder.NextPart()
		if part == "" {
			break
		}
		parts = append(parts, part)
		if err := probe.Receive(part); err != nil {
			t.Fatalf("probe receive: %v", err)
		}
	}
	if !probe.Complete() {
		t.Fatal("encoder parts did not complete the decoder")
	}
	return parts
}

func openURInput(t *testing.T, m SendModel) SendModel {
	t.Helper()
	m.step = SendStepReview
	m.showPSBTExport = true
	updated, _ := m.Update(keyRunes("u"))
	m = asSendModel(t, updated)
	if !m.showURInput {
		t.Fatal("pressing u did not open the UR input")
	}
	return m
}

func urInputIdleForLayout(w *MockWalletManager) SendModel {
	m := NewSendModel(w, 0, nil)
	m.step = SendStepReview
	m.showPSBTExport = true
	m.showURInput = true
	m.urInput = newTextInput()
	m.urInput.SetWidth(60)
	m.urInput.CharLimit = maxPastedPSBTLen
	m.urInput.Focus()
	return m
}

func urInputPartialForLayout(w *MockWalletManager) SendModel {
	m := urInputIdleForLayout(w)
	m.urDecoder = ur.NewDecoder()
	encoder, err := ur.EncodeMultiPart("crypto-psbt", make([]byte, 48), 16)
	if err == nil {
		_ = m.urDecoder.Receive(encoder.NextPart())
	}
	return m
}

func TestSend_URInputMultiPartPasteCompletesImport(t *testing.T) {
	m := newTestSend(t)
	m.walletManager = mockForPaste(t)
	big := testBigPSBTBase64(t)
	parts := encodePSBTURParts(t, big, 80)
	if len(parts) < 2 {
		t.Fatalf("expected multiple parts, got %d", len(parts))
	}

	m = openURInput(t, m)
	pasted := strings.Join(parts, "\r\n \t")
	updated, cmd := m.Update(pasteMsg(pasted))
	m = asSendModel(t, updated)

	if m.psbtExportErr != nil {
		t.Fatalf("psbtExportErr = %v, want nil", m.psbtExportErr)
	}
	if m.showURInput {
		t.Fatal("UR input stayed open after a complete multi-part paste")
	}
	if m.psbtBase64 != big {
		t.Fatalf("psbtBase64 length = %d, want %d", len(m.psbtBase64), len(big))
	}
	if cmd == nil {
		t.Fatal("expected post-import animation command")
	}
}

func TestSend_URInputPartialShowsProgressAndCompletes(t *testing.T) {
	m := newTestSend(t)
	m.walletManager = mockForPaste(t)
	big := testBigPSBTBase64(t)
	parts := encodePSBTURParts(t, big, 80)
	if len(parts) < 3 {
		t.Fatalf("expected at least 3 parts, got %d", len(parts))
	}
	m = openURInput(t, m)
	idleLines := len(strings.Split(m.View(), "\n"))

	for i, part := range parts {
		updated, _ := m.Update(pasteMsg(part))
		m = asSendModel(t, updated)
		updated, cmd := m.Update(keyCode(tea.KeyEnter))
		m = asSendModel(t, updated)

		if i < len(parts)-1 {
			if !m.showURInput {
				t.Fatalf("part %d closed the UR input early", i+1)
			}
			if m.psbtExportErr != nil {
				t.Fatalf("part %d: psbtExportErr = %v", i+1, m.psbtExportErr)
			}
			if m.urInput.Value() != "" {
				t.Fatalf("part %d: input not cleared: %q", i+1, m.urInput.Value())
			}
			view := m.View()
			if got := len(strings.Split(view, "\n")); got != idleLines {
				t.Fatalf("part %d: view height %d, want %d", i+1, got, idleLines)
			}
			probe := ur.NewDecoder()
			for j := 0; j <= i; j++ {
				if err := probe.Receive(parts[j]); err != nil {
					t.Fatalf("probe part %d: %v", j, err)
				}
			}
			want := fmt.Sprintf("Parts: %d received · %d%%", probe.PartsReceived(), int(probe.Progress()*100))
			if !strings.Contains(view, want) {
				t.Fatalf("part %d: view missing %q:\n%s", i+1, want, stripANSI(view))
			}
			continue
		}

		if cmd == nil {
			t.Fatal("expected completion command on last part")
		}
		if m.showURInput {
			t.Fatal("UR input stayed open after the final part")
		}
		if m.psbtExportErr != nil {
			t.Fatalf("psbtExportErr = %v, want nil", m.psbtExportErr)
		}
		if m.psbtBase64 != big {
			t.Fatalf("psbtBase64 length = %d, want %d", len(m.psbtBase64), len(big))
		}
	}
}

func TestSend_URInputEscDiscardsDecoder(t *testing.T) {
	m := newTestSend(t)
	m.walletManager = mockForPaste(t)
	big := testBigPSBTBase64(t)
	parts := encodePSBTURParts(t, big, 80)
	m = openURInput(t, m)

	updated, _ := m.Update(pasteMsg(parts[0]))
	m = asSendModel(t, updated)
	updated, _ = m.Update(keyCode(tea.KeyEnter))
	m = asSendModel(t, updated)
	if !m.showURInput || m.urDecoder == nil || m.urDecoder.PartsReceived() != 1 {
		t.Fatalf("expected one accumulated part before esc")
	}

	updated, _ = m.Update(keyCode(tea.KeyEsc))
	m = asSendModel(t, updated)
	if m.showURInput || m.urDecoder != nil || m.urInputBytes != 0 {
		t.Fatal("esc did not discard the UR decoder state")
	}

	m = openURInput(t, m)
	updated, _ = m.Update(pasteMsg(parts[0]))
	m = asSendModel(t, updated)
	updated, _ = m.Update(keyCode(tea.KeyEnter))
	m = asSendModel(t, updated)
	if !strings.Contains(m.View(), "Parts: 1 received") {
		t.Fatalf("decoder state survived esc:\n%s", stripANSI(m.View()))
	}
}

func TestSend_URInputSinglePartStillImports(t *testing.T) {
	m := newTestSend(t)
	m.walletManager = mockForPaste(t)
	small := testPSBTBase64(t)
	raw, err := base64.StdEncoding.DecodeString(small)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	single := strings.ToUpper(ur.EncodePSBTAsUR(raw))
	m = openURInput(t, m)

	updated, _ := m.Update(pasteMsg(single))
	m = asSendModel(t, updated)
	updated, cmd := m.Update(keyCode(tea.KeyEnter))
	m = asSendModel(t, updated)
	if cmd == nil || m.showURInput || m.psbtExportErr != nil {
		t.Fatalf("single-part UR import failed: show=%v err=%v cmd=%v", m.showURInput, m.psbtExportErr, cmd != nil)
	}
	if m.psbtBase64 != small {
		t.Fatal("single-part UR imported a different PSBT")
	}
}

func TestSend_URInputBoundsPastedSize(t *testing.T) {
	m := newTestSend(t)
	m.walletManager = mockForPaste(t)
	big := testBigPSBTBase64(t)
	parts := encodePSBTURParts(t, big, 80)
	m = openURInput(t, m)

	updated, _ := m.Update(pasteMsg(parts[0]))
	m = asSendModel(t, updated)
	m.urInputBytes = maxPastedPSBTLen
	updated, _ = m.Update(keyCode(tea.KeyEnter))
	m = asSendModel(t, updated)
	if m.psbtExportErr == nil || !strings.Contains(m.psbtExportErr.Error(), "too large") {
		t.Fatalf("psbtExportErr = %v, want too large", m.psbtExportErr)
	}
	if m.showURInput || m.urDecoder != nil {
		t.Fatal("oversized input did not reset UR input state")
	}
}

func TestDecodePSBTTextMultiPart(t *testing.T) {
	small := testPSBTBase64(t)
	parts := encodePSBTURParts(t, small, 50)
	pasted := strings.Join(parts, "\n  ")

	b64, err := decodePSBTText(pasted)
	if err != nil {
		t.Fatalf("decodePSBTText: %v", err)
	}
	if b64 != small {
		t.Fatalf("decoded base64 differs from original")
	}
	if _, err := decodePSBTText(strings.Join(parts[:len(parts)-1], "\n")); err == nil {
		t.Fatal("expected error for incomplete multi-part paste")
	}
	// A wrapped continuation token stays attached to its part.
	wrapped := parts[0][:len(parts[0])/2] + "\n" + parts[0][len(parts[0])/2:] + "\n" + strings.Join(parts[1:], "\n")
	if got, err := decodePSBTText(wrapped); err != nil || got != small {
		t.Fatalf("wrapped parts decode failed: %v", err)
	}
}

func TestSend_URInputHeightStableAt80x24And120x40(t *testing.T) {
	for _, size := range []struct {
		name string
		w, h int
	}{
		{"80x24", 80, 24},
		{"120x40", 120, 40},
	} {
		t.Run(size.name, func(t *testing.T) {
			m := newTestSend(t)
			m.walletManager = mockForPaste(t)
			m.width, m.height = size.w, size.h
			big := testBigPSBTBase64(t)
			parts := encodePSBTURParts(t, big, 80)
			m = openURInput(t, m)

			idle := m.View()
			wantLines := len(strings.Split(idle, "\n"))
			if strings.Contains(idle, "Parts:") {
				t.Fatal("idle UR input should show a blank status line")
			}
			updated, _ := m.Update(pasteMsg(parts[0]))
			m = asSendModel(t, updated)
			updated, _ = m.Update(keyCode(tea.KeyEnter))
			m = asSendModel(t, updated)
			partial := m.View()
			if got := len(strings.Split(partial, "\n")); got != wantLines {
				t.Fatalf("partial view %d lines, idle %d", got, wantLines)
			}
			if !strings.Contains(partial, "Parts: 1 received") {
				t.Fatalf("partial view missing progress:\n%s", stripANSI(partial))
			}
		})
	}
}
