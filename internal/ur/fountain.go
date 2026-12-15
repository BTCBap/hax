package ur

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"math"
	"sort"
)

// Multi-part UR limits. All values come from untrusted input, so every
// decoder dimension is bounded.
const (
	minFragmentLen = 10
	maxSeqLen      = 10000
	maxMixedParts  = 512
	maxMixedBytes  = MaxURPayloadSize
	maxURTypeLen   = 128
)

// degreeChooser samples fragment degrees with harmonic weights (1/k).
type degreeChooser struct {
	sampler *randomSampler
}

// newDegreeChooser builds the degree distribution for messages split into
// seqLen fragments.
func newDegreeChooser(seqLen int) *degreeChooser {
	weights := make([]float64, seqLen)
	for i := range weights {
		weights[i] = 1 / float64(i+1)
	}
	return &degreeChooser{sampler: newRandomSampler(weights)}
}

// choose returns a degree in [1, seqLen].
func (c *degreeChooser) choose(rng *xoshiro256) int {
	return c.sampler.next(rng) + 1
}

// fragmentChooser picks the source fragments mixed into a given part.
type fragmentChooser struct {
	seqLen   int
	checksum uint32
	degrees  *degreeChooser
}

// newFragmentChooser prepares the chooser for a message with the given
// fragment count and CRC32 checksum.
func newFragmentChooser(seqLen int, checksum uint32) *fragmentChooser {
	return &fragmentChooser{
		seqLen:   seqLen,
		checksum: checksum,
		degrees:  newDegreeChooser(seqLen),
	}
}

// choose returns the sorted source fragment indexes for seqNum. Simple parts
// (seqNum <= seqLen) contain their own fragment only. Mixed parts exceed
// seqLen and choose a degree and fragment subset from a seeded PRNG.
func (c *fragmentChooser) choose(seqNum uint32) []int {
	if uint64(seqNum) <= uint64(c.seqLen) { // #nosec G115 -- seqLen bounded by maxSeqLen
		return []int{int(seqNum) - 1}
	}
	var seed [8]byte
	binary.BigEndian.PutUint32(seed[0:4], seqNum)
	binary.BigEndian.PutUint32(seed[4:8], c.checksum)
	rng := newXoshiro256FromBytes(seed[:])
	degree := c.degrees.choose(rng)
	if degree > c.seqLen {
		degree = c.seqLen
	}
	indexes := shuffledIndexes(c.seqLen, rng)
	indexes = indexes[:degree]
	sort.Ints(indexes)
	return indexes
}

// shuffledIndexes returns a permutation of 0..n-1 using repeated selection
// without replacement, matching bc-ur's shuffled() helper. A Fenwick tree
// keeps the selection O(n log n) for large fragment counts.
func shuffledIndexes(n int, rng *xoshiro256) []int {
	if n <= 0 {
		return nil
	}
	tree := make([]int, n+1)
	for i := 1; i <= n; i++ {
		tree[i] += 1
		if j := i + (i & -i); j <= n {
			tree[j] += tree[i]
		}
	}
	out := make([]int, n)
	remaining := n
	for i := range out {
		rank := rng.nextInt(0, remaining-1) + 1 // 1-based order statistic
		idx := fenwickSelect(tree, rank)
		out[i] = idx - 1
		for j := idx; j <= n; j += j & -j {
			tree[j]--
		}
		remaining--
	}
	return out
}

// fenwickSelect returns the smallest 1-based index whose prefix sum is at
// least rank.
func fenwickSelect(tree []int, rank int) int {
	n := len(tree) - 1
	idx := 0
	for bit := highestPowerOfTwo(n); bit > 0; bit >>= 1 {
		next := idx + bit
		if next <= n && tree[next] < rank {
			idx = next
			rank -= tree[next]
		}
	}
	return idx + 1
}

// highestPowerOfTwo returns the largest power of two <= n.
func highestPowerOfTwo(n int) int {
	if n <= 0 {
		return 0
	}
	p := 1
	for p<<1 <= n {
		p <<= 1
	}
	return p
}

