package ur

import (
	"bytes"
	"strings"
	"testing"
)

var urEncoderPartsExpected = []string{
	"ur:bytes/1-9/lpadascfadaxcywenbpljkhdcahkadaemejtswhhylkepmykhhtsytsnoyoyaxaedsuttydmmhhpktpmsrjtdkgslpgh",
	"ur:bytes/2-9/lpaoascfadaxcywenbpljkhdcagwdpfnsboxgwlbaawzuefywkdplrsrjynbvygabwjldapfcsgmghhkhstlrdcxaefz",
	"ur:bytes/3-9/lpaxascfadaxcywenbpljkhdcahelbknlkuejnbadmssfhfrdpsbiegecpasvssovlgeykssjykklronvsjksopdzmol",
	"ur:bytes/4-9/lpaaascfadaxcywenbpljkhdcasotkhemthydawydtaxneurlkosgwcekonertkbrlwmplssjtammdplolsbrdzcrtas",
	"ur:bytes/5-9/lpahascfadaxcywenbpljkhdcatbbdfmssrkzmcwnezelennjpfzbgmuktrhtejscktelgfpdlrkfyfwdajldejokbwf",
	"ur:bytes/6-9/lpamascfadaxcywenbpljkhdcackjlhkhybssklbwefectpfnbbectrljectpavyrolkzczcpkmwidmwoxkilghdsowp",
	"ur:bytes/7-9/lpatascfadaxcywenbpljkhdcavszmwnjkwtclrtvaynhpahrtoxmwvwatmedibkaegdosftvandiodagdhthtrlnnhy",
	"ur:bytes/8-9/lpayascfadaxcywenbpljkhdcadmsponkkbbhgsoltjntegepmttmoonftnbuoiyrehfrtsabzsttorodklubbuyaetk",
	"ur:bytes/9-9/lpasascfadaxcywenbpljkhdcajskecpmdckihdyhphfotjojtfmlnwmadspaxrkytbztpbauotbgtgtaeaevtgavtny",
	"ur:bytes/10-9/lpbkascfadaxcywenbpljkhdcahkadaemejtswhhylkepmykhhtsytsnoyoyaxaedsuttydmmhhpktpmsrjtwdkiplzs",
	"ur:bytes/11-9/lpbdascfadaxcywenbpljkhdcahelbknlkuejnbadmssfhfrdpsbiegecpasvssovlgeykssjykklronvsjkvetiiapk",
	"ur:bytes/12-9/lpbnascfadaxcywenbpljkhdcarllaluzmdmgstospeyiefmwejlwtpedamktksrvlcygmzemovovllarodtmtbnptrs",
	"ur:bytes/13-9/lpbtascfadaxcywenbpljkhdcamtkgtpknghchchyketwsvwgwfdhpgmgtylctotzopdrpayoschcmhplffziachrfgd",
	"ur:bytes/14-9/lpbaascfadaxcywenbpljkhdcapazewnvonnvdnsbyleynwtnsjkjndeoldydkbkdslgjkbbkortbelomueekgvstegt",
	"ur:bytes/15-9/lpbsascfadaxcywenbpljkhdcaynmhpddpzmversbdqdfyrehnqzlugmjzmnmtwmrouohtstgsbsahpawkditkckynwt",
	"ur:bytes/16-9/lpbeascfadaxcywenbpljkhdcawygekobamwtlihsnpalnsghenskkiynthdzotsimtojetprsttmukirlrsbtamjtpd",
	"ur:bytes/17-9/lpbyascfadaxcywenbpljkhdcamklgftaxykpewyrtqzhydntpnytyisincxmhtbceaykolduortotiaiaiafhiaoyce",
	"ur:bytes/18-9/lpbgascfadaxcywenbpljkhdcahkadaemejtswhhylkepmykhhtsytsnoyoyaxaedsuttydmmhhpktpmsrjtntwkbkwy",
	"ur:bytes/19-9/lpbwascfadaxcywenbpljkhdcadekicpaajootjzpsdrbalpeywllbdsnbinaerkurspbncxgslgftvtsrjtksplcpeo",
	"ur:bytes/20-9/lpbbascfadaxcywenbpljkhdcayapmrleeleaxpasfrtrdkncffwjyjzgyetdmlewtkpktgllepfrltataztksmhkbot",
}

const urSinglePartExpected = "ur:bytes/hdeymejtswhhylkepmykhhtsytsnoyoyaxaedsuttydmmhhpktpmsrjtgwdpfnsboxgwlbaawzuefywkdplrsrjynbvygabwjldapfcsdwkbrkch"

