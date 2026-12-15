package ur

import (
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"strconv"
	"strings"
)

// Encoder produces a stream of UR strings for a CBOR payload. Payloads that
// fit in one fragment are emitted as a single-part UR; larger payloads are
// split into fixed-rate fragments followed by rateless mixed parts.
type Encoder struct {
	urType   string
	single   string
	fountain *fountainEncoder
}

// validateURType checks the lowercase alphanumeric/hyphen type used in UR
// strings.
func validateURType(urType string) error {
	if urType == "" || len(urType) > maxURTypeLen {
		return errors.New("invalid UR type")
	}
	for i := 0; i < len(urType); i++ {
		c := urType[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-' {
			continue
		}
		return errors.New("invalid UR type")
	}
	return nil
}

// EncodeMultiPart creates an Encoder for cborData with the given UR type.
// When cborData fits within maxFragmentLen it produces the single-part form
// "ur:<type>/<payload>"; otherwise parts are fountain-coded with fragments no
// longer than maxFragmentLen (minimum 10) bytes.
func EncodeMultiPart(urType string, cborData []byte, maxFragmentLen int) (*Encoder, error) {
	if err := validateURType(urType); err != nil {
		return nil, err
	}
	if len(cborData) == 0 {
		return nil, errors.New("UR payload is empty")
	}
	if len(cborData) > MaxURPayloadSize {
		return nil, fmt.Errorf("UR payload is too large (%d bytes)", len(cborData))
	}
	if maxFragmentLen < minFragmentLen {
		return nil, fmt.Errorf("max fragment length must be at least %d", minFragmentLen)
	}
	if len(cborData) <= maxFragmentLen {
		checksum := crc32.ChecksumIEEE(cborData)
		withChecksum := make([]byte, len(cborData)+4)
		copy(withChecksum, cborData)
		binary.BigEndian.PutUint32(withChecksum[len(cborData):], checksum)
		return &Encoder{
			urType: urType,
			single: fmt.Sprintf("ur:%s/%s", urType, EncodeMinimal(withChecksum)),
		}, nil
	}
	fountain, err := newFountainEncoder(cborData, maxFragmentLen, 1)
	if err != nil {
		return nil, err
	}
	return &Encoder{urType: urType, fountain: fountain}, nil
}

// Segments returns the number of pure fragments needed for the payload. It is
// 1 for single-part URs. The first Segments calls to NextPart emit those pure
// fragments; later calls emit mixed fountain parts.
func (e *Encoder) Segments() int {
	if e == nil {
		return 0
	}
	if e.single != "" {
		return 1
	}
	if e.fountain == nil {
		return 0
	}
	return e.fountain.seqLen
}

// NextPart returns the next lowercase UR part. Callers that display parts in
// QR codes may uppercase the result.
func (e *Encoder) NextPart() string {
	if e == nil {
		return ""
	}
	if e.single != "" {
		return e.single
	}
	if e.fountain == nil {
		return ""
	}
	part := e.fountain.nextPart()
	return fmt.Sprintf("ur:%s/%d-%d/%s", e.urType, part.SeqNum, part.SeqLen, encodePartCBOR(part.cbor()))
}

// Decoder reassembles a UR payload from single-part or multi-part UR strings.
// It is not safe for concurrent use.
type Decoder struct {
	urType   string
	single   bool
	cbor     []byte
	fountain *fountainDecoder
}

// NewDecoder returns an empty UR decoder.
func NewDecoder() *Decoder {
	return &Decoder{}
}

// decodePartBody verifies the CRC32 appended to a multi-part UR body and
// returns the raw part CBOR.
func decodePartBody(body string) ([]byte, error) {
	raw, err := DecodeMinimal(body)
	if err != nil {
		return nil, fmt.Errorf("bytewords decode: %w", err)
	}
	if len(raw) < 5 {
		return nil, errors.New("UR part is too short")
	}
	payload := raw[:len(raw)-4]
	expected := binary.BigEndian.Uint32(raw[len(raw)-4:])
	if actual := crc32.ChecksumIEEE(payload); actual != expected {
		return nil, fmt.Errorf("UR part CRC32 mismatch: expected %08x, got %08x", expected, actual)
	}
	return payload, nil
}

// parseSeqNumSeqLen parses the "<seqNum>-<seqLen>" path segment.
func parseSeqNumSeqLen(segment string) (uint32, uint32, error) {
	left, right, ok := strings.Cut(segment, "-")
	if !ok || left == "" || right == "" || strings.Contains(right, "-") {
		return 0, 0, errors.New("invalid UR part sequence header")
	}
	seqNum, err := strconv.ParseUint(left, 10, 32)
	if err != nil || seqNum == 0 {
		return 0, 0, errors.New("invalid UR part sequence number")
	}
	seqLen, err := strconv.ParseUint(right, 10, 32)
	if err != nil || seqLen == 0 || seqLen > maxSeqLen {
		return 0, 0, fmt.Errorf("invalid UR part sequence length (max %d)", maxSeqLen)
	}
	return uint32(seqNum), uint32(seqLen), nil
}