// findNominalFragmentLength picks the fragment length bc-ur uses so the
// message splits into the fewest fragments no longer than maxFragmentLen.
func findNominalFragmentLength(messageLen, minFragmentLen, maxFragmentLen int) int {
	if messageLen <= 0 || minFragmentLen <= 0 || maxFragmentLen < minFragmentLen {
		return minFragmentLen
	}
	maxFragmentCount := messageLen / minFragmentLen
	minFragmentCount := (messageLen + maxFragmentLen - 1) / maxFragmentLen
	for fragmentCount := minFragmentCount; fragmentCount <= maxFragmentCount; fragmentCount++ {
		fragmentLen := (messageLen + fragmentCount - 1) / fragmentCount
		if fragmentLen <= maxFragmentLen {
			return fragmentLen
		}
	}
	return minFragmentLen
}

// partitionMessage splits message into equal fragments of fragmentLen,
// zero-padding the last fragment.
func partitionMessage(message []byte, fragmentLen int) [][]byte {
	if fragmentLen <= 0 {
		return nil
	}
	fragmentCount := (len(message) + fragmentLen - 1) / fragmentLen
	fragments := make([][]byte, fragmentCount)
	for i := range fragments {
		fragment := make([]byte, fragmentLen)
		start := i * fragmentLen
		if start < len(message) {
			copy(fragment, message[start:])
		}
		fragments[i] = fragment
	}
	return fragments
}

// joinFragments concatenates fixed-size fragments and trims padding to
// messageLen.
func joinFragments(fragments [][]byte, messageLen int) []byte {
	joined := make([]byte, 0, messageLen)
	for _, fragment := range fragments {
		joined = append(joined, fragment...)
	}
	if len(joined) > messageLen {
		joined = joined[:messageLen]
	}
	return joined
}

// xorInto XORs src into dst. Bytes past len(src) are left unchanged.
func xorInto(dst, src []byte) {
	n := len(dst)
	if len(src) < n {
		n = len(src)
	}
	for i := 0; i < n; i++ {
		dst[i] ^= src[i]
	}
}

// fountainPart is one part of a multi-part UR fountain stream.
type fountainPart struct {
	SeqNum     uint32
	SeqLen     uint32
	MessageLen uint32
	Checksum   uint32
	Data       []byte
}

// cbor encodes the part as array(5)[uint seqNum, uint seqLen, uint messageLen,
// uint checksum, bytes data].
func (p fountainPart) cbor() []byte {
	var buf cborBuf
	buf.writeArrayHeader(5)
	buf.writeUint(uint64(p.SeqNum))
	buf.writeUint(uint64(p.SeqLen))
	buf.writeUint(uint64(p.MessageLen))
	buf.writeUint(uint64(p.Checksum))
	buf.writeBytes(p.Data)
	return buf.data
}

// encodePartCBOR appends a 4-byte CRC32 checksum and encodes as bytewords.
func encodePartCBOR(cborData []byte) string {
	checksum := crc32.ChecksumIEEE(cborData)
	withChecksum := make([]byte, len(cborData)+4)
	copy(withChecksum, cborData)
	binary.BigEndian.PutUint32(withChecksum[len(cborData):], checksum)
	return EncodeMinimal(withChecksum)
}