func encodeBytesUR(t *testing.T, data []byte, maxFragmentLen int) *Encoder {
	t.Helper()
	var buf cborBuf
	buf.writeBytes(data)
	encoder, err := EncodeMultiPart("bytes", buf.data, maxFragmentLen)
	if err != nil {
		t.Fatalf("EncodeMultiPart failed: %v", err)
	}
	return encoder
}

func TestURSinglePartVector(t *testing.T) {
	message := makeMessage(50, "Wolf")
	encoder := encodeBytesUR(t, message, 1000)
	got := encoder.NextPart()
	if got != urSinglePartExpected {
		t.Fatalf("single-part UR mismatch:\n got %s\nwant %s", got, urSinglePartExpected)
	}
	if again := encoder.NextPart(); again != got {
		t.Fatal("single-part encoder should repeat the same UR")
	}

	decoder := NewDecoder()
	if err := decoder.Receive(strings.ToUpper(got)); err != nil {
		t.Fatalf("Receive: %v", err)
	}
	if !decoder.Complete() || decoder.Progress() != 1 || decoder.PartsReceived() != 1 {
		t.Fatalf("single-part state complete=%v progress=%v parts=%d",
			decoder.Complete(), decoder.Progress(), decoder.PartsReceived())
	}
	urType, cborData, err := decoder.Result()
	if err != nil {
		t.Fatal(err)
	}
	if urType != "bytes" {
		t.Fatalf("urType = %q, want bytes", urType)
	}
	var wantBuf cborBuf
	wantBuf.writeBytes(message)
	if !bytes.Equal(cborData, wantBuf.data) {
		t.Fatal("decoded CBOR differs from original")
	}
}

func TestUREncoderVector(t *testing.T) {
	message := makeMessage(256, "Wolf")
	encoder := encodeBytesUR(t, message, 30)
	for i, want := range urEncoderPartsExpected {
		if got := encoder.NextPart(); got != want {
			t.Fatalf("part %d mismatch:\n got %s\nwant %s", i, got, want)
		}
	}
}

func TestURMultiPartRoundTripWithDroppedParts(t *testing.T) {
	message := makeMessage(32767, "Wolf")
	encoder := encodeBytesUR(t, message, 1000)
	decoder := NewDecoder()
	for i := 0; i < 300 && !decoder.Complete(); i++ {
		part := encoder.NextPart()
		// Drop the first five fixed-rate parts to force mixed-part recovery.
		if i < 5 {
			continue
		}
		if err := decoder.Receive(part); err != nil {
			t.Fatalf("Receive part %d: %v", i, err)
		}
	}
	if !decoder.Complete() {
		t.Fatalf("decoder did not complete (progress %.2f)", decoder.Progress())
	}
	urType, cborData, err := decoder.Result()
	if err != nil {
		t.Fatalf("Result: %v", err)
	}
	if urType != "bytes" {
		t.Fatalf("urType = %q, want bytes", urType)
	}
	var wantBuf cborBuf
	wantBuf.writeBytes(message)
	if !bytes.Equal(cborData, wantBuf.data) {
		t.Fatal("round-trip CBOR mismatch")
	}
}

func TestURDecoderMultiPartProgress(t *testing.T) {
	message := makeMessage(52, "Wolf")
	encoder := encodeBytesUR(t, message, 30)
	first := encoder.NextPart()
	second := encoder.NextPart()
	if !strings.Contains(first, "/1-2/") || !strings.Contains(second, "/2-2/") {
		t.Fatalf("expected two parts, got %q and %q", first, second)
	}
	decoder := NewDecoder()
	if decoder.Complete() || decoder.Progress() != 0 {
		t.Fatal("fresh decoder should not be complete")
	}
	if _, _, err := decoder.Result(); err == nil {
		t.Fatal("Result should error before completion")
	}
	if err := decoder.Receive(first); err != nil {
		t.Fatal(err)
	}
	if decoder.Complete() {
		t.Fatal("decoder completed after only one of two parts")
	}
	if got := decoder.Progress(); got < 0.49 || got > 0.51 {
		t.Fatalf("Progress = %v, want 0.5", got)
	}
	if decoder.PartsReceived() != 1 {
		t.Fatalf("PartsReceived = %d, want 1", decoder.PartsReceived())
	}
	// Duplicate first part is ignored.
	if err := decoder.Receive(first); err != nil {
		t.Fatal(err)
	}
	if decoder.PartsReceived() != 1 {
		t.Fatalf("PartsReceived after duplicate = %d, want 1", decoder.PartsReceived())
	}
	if err := decoder.Receive(second); err != nil {
		t.Fatal(err)
	}
	if !decoder.Complete() || decoder.Progress() != 1 {
		t.Fatalf("decoder state complete=%v progress=%v", decoder.Complete(), decoder.Progress())
	}
	// Further parts after completion are ignored.
	if err := decoder.Receive(first); err != nil {
		t.Fatalf("Receive after complete: %v", err)
	}
}

