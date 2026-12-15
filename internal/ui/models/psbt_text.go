package models

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/BTCBap/hax/internal/ur"
	"github.com/BTCBap/hax/internal/wallet"
)

// maxPastedPSBTLen bounds pasted PSBT text so a paste cannot grow without
// limit. It matches the base64 decoding limit with room to spare.
const maxPastedPSBTLen = 16 << 20

// errNotPSBT is the only decode error text. It never includes the input, so
// pasted PSBT data cannot leak into an error message.
const errNotPSBT = "not a valid PSBT (base64, hex or ur:crypto-psbt)"

// stripPSBTWhitespace removes every whitespace rune, including the line
// wraps that terminals and clipboard sources insert into long values.
func stripPSBTWhitespace(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)
}

// looksLikePSBTText reports whether pasted text is plausibly a PSBT in
// base64, hex, or UR form, ignoring whitespace and UR casing.
func looksLikePSBTText(s string) bool {
	clean := stripPSBTWhitespace(s)
	if clean == "" {
		return false
	}
	if strings.HasPrefix(clean, "cHNidP8") {
		return true
	}
	lower := strings.ToLower(clean)
	return strings.HasPrefix(lower, "70736274ff") ||
		strings.HasPrefix(lower, "ur:crypto-psbt/") ||
		strings.HasPrefix(lower, "ur:psbt/")
}

// maxPastedURParts bounds how many UR parts a single paste may contain so a
// hostile paste cannot allocate an unbounded part slice. Matching the
// decoder's mixed-part cap keeps legitimate fountain streams accepted.
const maxPastedURParts = 1024

// splitPSBTURParts splits whitespace-separated UR parts before whitespace is
// stripped, so several pasted parts are not glued together. A new part starts
// at each token beginning with "ur:"; other tokens are treated as wrapped
// continuations of the current part. It returns nil when the text does not
// start with UR or has more than maxPastedURParts parts.
func splitPSBTURParts(text string) []string {
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(strings.ToLower(trimmed), "ur:") {
		return nil
	}
	var parts []string
	var cur strings.Builder
	for i := 0; i < len(trimmed); {
		for i < len(trimmed) {
			r, size := utf8.DecodeRuneInString(trimmed[i:])
			if !unicode.IsSpace(r) {
				break
			}
			i += size
		}
		if i >= len(trimmed) {
			break
		}
		start := i
		for i < len(trimmed) {
			r, size := utf8.DecodeRuneInString(trimmed[i:])
			if unicode.IsSpace(r) {
				break
			}
			i += size
		}
		token := trimmed[start:i]
		if cur.Len() > 0 && strings.HasPrefix(strings.ToLower(token), "ur:") {
			parts = append(parts, cur.String())
			cur.Reset()
			if len(parts) >= maxPastedURParts {
				return nil
			}
		}
		cur.WriteString(token)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	if len(parts) == 0 || len(parts) > maxPastedURParts {
		return nil
	}
	return parts
}

// decodePSBTText normalizes pasted PSBT text to base64. It accepts base64,
// hex, single-part ur:crypto-psbt (or ur:psbt), and whitespace-separated
// multi-part UR strings.
func decodePSBTText(s string) (string, error) {
	if len(s) > maxPastedPSBTLen {
		return "", errors.New("PSBT is too large")
	}
	if parts := splitPSBTURParts(s); parts != nil {
		total := 0
		for _, part := range parts {
			total += len(stripPSBTWhitespace(part))
			if total > maxPastedPSBTLen {
				return "", errors.New("PSBT is too large")
			}
		}
		psbtBytes, err := ur.DecodePSBTParts(parts)
		if err != nil {
			return "", errors.New(errNotPSBT)
		}
		return base64.StdEncoding.EncodeToString(psbtBytes), nil
	}

	clean := stripPSBTWhitespace(s)
	if clean == "" {
		return "", errors.New("no PSBT found in pasted text")
	}
	if len(clean) > maxPastedPSBTLen {
		return "", errors.New("PSBT is too large")
	}

	lower := strings.ToLower(clean)
	if strings.HasPrefix(lower, "ur:crypto-psbt/") || strings.HasPrefix(lower, "ur:psbt/") {
		psbtBytes, err := ur.DecodePSBTFromUR(clean)
		if err != nil {
			return "", errors.New(errNotPSBT)
		}
		return base64.StdEncoding.EncodeToString(psbtBytes), nil
	}

	if strings.HasPrefix(lower, "70736274ff") {
		raw, err := hex.DecodeString(clean)
		if err != nil {
			return "", errors.New(errNotPSBT)
		}
		return base64.StdEncoding.EncodeToString(raw), nil
	}

	raw, err := base64.StdEncoding.DecodeString(clean)
	if err != nil || !bytes.HasPrefix(raw, []byte("psbt\xff")) {
		return "", errors.New(errNotPSBT)
	}
	return clean, nil
}

// startPSBTImport decodes pasted text and returns the import command. On
// decode failure it records the error and reports false so the caller can
// keep its current screen open.
func (m *SendModel) startPSBTImport(text string) (bool, tea.Cmd) {
	b64, err := decodePSBTText(text)
	if err != nil {
		m.err = err
		return false, nil
	}
	m.err = nil
	m.loading = true
	return true, m.importPSBTBase64(b64)
}

// importPSBTBase64 parses a base64 PSBT through the wallet and reports it as
// a PSBTFileMsg import, the same path file imports use.
func (m SendModel) importPSBTBase64(b64 string) tea.Cmd {
	walletMgr := m.walletManager
	session := walletSessionOf(walletMgr)

	return func() tea.Msg {
		if walletMgr == nil {
			return PSBTFileMsg{Operation: "import", Err: fmt.Errorf("wallet is not available"), Session: session}
		}

		result, err := walletMgr.ImportPSBTFromBase64(b64)
		if err != nil {
			return PSBTFileMsg{Operation: "import", Err: fmt.Errorf("invalid PSBT: %w", err), Session: session}
		}

		return PSBTFileMsg{
			Operation: "import",
			FilePath:  "",
			Base64:    b64,
			Result:    result,
			SigsAdded: wallet.CountPSBTSigners(result.Packet),
			Session:   session,
		}
	}
}