// decodePartCBOR verifies the trailing CRC32 and parses a fountain part.
func decodePartCBOR(cborData []byte) (fountainPart, error) {
	if len(cborData) < 5 {
		return fountainPart{}, errors.New("UR part is too short")
	}
	major, count, n, err := decodeCBORHead(cborData)
	if err != nil {
		return fountainPart{}, fmt.Errorf("part CBOR: %w", err)
	}
	if major != cborArray || count != 5 {
		return fountainPart{}, errors.New("part CBOR must be a 5-element array")
	}
	pos := n
	readUint := func() (uint64, error) {
		if pos >= len(cborData) {
			return 0, errors.New("part CBOR is truncated")
		}
		major, val, used, err := decodeCBORHead(cborData[pos:])
		if err != nil {
			return 0, fmt.Errorf("part CBOR: %w", err)
		}
		if major != cborUint {
			return 0, errors.New("part CBOR field is not an unsigned integer")
		}
		pos += used
		return val, nil
	}
	seqNum, err := readUint()
	if err != nil {
		return fountainPart{}, err
	}
	seqLen, err := readUint()
	if err != nil {
		return fountainPart{}, err
	}
	messageLen, err := readUint()
	if err != nil {
		return fountainPart{}, err
	}
	checksum, err := readUint()
	if err != nil {
		return fountainPart{}, err
	}
	if pos >= len(cborData) {
		return fountainPart{}, errors.New("part CBOR is truncated")
	}
	major, dataLen, used, err := decodeCBORHead(cborData[pos:])
	if err != nil {
		return fountainPart{}, fmt.Errorf("part CBOR: %w", err)
	}
	if major != cborBytes {
		return fountainPart{}, errors.New("part CBOR data is not a byte string")
	}
	pos += used
	if dataLen > uint64(len(cborData)-pos) { // #nosec G115 -- len(cborData)-pos is non-negative
		return fountainPart{}, errors.New("part CBOR data length exceeds available bytes")
	}
	if messageLen > MaxURPayloadSize || dataLen > MaxURPayloadSize {
		return fountainPart{}, fmt.Errorf("UR part exceeds maximum payload size (%d bytes)", MaxURPayloadSize)
	}
	if seqNum == 0 || seqNum > math.MaxUint32 {
		return fountainPart{}, errors.New("part CBOR sequence number is out of range")
	}
	if seqLen == 0 || seqLen > maxSeqLen {
		return fountainPart{}, fmt.Errorf("part CBOR sequence length is out of range (max %d)", maxSeqLen)
	}
	if messageLen == 0 {
		return fountainPart{}, errors.New("part CBOR message length is zero")
	}
	if checksum > math.MaxUint32 {
		return fountainPart{}, errors.New("part CBOR checksum is out of range")
	}
	data := cborData[pos : pos+int(dataLen)]
	pos += int(dataLen)
	if pos != len(cborData) {
		return fountainPart{}, errors.New("part CBOR has trailing bytes")
	}
	return fountainPart{
		SeqNum:     uint32(seqNum),
		SeqLen:     uint32(seqLen),
		MessageLen: uint32(messageLen),
		Checksum:   uint32(checksum),
		Data:       data,
	}, nil
}

// fountainEncoder produces a rateless sequence of parts from a message.
type fountainEncoder struct {
	seqLen      int
	messageLen  int
	checksum    uint32
	fragmentLen int
	fragments   [][]byte
	seqNum      uint32
	chooser     *fragmentChooser
}

// newFountainEncoder splits message into fragments no longer than
// maxFragmentLen and starts the stream at firstSeqNum.
func newFountainEncoder(message []byte, maxFragmentLen int, firstSeqNum uint32) (*fountainEncoder, error) {
	if len(message) == 0 {
		return nil, errors.New("UR payload is empty")
	}
	if len(message) > MaxURPayloadSize {
		return nil, fmt.Errorf("UR payload is too large (%d bytes)", len(message))
	}
	if maxFragmentLen < minFragmentLen {
		return nil, fmt.Errorf("max fragment length must be at least %d", minFragmentLen)
	}
	if maxFragmentLen > MaxURPayloadSize {
		return nil, fmt.Errorf("max fragment length exceeds %d", MaxURPayloadSize)
	}
	if firstSeqNum == 0 {
		return nil, errors.New("first sequence number must be at least 1")
	}
	fragmentLen := findNominalFragmentLength(len(message), minFragmentLen, maxFragmentLen)
	if fragmentLen <= 0 {
		return nil, errors.New("invalid fragment length")
	}
	seqLen := (len(message) + fragmentLen - 1) / fragmentLen
	if seqLen > maxSeqLen {
		return nil, fmt.Errorf("UR needs %d parts, exceeding the limit of %d", seqLen, maxSeqLen)
	}
	checksum := crc32.ChecksumIEEE(message)
	return &fountainEncoder{
		seqLen:      seqLen,
		messageLen:  len(message),
		checksum:    checksum,
		fragmentLen: fragmentLen,
		fragments:   partitionMessage(message, fragmentLen),
		seqNum:      firstSeqNum,
		chooser:     newFragmentChooser(seqLen, checksum),
	}, nil
}