func TestURDecoderRejectsMalformedInput(t *testing.T) {
	encoder := encodeBytesUR(t, makeMessage(52, "Wolf"), 30)
	part1 := encoder.NextPart()
	part2 := encoder.NextPart()
	otherEncoder := encodeBytesUR(t, makeMessage(52, "Fox"), 30)
	otherPart1 := otherEncoder.NextPart()
	otherPart2 := otherEncoder.NextPart()

	cases := []struct {
		name  string
		parts []string
	}{
		{"not ur", []string{"cHNidP8"}},
		{"empty", []string{""}},
		{"no body", []string{"ur:bytes/"}},
		{"no slash", []string{"ur:bytes"}},
		{"extra slash", []string{"ur:bytes/1-2/aa/bb"}},
		{"bad type char", []string{"ur:by_tes/aaaa"}},
		{"too long type", []string{"ur:" + strings.Repeat("a", maxURTypeLen+1) + "/aaaa"}},
		{"bad seq header", []string{"ur:bytes/1x-2/" + strings.SplitN(part1, "/", 3)[2]}},
		{"zero seqNum", []string{"ur:bytes/0-2/" + strings.SplitN(part1, "/", 3)[2]}},
		{"seqLen too large", []string{"ur:bytes/1-10001/" + strings.SplitN(part1, "/", 3)[2]}},
		{"path header mismatch", []string{strings.Replace(part1, "/1-2/", "/2-2/", 1)}},
		{"corrupt body", []string{part1[:len(part1)-1] + flipLastChar(part1)}},
		{"type mismatch", []string{part1, strings.Replace(part2, "ur:bytes/", "ur:other/", 1)}},
		{"single after multi", []string{part1, urSinglePartExpected}},
		{"header mismatch across messages", []string{part1, otherPart2}},
		{"type mismatch other message", []string{part1, strings.Replace(otherPart1, "ur:bytes/", "ur:other/", 1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			decoder := NewDecoder()
			var err error
			for _, p := range tc.parts {
				if err = decoder.Receive(p); err != nil {
					break
				}
			}
			if err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	// A corrupted checksum on an otherwise valid part must be rejected.
	corrupt := part2[:len(part2)-1] + flipLastChar(part2)
	decoder := NewDecoder()
	if err := decoder.Receive(part1); err != nil {
		t.Fatal(err)
	}
	if err := decoder.Receive(corrupt); err == nil {
		t.Fatal("expected error for corrupted part")
	}
}

func flipLastChar(s string) string {
	last := s[len(s)-1]
	if last == 'a' {
		return "b"
	}
	return "a"
}

func TestDecoderEncodeMultiPartLimits(t *testing.T) {
	var buf cborBuf
	buf.writeBytes([]byte{1, 2, 3})
	if _, err := EncodeMultiPart("bytes", buf.data, minFragmentLen-1); err == nil {
		t.Fatal("expected error for maxFragmentLen below minimum")
	}
	if _, err := EncodeMultiPart("", buf.data, 100); err == nil {
		t.Fatal("expected error for empty UR type")
	}
	if _, err := EncodeMultiPart("bytes", nil, 100); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if err := NewDecoder().Receive("ur:bytes/zz"); err == nil {
		t.Fatal("expected error for invalid bytewords")
	}
	if _, _, err := NewDecoder().Result(); err == nil {
		t.Fatal("expected error for Result on empty decoder")
	}
	var nilDecoder *Decoder
	if err := nilDecoder.Receive("ur:bytes/aa"); err == nil {
		t.Fatal("nil decoder should error")
	}
	if nilDecoder.Complete() || nilDecoder.Progress() != 0 || nilDecoder.PartsReceived() != 0 {
		t.Fatal("nil decoder state should be zero")
	}
	if _, _, err := nilDecoder.Result(); err == nil {
		t.Fatal("nil decoder Result should error")
	}
	var nilEncoder *Encoder
	if nilEncoder.NextPart() != "" {
		t.Fatal("nil encoder NextPart should be empty")
	}
}

func TestDecodePSBTParts(t *testing.T) {
	raw := bytes.Repeat([]byte{0xAB, 0xCD, 0xEF}, 700)

	t.Run("single part", func(t *testing.T) {
		encoder, err := EncodePSBTMultiPart(raw, 4096)
		if err != nil {
			t.Fatal(err)
		}
		part := encoder.NextPart()
		if strings.Contains(part, "-1/") {
			t.Fatalf("small PSBT should be single-part, got %q", part[:40])
		}
		if !strings.HasPrefix(part, "ur:crypto-psbt/") {
			t.Fatalf("unexpected prefix %q", part[:20])
		}
		got, err := DecodePSBTParts([]string{strings.ToUpper(part)})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, raw) {
			t.Fatal("decoded PSBT differs from original")
		}
	})

	t.Run("multi part", func(t *testing.T) {
		encoder, err := EncodePSBTMultiPart(raw, 100)
		if err != nil {
			t.Fatal(err)
		}
		decoder := NewDecoder()
		var parts []string
		for i := 0; i < 200 && !decoder.Complete(); i++ {
			part := encoder.NextPart()
			parts = append(parts, part)
			if err := decoder.Receive(part); err != nil {
				t.Fatal(err)
			}
		}
		if !decoder.Complete() {
			t.Fatal("decoder did not complete from multi-part PSBT frames")
		}
		urType, _, err := decoder.Result()
		if err != nil {
			t.Fatal(err)
		}
		if urType != "crypto-psbt" {
			t.Fatalf("urType = %q, want crypto-psbt", urType)
		}
		got, err := DecodePSBTParts(parts)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, raw) {
			t.Fatal("decoded PSBT differs from original")
		}
	})

	t.Run("legacy psbt type", func(t *testing.T) {
		var buf cborBuf
		buf.writeBytes(raw[:500])
		encoder, err := EncodeMultiPart("psbt", buf.data, 1000)
		if err != nil {
			t.Fatal(err)
		}
		got, err := DecodePSBTParts([]string{encoder.NextPart()})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, raw[:500]) {
			t.Fatal("decoded legacy PSBT differs")
		}
	})

	t.Run("errors", func(t *testing.T) {
		if _, err := DecodePSBTParts(nil); err == nil {
			t.Fatal("expected error for no parts")
		}
		if _, err := DecodePSBTParts([]string{"ur:bytes/aa"}); err == nil {
			t.Fatal("expected error for non-PSBT UR")
		}
		encoder, err := EncodePSBTMultiPart(raw, 100)
		if err != nil {
			t.Fatal(err)
		}
		first := encoder.NextPart()
		if _, err := DecodePSBTParts([]string{first}); err == nil {
			t.Fatal("expected incomplete UR error")
		}
	})
}

func TestEncoderSegments(t *testing.T) {
	single, err := EncodeMultiPart("bytes", []byte{1, 2, 3}, 100)
	if err != nil {
		t.Fatalf("single encode: %v", err)
	}
	if got := single.Segments(); got != 1 {
		t.Fatalf("single Segments() = %d, want 1", got)
	}

	multi, err := EncodeMultiPart("bytes", make([]byte, 100), 30)
	if err != nil {
		t.Fatalf("multi encode: %v", err)
	}
	if got := multi.Segments(); got < 4 || got > 10 {
		t.Fatalf("multi Segments() = %d, want 4..10", got)
	}
	var nilEncoder *Encoder
	if got := nilEncoder.Segments(); got != 0 {
		t.Fatalf("nil Segments() = %d, want 0", got)
	}
}

func TestDecodePSBTPayload(t *testing.T) {
	raw := make([]byte, 300)
	for i := range raw {
		raw[i] = byte(i * 7)
	}
	encoder, err := EncodePSBTMultiPart(raw, 80)
	if err != nil {
		t.Fatalf("EncodePSBTMultiPart: %v", err)
	}
	decoder := NewDecoder()
	for i := 0; i < 100 && !decoder.Complete(); i++ {
		part := encoder.NextPart()
		if part == "" {
			break
		}
		if err := decoder.Receive(part); err != nil {
			t.Fatalf("Receive: %v", err)
		}
	}
	if !decoder.Complete() {
		t.Fatal("decoder did not complete")
	}
	urType, cborData, err := decoder.Result()
	if err != nil {
		t.Fatalf("Result: %v", err)
	}
	got, err := DecodePSBTPayload(urType, cborData)
	if err != nil {
		t.Fatalf("DecodePSBTPayload: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatal("decoded PSBT payload differs")
	}
	got, err = DecodePSBTPayload("psbt", cborData)
	if err != nil {
		t.Fatalf("legacy psbt type: %v", err)
	}
	if !bytes.Equal(got, raw) {
		t.Fatal("legacy decoded PSBT payload differs")
	}
	if _, err := DecodePSBTPayload("bytes", cborData); err == nil {
		t.Fatal("expected error for non-PSBT UR type")
	}
	if _, err := DecodePSBTPayload("crypto-psbt", []byte{0x01}); err == nil {
		t.Fatal("expected error for non-bytes CBOR payload")
	}
}
