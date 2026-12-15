package wallet

import (
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
)

const (
	maxDescriptorBytes  = 8 * 1024
	maxDescriptorDepth  = 3
	maxDescriptorKeys   = 20
	maxKeyPathSteps     = 16
	hardenedIndexOffset = uint32(1) << 31
	rawIndexMask        = hardenedIndexOffset - 1
)

// DescriptorParseError reports a syntax or validation error at a byte offset
// in the input descriptor.
type DescriptorParseError struct {
	Pos int
	Msg string
}

// Error implements error.
func (e *DescriptorParseError) Error() string {
	return fmt.Sprintf("at position %d: %s", e.Pos, e.Msg)
}

// Descriptor is a parsed output descriptor. String returns the canonical
// descriptor body without a checksum; Checksum holds the verified input
// checksum when one was present.
type Descriptor struct {
	Top      Node
	Checksum string
}

// Node is one output descriptor script expression.
type Node interface {
	isDescriptorNode()
	String() string
}

// PKHNode is pkh(KEY).
type PKHNode struct {
	Key Key
}

// WPKHNode is wpkh(KEY).
type WPKHNode struct {
	Key Key
}

// SHWPKHNode is sh(wpkh(KEY)).
type SHWPKHNode struct {
	Key Key
}

// TRNode is a key-path-only tr(KEY). Taproot script trees are not supported.
type TRNode struct {
	Key Key
}

// WSHMultiNode is wsh(multi(...)) or wsh(sortedmulti(...)).
type WSHMultiNode struct {
	Threshold int
	Sorted    bool
	Keys      []Key
}

// ShWSHMultiNode is sh(wsh(multi(...))) or sh(wsh(sortedmulti(...))).
type ShWSHMultiNode struct {
	Threshold int
	Sorted    bool
	Keys      []Key
}

// ShMultiNode is sh(multi(...)) or sh(sortedmulti(...)).
type ShMultiNode struct {
	Threshold int
	Sorted    bool
	Keys      []Key
}

type multiNode struct {
	Threshold int
	Sorted    bool
	Keys      []Key
}

func (*PKHNode) isDescriptorNode()        {}
func (*WPKHNode) isDescriptorNode()       {}
func (*SHWPKHNode) isDescriptorNode()     {}
func (*TRNode) isDescriptorNode()         {}
func (*WSHMultiNode) isDescriptorNode()   {}
func (*ShWSHMultiNode) isDescriptorNode() {}
func (*ShMultiNode) isDescriptorNode()    {}
func (*multiNode) isDescriptorNode()      {}

func (n *PKHNode) String() string    { return "pkh(" + n.Key.String() + ")" }
func (n *WPKHNode) String() string   { return "wpkh(" + n.Key.String() + ")" }
func (n *SHWPKHNode) String() string { return "sh(wpkh(" + n.Key.String() + "))" }
func (n *TRNode) String() string     { return "tr(" + n.Key.String() + ")" }

func (n *WSHMultiNode) String() string {
	return "wsh(" + multiNodeString(n.Threshold, n.Sorted, n.Keys) + ")"
}

func (n *ShWSHMultiNode) String() string {
	return "sh(wsh(" + multiNodeString(n.Threshold, n.Sorted, n.Keys) + "))"
}

func (n *ShMultiNode) String() string {
	return "sh(" + multiNodeString(n.Threshold, n.Sorted, n.Keys) + ")"
}

func (n *multiNode) String() string {
	return multiNodeString(n.Threshold, n.Sorted, n.Keys)
}

func multiNodeString(threshold int, sorted bool, keys []Key) string {
	name := "multi"
	if sorted {
		name = "sortedmulti"
	}
	var b strings.Builder
	b.WriteString(name)
	b.WriteByte('(')
	b.WriteString(strconv.Itoa(threshold))
	for _, key := range keys {
		b.WriteByte(',')
		b.WriteString(key.String())
	}
	b.WriteByte(')')
	return b.String()
}