// nextPart returns the next simple or mixed part and advances the sequence.
func (e *fountainEncoder) nextPart() fountainPart {
	seq := e.seqNum
	data := make([]byte, e.fragmentLen)
	if uint64(seq) <= uint64(e.seqLen) { // #nosec G115 -- seqLen bounded by maxSeqLen
		copy(data, e.fragments[seq-1])
	} else {
		for _, idx := range e.chooser.choose(seq) {
			xorInto(data, e.fragments[idx])
		}
	}
	e.seqNum++
	return fountainPart{
		SeqNum:     seq,
		SeqLen:     uint32(e.seqLen),     // #nosec G115 -- seqLen bounded by maxSeqLen
		MessageLen: uint32(e.messageLen), // #nosec G115 -- messageLen bounded by MaxURPayloadSize
		Checksum:   e.checksum,
		Data:       data,
	}
}

// mixedPart is a queued XOR equation over fragment indexes.
type mixedPart struct {
	indexes []int
	data    []byte
}

// fountainDecoder reconstructs a message from simple and mixed parts.
type fountainDecoder struct {
	initialized bool
	seqLen      int
	messageLen  int
	checksum    uint32
	fragmentLen int
	simple      map[int][]byte
	mixed       []mixedPart
	mixedSeqs   map[uint32]struct{}
	mixedBytes  int
	complete    bool
	result      []byte
	resultErr   error
	chooser     *fragmentChooser
	partsSeen   int
}

// newFountainDecoder returns an empty decoder.
func newFountainDecoder() *fountainDecoder {
	return &fountainDecoder{
		simple:    make(map[int][]byte),
		mixedSeqs: make(map[uint32]struct{}),
	}
}

// partsReceived returns the number of unique parts accepted so far.
func (d *fountainDecoder) partsReceived() int {
	return d.partsSeen
}

// progress returns the fraction of simple fragments recovered.
func (d *fountainDecoder) progress() float64 {
	if d.complete {
		return 1
	}
	if !d.initialized || d.seqLen == 0 {
		return 0
	}
	return float64(len(d.simple)) / float64(d.seqLen)
}

// receivePart feeds one decoded part into the decoder. Header fields must
// agree with the first accepted part.
func (d *fountainDecoder) receivePart(part fountainPart) error {
	if d.complete {
		return nil
	}
	if len(part.Data) == 0 {
		return errors.New("UR part data is empty")
	}
	seqLen := uint64(part.SeqLen)
	messageLen := uint64(part.MessageLen)
	fragmentLen := uint64(len(part.Data))
	// The fragment length must be exactly enough to hold messageLen bytes
	// in seqLen fragments: (seqLen-1)*fragmentLen < messageLen <= seqLen*fragmentLen.
	if fragmentLen > uint64(MaxURPayloadSize) ||
		messageLen > seqLen*fragmentLen ||
		messageLen <= (seqLen-1)*fragmentLen {
		return errors.New("UR part fragment length is inconsistent with header")
	}

	if !d.initialized {
		d.initialized = true
		d.seqLen = int(part.SeqLen)
		d.messageLen = int(part.MessageLen)
		d.checksum = part.Checksum
		d.fragmentLen = len(part.Data)
		d.chooser = newFragmentChooser(int(part.SeqLen), part.Checksum)
	} else if int(part.SeqLen) != d.seqLen || int(part.MessageLen) != d.messageLen ||
		part.Checksum != d.checksum || len(part.Data) != d.fragmentLen {
		return errors.New("UR part header does not match earlier parts")
	}

	if uint64(part.SeqNum) <= uint64(d.seqLen) { // #nosec G115 -- seqNum > 0 checked by parser
		added, err := d.addSimple(int(part.SeqNum)-1, part.Data)
		if err != nil {
			return err
		}
		if added {
			d.partsSeen++
			if err := d.reduceMixed(); err != nil {
				return err
			}
			return d.checkComplete()
		}
		return nil
	}

	// Mixed part (seqNum > seqLen).
	if _, seen := d.mixedSeqs[part.SeqNum]; seen {
		return nil
	}
	indexes := d.chooser.choose(part.SeqNum)
	data := append([]byte(nil), part.Data...)
	indexes, data, err := d.reduce(indexes, data)
	if err != nil {
		return err
	}
	if len(indexes) == 0 {
		d.mixedSeqs[part.SeqNum] = struct{}{}
		d.partsSeen++
		return nil
	}
	if len(indexes) == 1 {
		d.mixedSeqs[part.SeqNum] = struct{}{}
		added, err := d.addSimple(indexes[0], data)
		if err != nil {
			return err
		}
		if added {
			d.partsSeen++
			if err := d.reduceMixed(); err != nil {
				return err
			}
			return d.checkComplete()
		}
		return nil
	}
	if len(d.mixed) >= maxMixedParts || d.mixedBytes+len(data) > maxMixedBytes {
		return nil
	}
	d.mixedSeqs[part.SeqNum] = struct{}{}
	d.mixed = append(d.mixed, mixedPart{indexes: indexes, data: data})
	d.mixedBytes += len(data)
	d.partsSeen++
	return nil
}

