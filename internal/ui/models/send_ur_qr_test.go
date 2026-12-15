package models

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/ui"
	"github.com/BTCBap/hax/internal/ur"
)

func TestEncodeURQRFramesSmallStaysSinglePart(t *testing.T) {
	b64 := testPSBTBase64(t)
	psbtBytes, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}

	frames, err := encodeURQRFrames(psbtBytes)
	if err != nil {
		t.Fatalf("encodeURQRFrames: %v", err)
	}
	if len(frames) != 1 {
		t.Fatalf("expected single frame, got %d", len(frames))
	}
	want := strings.ToUpper(ur.EncodePSBTAsUR(psbtBytes))
	if frames[0] != want {
		t.Fatalf("frame mismatch:\n got %q\nwant %q", frames[0], want)
	}
	if strings.Count(frames[0], "/") != 1 {
		t.Fatalf("single-part frame should not carry a sequence header: %q", frames[0])
	}
}

func TestEncodeURQRFramesFits80Columns(t *testing.T) {
	psbtBytes, err := base64.StdEncoding.DecodeString(testBigPSBTBase64(t))
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}
	frames, err := encodeURQRFrames(psbtBytes)
	if err != nil {
		t.Fatalf("encodeURQRFrames: %v", err)
	}
	for i, frame := range frames {
		qr, err := ui.GenerateQRCodeHalfBlocks(frame)
		if err != nil {
			t.Fatalf("frame %d QR: %v", i, err)
		}
		firstLine, _, _ := strings.Cut(qr, "\n")
		if width := len([]rune(firstLine)); width > 80 {
			t.Fatalf("frame %d QR is %d cols wide, want <= 80", i, width)
		}
	}
}

func TestEncodeURQRFramesCapsAnimatedFrames(t *testing.T) {
	payload := make([]byte, 9000)
	for i := range payload {
		payload[i] = byte(i)
	}
	frames, err := encodeURQRFrames(payload)
	if err != nil {
		t.Fatalf("encodeURQRFrames: %v", err)
	}
	if len(frames) != maxURFrames {
		t.Fatalf("frame count = %d, want cap %d", len(frames), maxURFrames)
	}
	if strings.Count(frames[len(frames)-1], "/") != 2 {
		t.Fatalf("capped frames should end with mixed parts: %q", frames[len(frames)-1][:32])
	}
}

func TestEncodeURQRFramesLargeIsMultiPartAndDecodable(t *testing.T) {
	b64 := testBigPSBTBase64(t)
	psbtBytes, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatalf("decode base64: %v", err)
	}

	frames, err := encodeURQRFrames(psbtBytes)
	if err != nil {
		t.Fatalf("encodeURQRFrames: %v", err)
	}
	if len(frames) < 2 {
		t.Fatalf("expected multi-part frames, got %d", len(frames))
	}

	decoder := ur.NewDecoder()
	for i, frame := range frames {
		if frame != strings.ToUpper(frame) {
			t.Fatalf("frame %d is not uppercase", i)
		}
		if !strings.HasPrefix(frame, "UR:CRYPTO-PSBT/") {
			t.Fatalf("frame %d has unexpected prefix: %q", i, frame[:min(len(frame), 32)])
		}
		if err := decoder.Receive(frame); err != nil {
			t.Fatalf("frame %d rejected: %v", i, err)
		}
	}
	if !decoder.Complete() {
		t.Fatalf("decoder incomplete after all frames (progress %.2f)", decoder.Progress())
	}
	urType, cbor, err := decoder.Result()
	if err != nil {
		t.Fatalf("result: %v", err)
	}
	if urType != "crypto-psbt" {
		t.Fatalf("urType = %q", urType)
	}
	raw, err := ur.DecodePSBTParts(frames)
	if err != nil {
		t.Fatalf("DecodePSBTParts: %v", err)
	}
	if string(raw) != string(psbtBytes) {
		t.Fatalf("decoded PSBT differs from original")
	}
	if len(cbor) == 0 {
		t.Fatal("empty cbor result")
	}

	// First frame carries the sequence header and the pure fragments come first.
	first := strings.SplitN(frames[0], "/", 3)
	if len(first) != 3 {
		t.Fatalf("unexpected frame shape: %q", first)
	}
	header := strings.SplitN(first[1], "-", 2)
	if len(header) != 2 || header[0] != "1" {
		t.Fatalf("first frame header = %q", first[1])
	}
	seqLen := 0
	for _, ch := range header[1] {
		seqLen = seqLen*10 + int(ch-'0')
	}
	if seqLen < 2 || seqLen >= len(frames) {
		t.Fatalf("seqLen %d, frames %d", seqLen, len(frames))
	}
	if len(frames) > seqLen*2 {
		t.Fatalf("frame count %d exceeds 2*seqLen %d", len(frames), seqLen*2)
	}

	// A scanner that missed the first two pure frames can still finish using
	// the appended mixed fountain parts.
	partial := ur.NewDecoder()
	for _, frame := range frames[2:] {
		if err := partial.Receive(frame); err != nil {
			t.Fatalf("partial frame rejected: %v", err)
		}
	}
	if !partial.Complete() {
		t.Fatalf("mixed frames did not complete missing pure parts")
	}
}

func TestQRFrameTickAdvancesMultiPartUR(t *testing.T) {
	m := newTestSend(t)
	m.psbtBase64 = testBigPSBTBase64(t)
	m.qrFormat = "ur"
	m.showQRDisplay = true
	m.qrCache = &qrCodeCache{}
	m.generateQRFrames()
	if len(m.qrFrames) < 2 {
		t.Fatalf("expected animated frames, got %d", len(m.qrFrames))
	}
	m.qrRendered = m.renderQRFrame()
	if m.qrRendered == "" {
		t.Fatal("expected rendered QR")
	}

	updated, cmd := m.Update(QRFrameTickMsg{})
	got := asSendModel(t, updated)
	if got.qrFrameIndex != 1 {
		t.Fatalf("qrFrameIndex = %d, want 1", got.qrFrameIndex)
	}
	if cmd == nil {
		t.Fatal("expected next tick command")
	}
	if got.qrRendered == "" {
		t.Fatal("expected next frame to render")
	}
}