// KeyOrigin is a BIP32 key origin: a master fingerprint and a fixed hardened
// derivation path.
type KeyOrigin struct {
	Fingerprint [4]byte
	// Path entries are BIP32 encoded indices; the top bit marks hardened steps.
	Path []uint32
}

// String formats the key origin in the canonical [fingerprint/path] form with
// apostrophe hardened markers.
func (o *KeyOrigin) String() string {
	if o == nil {
		return ""
	}
	var b strings.Builder
	b.WriteByte('[')
	b.WriteString(hex.EncodeToString(o.Fingerprint[:]))
	for _, step := range o.Path {
		b.WriteByte('/')
		b.WriteString(formatIndex(step))
	}
	b.WriteByte(']')
	return b.String()
}

// PathStepKind identifies the kind of derivation step after an extended key.
type PathStepKind uint8

const (
	// PathStepFixed is a fixed child index, with the hardened bit in Index.
	PathStepFixed PathStepKind = iota
	// PathStepMultipath is a BIP389 multipath expression such as <0;1>.
	PathStepMultipath
	// PathStepWildcard is the final * or *' wildcard.
	PathStepWildcard
)

// PathStep is one derivation step after an extended key.
type PathStep struct {
	Kind PathStepKind
	// Index is the BIP32 encoded child index for PathStepFixed.
	Index uint32
	// Alternatives holds BIP32 encoded child indices for PathStepMultipath.
	Alternatives []uint32
	// Hardened is set when a PathStepWildcard uses *'.
	Hardened bool
}

// Key is a key expression: optional key origin, extended key, and derivation
// path steps.
type Key struct {
	Origin *KeyOrigin
	// Extended is the base58 extended key exactly as written in the descriptor.
	Extended string
	// Network is the extended key network ("mainnet" or "testnet").
	Network string
	// Path holds the derivation steps after Extended.
	Path []PathStep
}

// String formats the key expression canonically with apostrophe hardened
// markers.
func (k Key) String() string {
	var b strings.Builder
	if k.Origin != nil {
		b.WriteString(k.Origin.String())
	}
	b.WriteString(k.Extended)
	for _, step := range k.Path {
		b.WriteByte('/')
		switch step.Kind {
		case PathStepFixed:
			b.WriteString(formatIndex(step.Index))
		case PathStepMultipath:
			b.WriteByte('<')
			for i, alt := range step.Alternatives {
				if i > 0 {
					b.WriteByte(';')
				}
				b.WriteString(formatIndex(alt))
			}
			b.WriteByte('>')
		case PathStepWildcard:
			b.WriteByte('*')
			if step.Hardened {
				b.WriteByte('\'')
			}
		}
	}
	return b.String()
}

func formatIndex(index uint32) string {
	value := index & rawIndexMask
	if index&hardenedIndexOffset != 0 {
		return strconv.FormatUint(uint64(value), 10) + "'"
	}
	return strconv.FormatUint(uint64(value), 10)
}

// String returns the canonical descriptor body without a checksum.
func (d Descriptor) String() string {
	if d.Top == nil {
		return ""
	}
	return d.Top.String()
}

// WithChecksum returns the canonical descriptor body followed by its BIP380
// descriptor checksum.
func (d Descriptor) WithChecksum() string {
	body := d.String()
	if body == "" {
		return ""
	}
	checksum := DescriptorChecksum(body)
	if checksum == "" {
		return body
	}
	return body + "#" + checksum
}