// addSimple records a known fragment and reports whether it was new. It
// rejects duplicates whose contents conflict with the known fragment.
func (d *fountainDecoder) addSimple(index int, data []byte) (bool, error) {
	if index < 0 || index >= d.seqLen {
		return false, errors.New("UR fragment index is out of range")
	}
	if len(data) != d.fragmentLen {
		return false, errors.New("UR fragment length does not match earlier parts")
	}
	if existing, ok := d.simple[index]; ok {
		if !bytes.Equal(existing, data) {
			return false, fmt.Errorf("UR fragment %d conflicts with an earlier part", index)
		}
		return false, nil
	}
	d.simple[index] = append([]byte(nil), data...)
	return true, nil
}

// reduce subtracts known simple fragments from a mixed equation. It returns
// the remaining indexes and the XOR of the remaining data.
func (d *fountainDecoder) reduce(indexes []int, data []byte) ([]int, []byte, error) {
	remaining := indexes[:0]
	for _, idx := range indexes {
		if fragment, ok := d.simple[idx]; ok {
			xorInto(data, fragment)
			continue
		}
		remaining = append(remaining, idx)
	}
	if len(remaining) == 0 {
		for _, b := range data {
			if b != 0 {
				return nil, nil, errors.New("UR mixed part contradicts known fragments")
			}
		}
	}
	return remaining, data, nil
}

// reduceMixed repeatedly applies newly known simple fragments to queued
// mixed parts until no further simple fragment is recovered.
func (d *fountainDecoder) reduceMixed() error {
	for {
		added := false
		kept := d.mixed[:0]
		for _, mp := range d.mixed {
			indexes, data, err := d.reduce(mp.indexes, mp.data)
			if err != nil {
				return err
			}
			switch len(indexes) {
			case 0:
				d.mixedBytes -= len(mp.data)
				continue
			case 1:
				d.mixedBytes -= len(mp.data)
				wasAdded, err := d.addSimple(indexes[0], data)
				if err != nil {
					return err
				}
				if wasAdded {
					added = true
				}
				continue
			}
			mp.indexes = indexes
			mp.data = data
			kept = append(kept, mp)
		}
		d.mixed = kept
		if !added {
			return nil
		}
	}
}

// checkComplete joins the message once every fragment is known and verifies
// its length and CRC32 checksum.
func (d *fountainDecoder) checkComplete() error {
	if d.complete || len(d.simple) != d.seqLen {
		return nil
	}
	fragments := make([][]byte, d.seqLen)
	for i := range fragments {
		fragment, ok := d.simple[i]
		if !ok {
			return nil
		}
		fragments[i] = fragment
	}
	message := joinFragments(fragments, d.messageLen)
	if len(message) != d.messageLen {
		d.resultErr = errors.New("reconstructed UR is shorter than its header message length")
		d.complete = true
		return d.resultErr
	}
	if actual := crc32.ChecksumIEEE(message); actual != d.checksum {
		d.resultErr = fmt.Errorf("UR checksum mismatch: expected %08x, got %08x", d.checksum, actual)
		d.complete = true
		return d.resultErr
	}
	d.result = message
	d.complete = true
	return nil
}