// Receive feeds one UR part into the decoder. Single-part strings complete
// the decode immediately. Multi-part strings are reassembled as they arrive;
// all parts must share the same UR type and header.
func (d *Decoder) Receive(part string) error {
	if d == nil {
		return errors.New("nil UR decoder")
	}
	if d.Complete() {
		return nil
	}
	trimmed := strings.ToLower(strings.TrimSpace(part))
	if !strings.HasPrefix(trimmed, "ur:") {
		return errors.New("not a UR string")
	}
	segments := strings.Split(trimmed[3:], "/")
	if len(segments) < 2 || len(segments) > 3 {
		return errors.New("invalid UR string")
	}
	urType := segments[0]
	if err := validateURType(urType); err != nil {
		return err
	}

	if len(segments) == 2 {
		if d.fountain != nil {
			return errors.New("received single-part UR after multi-part UR parts")
		}
		body := segments[1]
		if body == "" {
			return errors.New("UR payload is empty")
		}
		cborData, err := DecodeSinglePart(body)
		if err != nil {
			return fmt.Errorf("UR decode: %w", err)
		}
		d.urType = urType
		d.cbor = cborData
		d.single = true
		return nil
	}

	if d.single {
		return errors.New("received multi-part UR after a single-part UR")
	}
	if d.urType != "" && d.urType != urType {
		return fmt.Errorf("UR type %q does not match earlier parts", urType)
	}
	seqNum, seqLen, err := parseSeqNumSeqLen(segments[1])
	if err != nil {
		return err
	}
	cborData, err := decodePartBody(segments[2])
	if err != nil {
		return err
	}
	decodedPart, err := decodePartCBOR(cborData)
	if err != nil {
		return err
	}
	if decodedPart.SeqNum != seqNum || decodedPart.SeqLen != seqLen {
		return errors.New("UR part path does not match its CBOR header")
	}
	if d.fountain == nil {
		d.fountain = newFountainDecoder()
	}
	if d.urType == "" {
		d.urType = urType
	}
	return d.fountain.receivePart(decodedPart)
}

// PartsReceived returns the number of unique parts accepted by the decoder.
func (d *Decoder) PartsReceived() int {
	if d == nil {
		return 0
	}
	if d.single {
		return 1
	}
	if d.fountain != nil {
		return d.fountain.partsReceived()
	}
	return 0
}

// Progress returns the fraction of the message recovered, from 0 to 1.
func (d *Decoder) Progress() float64 {
	if d == nil {
		return 0
	}
	if d.single {
		return 1
	}
	if d.fountain != nil {
		return d.fountain.progress()
	}
	return 0
}

// Complete reports whether the message has been fully received.
func (d *Decoder) Complete() bool {
	if d == nil {
		return false
	}
	if d.single {
		return true
	}
	return d.fountain != nil && d.fountain.complete
}

// Result returns the UR type and CBOR payload. It returns an error until the
// decoder is complete or when payload verification fails.
func (d *Decoder) Result() (string, []byte, error) {
	if d == nil {
		return "", nil, errors.New("nil UR decoder")
	}
	if d.single {
		return d.urType, append([]byte(nil), d.cbor...), nil
	}
	if d.fountain == nil || !d.fountain.complete {
		return "", nil, errors.New("UR is not complete")
	}
	if d.fountain.resultErr != nil {
		return "", nil, d.fountain.resultErr
	}
	return d.urType, append([]byte(nil), d.fountain.result...), nil
}

// DecodePSBTParts decodes PSBT bytes from one or more UR parts. A single
// single-part ur:crypto-psbt or ur:psbt string is handled by
// DecodePSBTFromUR, preserving its behavior; multiple parts are reassembled
// with a Decoder.
func DecodePSBTParts(parts []string) ([]byte, error) {
	if len(parts) == 0 {
		return nil, errors.New("no UR parts provided")
	}
	if len(parts) == 1 && !looksLikeMultipartUR(parts[0]) {
		return DecodePSBTFromUR(parts[0])
	}
	decoder := NewDecoder()
	for _, part := range parts {
		if err := decoder.Receive(part); err != nil {
			return nil, fmt.Errorf("UR decode: %w", err)
		}
	}
	urType, cborData, err := decoder.Result()
	if err != nil {
		return nil, fmt.Errorf("UR decode: %w", err)
	}
	return DecodePSBTPayload(urType, cborData)
}

// DecodePSBTPayload extracts raw PSBT bytes from a completed UR result whose
// type is crypto-psbt or psbt and whose CBOR payload is a byte string.
func DecodePSBTPayload(urType string, cborData []byte) ([]byte, error) {
	if urType != "crypto-psbt" && urType != "psbt" {
		return nil, fmt.Errorf("UR type %q is not a PSBT", urType)
	}
	psbtBytes, err := decodeCBORByteString(cborData)
	if err != nil {
		return nil, fmt.Errorf("CBOR decode: %w", err)
	}
	return psbtBytes, nil
}

// looksLikeMultipartUR reports whether text is a multi-part UR string with a
// "<seqNum>-<seqLen>" path segment.
func looksLikeMultipartUR(text string) bool {
	trimmed := strings.ToLower(strings.TrimSpace(text))
	if !strings.HasPrefix(trimmed, "ur:") {
		return false
	}
	segments := strings.Split(trimmed[3:], "/")
	return len(segments) == 3 && strings.Contains(segments[1], "-")
}