// ParseDescriptorAST parses an output descriptor into its typed AST. A
// trailing checksum is verified when present; descriptors without one are
// accepted. Errors include a zero-based byte offset.
func ParseDescriptorAST(input string) (*Descriptor, error) {
	if len(input) > maxDescriptorBytes {
		return nil, &DescriptorParseError{
			Pos: maxDescriptorBytes,
			Msg: fmt.Sprintf("descriptor exceeds maximum length of %d bytes", maxDescriptorBytes),
		}
	}
	if input == "" {
		return nil, &DescriptorParseError{Pos: 0, Msg: "empty descriptor"}
	}

	body := input
	checksum := ""
	if idx := strings.LastIndexByte(input, '#'); idx >= 0 {
		checksum = input[idx+1:]
		body = input[:idx]
		if checksum == "" {
			return nil, &DescriptorParseError{Pos: idx, Msg: "descriptor checksum is empty"}
		}
		expected := DescriptorChecksum(body)
		if expected != checksum {
			return nil, &DescriptorParseError{
				Pos: idx,
				Msg: fmt.Sprintf("descriptor checksum mismatch: expected %s, got %s", expected, checksum),
			}
		}
	}

	p := &descriptorParser{src: body}
	top, err := p.parseNode(1)
	if err != nil {
		return nil, err
	}
	if p.pos != len(p.src) {
		return nil, p.errf(p.pos, "unexpected trailing input")
	}
	return &Descriptor{Top: top, Checksum: checksum}, nil
}

type descriptorParser struct {
	src string
	pos int
}

func (p *descriptorParser) errf(pos int, format string, args ...any) error {
	return &DescriptorParseError{Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

func (p *descriptorParser) peek() byte {
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *descriptorParser) consume(ch byte) bool {
	if p.peek() != ch {
		return false
	}
	p.pos++
	return true
}

func (p *descriptorParser) expect(ch byte) error {
	if p.peek() != ch {
		if ch == ')' {
			return p.errf(p.pos, "expected ')'")
		}
		return p.errf(p.pos, "expected %q", ch)
	}
	p.pos++
	return nil
}

func (p *descriptorParser) parseNode(depth int) (Node, error) {
	if depth > maxDescriptorDepth {
		return nil, p.errf(p.pos, "maximum descriptor nesting depth of %d exceeded", maxDescriptorDepth)
	}
	start := p.pos
	name := p.readIdent()
	if name == "" {
		return nil, p.errf(start, "expected descriptor function")
	}
	if p.peek() != '(' {
		return nil, p.errf(p.pos, "expected '(' after %s", name)
	}
	p.pos++

	switch name {
	case "pkh", "wpkh", "tr":
		key, _, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		if name == "tr" && p.peek() == ',' {
			return nil, p.errf(p.pos, "taproot script trees are not supported")
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		if name == "pkh" {
			return &PKHNode{Key: key}, nil
		}
		if name == "wpkh" {
			return &WPKHNode{Key: key}, nil
		}
		return &TRNode{Key: key}, nil

	case "sh":
		innerStart := p.pos
		inner, err := p.parseNode(depth + 1)
		if err != nil {
			return nil, err
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		switch n := inner.(type) {
		case *WPKHNode:
			return &SHWPKHNode{Key: n.Key}, nil
		case *WSHMultiNode:
			return &ShWSHMultiNode{Threshold: n.Threshold, Sorted: n.Sorted, Keys: n.Keys}, nil
		case *multiNode:
			return &ShMultiNode{Threshold: n.Threshold, Sorted: n.Sorted, Keys: n.Keys}, nil
		default:
			return nil, p.errf(innerStart, "unsupported descriptor inside sh()")
		}

	case "wsh":
		innerStart := p.pos
		inner, err := p.parseNode(depth + 1)
		if err != nil {
			return nil, err
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		n, ok := inner.(*multiNode)
		if !ok {
			return nil, p.errf(innerStart, "wsh() only supports multi or sortedmulti")
		}
		return &WSHMultiNode{Threshold: n.Threshold, Sorted: n.Sorted, Keys: n.Keys}, nil

	case "multi", "sortedmulti":
		if depth == 1 {
			return nil, p.errf(start, "%s() must be wrapped in sh() or wsh()", name)
		}
		multi, err := p.parseMulti(name == "sortedmulti")
		if err != nil {
			return nil, err
		}
		if err := p.expect(')'); err != nil {
			return nil, err
		}
		return multi, nil

	default:
		return nil, p.errf(start, "unsupported descriptor function %q", name)
	}
}

func (p *descriptorParser) parseMulti(sorted bool) (*multiNode, error) {
	thresholdPos := p.pos
	threshold, err := p.parseThreshold()
	if err != nil {
		return nil, err
	}
	if threshold < 1 {
		return nil, p.errf(thresholdPos, "threshold must be at least 1")
	}
	if !p.consume(',') {
		return nil, p.errf(p.pos, "expected ',' after threshold")
	}

	keys := make([]Key, 0, 3)
	positions := make([]int, 0, 3)
	for {
		if len(keys) >= maxDescriptorKeys {
			return nil, p.errf(p.pos, "too many keys: maximum %d", maxDescriptorKeys)
		}
		key, keyPos, err := p.parseKey()
		if err != nil {
			return nil, err
		}
		keys = append(keys, key)
		positions = append(positions, keyPos)
		if !p.consume(',') {
			break
		}
	}
	if len(keys) == 0 {
		return nil, p.errf(p.pos, "multisig requires at least one key")
	}
	if threshold > len(keys) {
		return nil, p.errf(thresholdPos, "threshold %d exceeds key count %d", threshold, len(keys))
	}
	for i := 1; i < len(keys); i++ {
		if keys[i].Network != keys[0].Network {
			return nil, p.errf(positions[i], "key network mismatch: %s key in %s descriptor",
				keys[i].Network, keys[0].Network)
		}
	}
	if err := validateMultipathKeys(keys, positions); err != nil {
		return nil, err
	}
	return &multiNode{Threshold: threshold, Sorted: sorted, Keys: keys}, nil
}

func (p *descriptorParser) parseThreshold() (int, error) {
	start := p.pos
	if !isDigit(p.peek()) {
		return 0, p.errf(start, "expected multisig threshold")
	}
	value := 0
	for isDigit(p.peek()) {
		digit := int(p.peek() - '0')
		if value > (maxDescriptorKeys-digit)/10 {
			return 0, p.errf(start, "multisig threshold out of range")
		}
		value = value*10 + digit
		p.pos++
	}
	return value, nil
}

func validateMultipathKeys(keys []Key, positions []int) error {
	if len(keys) == 0 || !keyHasMultipath(keys[0]) {
		hasMultipath := false
		for _, key := range keys[1:] {
			if keyHasMultipath(key) {
				hasMultipath = true
				break
			}
		}
		if !hasMultipath {
			return nil
		}
	}
	reference := keys[0]
	for i := 1; i < len(keys); i++ {
		key := keys[i]
		if len(key.Path) != len(reference.Path) {
			return &DescriptorParseError{
				Pos: positions[i],
				Msg: "all keys in a multipath descriptor must have the same derivation path length",
			}
		}
		for j := range key.Path {
			a := reference.Path[j]
			b := key.Path[j]
			if a.Kind != b.Kind {
				return &DescriptorParseError{
					Pos: positions[i],
					Msg: "all keys in a multipath descriptor must have the same path structure",
				}
			}
			if a.Kind == PathStepMultipath && len(a.Alternatives) != len(b.Alternatives) {
				return &DescriptorParseError{
					Pos: positions[i],
					Msg: fmt.Sprintf("multipath length mismatch: expected %d alternatives, got %d",
						len(a.Alternatives), len(b.Alternatives)),
				}
			}
		}
	}
	return nil
}

func keyHasMultipath(key Key) bool {
	for _, step := range key.Path {
		if step.Kind == PathStepMultipath {
			return true
		}
	}
	return false
}

func (p *descriptorParser) parseKey() (Key, int, error) {
	start := p.pos
	var key Key
	if p.peek() == '[' {
		origin, err := p.parseKeyOrigin()
		if err != nil {
			return Key{}, start, err
		}
		key.Origin = origin
	}

	extStart := p.pos
	extended := p.readBase58()
	if extended == "" {
		return Key{}, start, p.errf(extStart, "expected extended key")
	}
	if !isKeyTerminator(p.peek()) {
		ch := p.peek()
		if ch == 0 {
			return Key{}, start, p.errf(p.pos, "unexpected end of key")
		}
		return Key{}, start, p.errf(p.pos, "unexpected character %q in key", string(ch))
	}
	xkey, err := hdkeychain.NewKeyFromString(extended)
	if err != nil {
		return Key{}, start, p.errf(extStart, "invalid extended key: %v", err)
	}
	network, ok := descriptorKeyNetwork(xkey)
	if !ok {
		return Key{}, start, p.errf(extStart, "unsupported extended key version")
	}
	key.Extended = extended
	key.Network = network

	for p.peek() == '/' {
		p.pos++
		step, err := p.parsePathStep()
		if err != nil {
			return Key{}, start, err
		}
		if step.Kind == PathStepWildcard {
			key.Path = append(key.Path, step)
			if p.peek() == '/' {
				return Key{}, start, p.errf(p.pos, "wildcard must be the final derivation step")
			}
			if !isKeyTerminator(p.peek()) {
				ch := p.peek()
				if ch == 0 {
					return Key{}, start, p.errf(p.pos, "unexpected end of key after wildcard")
				}
				return Key{}, start, p.errf(p.pos, "unexpected character %q after wildcard", string(ch))
			}
			break
		}
		key.Path = append(key.Path, step)
	}
	if !isKeyTerminator(p.peek()) {
		ch := p.peek()
		if ch == 0 {
			return Key{}, start, p.errf(p.pos, "unexpected end of key")
		}
		return Key{}, start, p.errf(p.pos, "unexpected character %q in key path", string(ch))
	}
	totalSteps := len(key.Path)
	if key.Origin != nil {
		totalSteps += len(key.Origin.Path)
	}
	if totalSteps > maxKeyPathSteps {
		return Key{}, start, p.errf(start, "key derivation path exceeds maximum length of %d", maxKeyPathSteps)
	}
	return key, start, nil
}

func (p *descriptorParser) parseKeyOrigin() (*KeyOrigin, error) {
	start := p.pos
	p.pos++ // '['
	fpStart := p.pos
	if p.pos+8 > len(p.src) {
		return nil, p.errf(fpStart, "key origin fingerprint must be 8 hex characters")
	}
	for i := 0; i < 8; i++ {
		if !isHexDigit(p.src[fpStart+i]) {
			return nil, p.errf(fpStart, "key origin fingerprint must be 8 hex characters")
		}
	}
	var fingerprint [4]byte
	if _, err := hex.Decode(fingerprint[:], []byte(p.src[fpStart:fpStart+8])); err != nil {
		return nil, p.errf(fpStart, "key origin fingerprint must be 8 hex characters")
	}
	p.pos += 8
	if p.pos < len(p.src) && isHexDigit(p.src[p.pos]) {
		return nil, p.errf(fpStart, "key origin fingerprint must be 8 hex characters")
	}

	origin := &KeyOrigin{Fingerprint: fingerprint}
	for p.peek() == '/' {
		p.pos++
		if !isDigit(p.peek()) {
			if p.peek() == '<' {
				return nil, p.errf(p.pos, "multipath is not allowed in a key origin")
			}
			if p.peek() == '*' {
				return nil, p.errf(p.pos, "wildcard is not allowed in a key origin")
			}
			return nil, p.errf(p.pos, "expected derivation index")
		}
		index, err := p.parseIndex()
		if err != nil {
			return nil, err
		}
		origin.Path = append(origin.Path, index)
		if len(origin.Path) > maxKeyPathSteps {
			return nil, p.errf(start, "key derivation path exceeds maximum length of %d", maxKeyPathSteps)
		}
	}
	if !p.consume(']') {
		return nil, p.errf(p.pos, "expected ']'")
	}
	return origin, nil
}

func (p *descriptorParser) parsePathStep() (PathStep, error) {
	if p.pos >= len(p.src) {
		return PathStep{}, p.errf(p.pos, "expected derivation step")
	}
	switch p.peek() {
	case '*':
		p.pos++
		hardened, err := p.parseHardenedMarker()
		if err != nil {
			return PathStep{}, err
		}
		return PathStep{Kind: PathStepWildcard, Hardened: hardened}, nil
	case '<':
		p.pos++
		alternatives := make([]uint32, 0, 2)
		for {
			if !isDigit(p.peek()) {
				return PathStep{}, p.errf(p.pos, "expected multipath index")
			}
			index, err := p.parseIndex()
			if err != nil {
				return PathStep{}, err
			}
			alternatives = append(alternatives, index)
			if p.consume(';') {
				continue
			}
			break
		}
		if !p.consume('>') {
			return PathStep{}, p.errf(p.pos, "expected '>' to close multipath expression")
		}
		return PathStep{Kind: PathStepMultipath, Alternatives: alternatives}, nil
	default:
		if !isDigit(p.peek()) {
			return PathStep{}, p.errf(p.pos, "expected derivation index")
		}
		index, err := p.parseIndex()
		if err != nil {
			return PathStep{}, err
		}
		return PathStep{Kind: PathStepFixed, Index: index}, nil
	}
}

func (p *descriptorParser) parseIndex() (uint32, error) {
	start := p.pos
	value := uint64(0)
	for isDigit(p.peek()) {
		digit := uint64(p.peek() - '0')
		if value > (uint64(rawIndexMask)-digit)/10 {
			return 0, p.errf(start, "derivation index out of range: must be less than 2^31")
		}
		value = value*10 + digit
		p.pos++
	}
	if p.pos == start {
		return 0, p.errf(start, "expected derivation index")
	}
	hardened, err := p.parseHardenedMarker()
	if err != nil {
		return 0, err
	}
	index := uint32(value)
	if hardened {
		index |= hardenedIndexOffset
	}
	return index, nil
}

func (p *descriptorParser) parseHardenedMarker() (bool, error) {
	if p.pos >= len(p.src) {
		return false, nil
	}
	switch p.src[p.pos] {
	case '\'', 'h', 'H':
		p.pos++
		return true, nil
	default:
		return false, nil
	}
}

func (p *descriptorParser) readIdent() string {
	start := p.pos
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch < 'a' || ch > 'z' {
			break
		}
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *descriptorParser) readBase58() string {
	start := p.pos
	for p.pos < len(p.src) && isBase58(p.src[p.pos]) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func isDigit(ch byte) bool {
	return ch >= '0' && ch <= '9'
}

func isHexDigit(ch byte) bool {
	return isDigit(ch) || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
}

func isBase58(ch byte) bool {
	return (ch >= '1' && ch <= '9') ||
		(ch >= 'A' && ch <= 'H') ||
		(ch >= 'J' && ch <= 'N') ||
		(ch >= 'P' && ch <= 'Z') ||
		(ch >= 'a' && ch <= 'k') ||
		(ch >= 'm' && ch <= 'z')
}

func isKeyTerminator(ch byte) bool {
	return ch == 0 || ch == '/' || ch == ',' || ch == ')'
}

func descriptorKeyNetwork(key *hdkeychain.ExtendedKey) (string, bool) {
	switch {
	case key.IsForNet(&chaincfg.MainNetParams):
		return NetworkMainnet, true
	case key.IsForNet(&TestNet4Params), key.IsForNet(&chaincfg.TestNet3Params):
		return NetworkTestnet, true
	default:
		return "", false
	}
}
