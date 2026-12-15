package wallet

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcutil/hdkeychain"
)

// descriptorTestXpub returns a deterministic extended public key for network.
func descriptorTestXpub(network string, seed byte) string {
	params, err := ParamsForNetwork(network)
	if err != nil {
		panic(err)
	}
	master, err := hdkeychain.NewMaster(bytes.Repeat([]byte{seed}, 32), params)
	if err != nil {
		panic(err)
	}
	pub, err := master.Neuter()
	if err != nil {
		panic(err)
	}
	return pub.String()
}

type descriptorValidCase struct {
	name         string
	input        string
	canonical    string
	kind         string
	wantChecksum bool
}

func descriptorValidCases() []descriptorValidCase {
	xpub := descriptorTestXpub(NetworkMainnet, 1)
	xpub2 := descriptorTestXpub(NetworkMainnet, 2)
	xpub3 := descriptorTestXpub(NetworkMainnet, 3)
	tpub := descriptorTestXpub(NetworkTestnet, 4)
	tpub2 := descriptorTestXpub(NetworkTestnet, 5)

	return []descriptorValidCase{
		{
			name:      "pkh with h origin and wildcard",
			input:     fmt.Sprintf("pkh([d34db33f/44h/0h/0h]%s/0/*)", xpub),
			canonical: fmt.Sprintf("pkh([d34db33f/44'/0'/0']%s/0/*)", xpub),
			kind:      "pkh",
		},
		{
			name:      "pkh without origin",
			input:     fmt.Sprintf("pkh(%s/0/*)", tpub),
			canonical: fmt.Sprintf("pkh(%s/0/*)", tpub),
			kind:      "pkh",
		},
		{
			name:      "wpkh with apostrophe origin and multipath",
			input:     fmt.Sprintf("wpkh([d34db33f/84'/0'/0']%s/<0;1>/*)", xpub),
			canonical: fmt.Sprintf("wpkh([d34db33f/84'/0'/0']%s/<0;1>/*)", xpub),
			kind:      "wpkh",
		},
		{
			name:      "wpkh with h origin and multipath",
			input:     fmt.Sprintf("wpkh([d34db33f/84H/0h/0H]%s/<0;1>/*)", tpub),
			canonical: fmt.Sprintf("wpkh([d34db33f/84'/0'/0']%s/<0;1>/*)", tpub),
			kind:      "wpkh",
		},
		{
			name:      "wpkh with hardened multipath",
			input:     fmt.Sprintf("wpkh([d34db33f/84h/0h/0h]%s/<0h;1H>/*)", xpub),
			canonical: fmt.Sprintf("wpkh([d34db33f/84'/0'/0']%s/<0';1'>/*)", xpub),
			kind:      "wpkh",
		},
		{
			name:      "wpkh without origin and bare wildcard",
			input:     fmt.Sprintf("wpkh(%s/*)", xpub),
			canonical: fmt.Sprintf("wpkh(%s/*)", xpub),
			kind:      "wpkh",
		},
		{
			name:      "wpkh with hardened wildcard",
			input:     fmt.Sprintf("wpkh([d34db33f]%s/*')", tpub),
			canonical: fmt.Sprintf("wpkh([d34db33f]%s/*')", tpub),
			kind:      "wpkh",
		},
		{
			name:      "sh wpkh with origin",
			input:     fmt.Sprintf("sh(wpkh([d34db33f/49'/1'/0']%s/0/*))", tpub),
			canonical: fmt.Sprintf("sh(wpkh([d34db33f/49'/1'/0']%s/0/*))", tpub),
			kind:      "sh(wpkh)",
		},
		{
			name:      "sh wpkh without origin",
			input:     fmt.Sprintf("sh(wpkh(%s/<0;1>/*))", tpub),
			canonical: fmt.Sprintf("sh(wpkh(%s/<0;1>/*))", tpub),
			kind:      "sh(wpkh)",
		},
		{
			name:      "tr key path with origin",
			input:     fmt.Sprintf("tr([d34db33f/86'/0'/0']%s/<0;1>/*)", xpub),
			canonical: fmt.Sprintf("tr([d34db33f/86'/0'/0']%s/<0;1>/*)", xpub),
			kind:      "tr",
		},
		{
			name:      "tr key path without origin",
			input:     fmt.Sprintf("tr(%s)", tpub),
			canonical: fmt.Sprintf("tr(%s)", tpub),
			kind:      "tr",
		},
		{
			name: "wsh sortedmulti 2-of-3 with origins",
			input: fmt.Sprintf("wsh(sortedmulti(2,[d34db33f/48h/0h/0h/2h]%s/<0;1>/*,[d34db33f/48'/0'/0'/2']%s/<0;1>/*,[deadbeef/48h/0h/0h/2h]%s/<0;1>/*))",
				xpub, xpub2, xpub3),
			canonical: fmt.Sprintf("wsh(sortedmulti(2,[d34db33f/48'/0'/0'/2']%s/<0;1>/*,[d34db33f/48'/0'/0'/2']%s/<0;1>/*,[deadbeef/48'/0'/0'/2']%s/<0;1>/*))",
				xpub, xpub2, xpub3),
			kind: "wsh(sortedmulti)",
		},
		{
			name:      "wsh multi without origins",
			input:     fmt.Sprintf("wsh(multi(2,%s/<0;1>/*,%s/<0;1>/*))", xpub, xpub2),
			canonical: fmt.Sprintf("wsh(multi(2,%s/<0;1>/*,%s/<0;1>/*))", xpub, xpub2),
			kind:      "wsh(multi)",
		},
		{
			name: "sh wsh sortedmulti 2-of-3",
			input: fmt.Sprintf("sh(wsh(sortedmulti(2,[d34db33f/48h/1h/0h/1h]%s/<0;1>/*,[deadbeef/48h/1h/0h/1h]%s/<0;1>/*,[a1b2c3d4/48h/1h/0h/1h]%s/<0;1>/*)))",
				tpub, tpub2, tpub),
			canonical: fmt.Sprintf("sh(wsh(sortedmulti(2,[d34db33f/48'/1'/0'/1']%s/<0;1>/*,[deadbeef/48'/1'/0'/1']%s/<0;1>/*,[a1b2c3d4/48'/1'/0'/1']%s/<0;1>/*)))",
				tpub, tpub2, tpub),
			kind: "sh(wsh(sortedmulti))",
		},
		{
			name:         "sh multi 2-of-2 with checksum",
			input:        withDescriptorChecksum(fmt.Sprintf("sh(multi(2,%s/0/*,%s/1/*))", tpub, tpub2)),
			canonical:    fmt.Sprintf("sh(multi(2,%s/0/*,%s/1/*))", tpub, tpub2),
			kind:         "sh(multi)",
			wantChecksum: true,
		},
	}
}

func descriptorNodeKind(node Node) string {
	switch node.(type) {
	case *PKHNode:
		return "pkh"
	case *WPKHNode:
		return "wpkh"
	case *SHWPKHNode:
		return "sh(wpkh)"
	case *TRNode:
		return "tr"
	case *WSHMultiNode:
		n := node.(*WSHMultiNode)
		if n.Sorted {
			return "wsh(sortedmulti)"
		}
		return "wsh(multi)"
	case *ShWSHMultiNode:
		n := node.(*ShWSHMultiNode)
		if n.Sorted {
			return "sh(wsh(sortedmulti))"
		}
		return "sh(wsh(multi))"
	case *ShMultiNode:
		n := node.(*ShMultiNode)
		if n.Sorted {
			return "sh(sortedmulti)"
		}
		return "sh(multi)"
	default:
		return fmt.Sprintf("%T", node)
	}
}

func TestParseDescriptorAST_Valid(t *testing.T) {
	for _, tc := range descriptorValidCases() {
		t.Run(tc.name, func(t *testing.T) {
			parsed, err := ParseDescriptorAST(tc.input)
			if err != nil {
				t.Fatalf("ParseDescriptorAST() error = %v", err)
			}
			if got := descriptorNodeKind(parsed.Top); got != tc.kind {
				t.Fatalf("node kind = %q, want %q", got, tc.kind)
			}
			if got := parsed.String(); got != tc.canonical {
				t.Fatalf("String() = %q, want %q", got, tc.canonical)
			}
			if tc.wantChecksum {
				wantChecksum := DescriptorChecksum(tc.canonical)
				if parsed.Checksum != wantChecksum {
					t.Fatalf("Checksum = %q, want %q", parsed.Checksum, wantChecksum)
				}
				if got := parsed.WithChecksum(); got != tc.canonical+"#"+wantChecksum {
					t.Fatalf("WithChecksum() = %q", got)
				}
			} else if parsed.Checksum != "" {
				t.Fatalf("Checksum = %q, want empty", parsed.Checksum)
			}

			reparsed, err := ParseDescriptorAST(parsed.String())
			if err != nil {
				t.Fatalf("reparse String() error = %v", err)
			}
			if !reflect.DeepEqual(parsed.Top, reparsed.Top) {
				t.Fatal("String() did not reparse to an equal AST")
			}
			if reparsed.String() != parsed.String() {
				t.Fatalf("canonical form changed on reparse: %q -> %q", parsed.String(), reparsed.String())
			}
		})
	}
}

func TestParseDescriptorAST_RejectsInvalid(t *testing.T) {
	xpub := descriptorTestXpub(NetworkMainnet, 1)
	xpub2 := descriptorTestXpub(NetworkMainnet, 2)
	tpub := descriptorTestXpub(NetworkTestnet, 4)

	tooManyKeys := make([]string, 21)
	for i := range tooManyKeys {
		tooManyKeys[i] = xpub
	}
	deepPath := strings.Repeat("/0", 17) + "/*"
	deepOriginPath := strings.Repeat("/0", 17)

	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{"empty", "", "empty descriptor"},
		{"oversized", strings.Repeat("a", maxDescriptorBytes+1), "maximum length"},
		{"invalid checksum", fmt.Sprintf("wpkh(%s/0/*)#00000000", xpub), "checksum mismatch"},
		{"empty checksum", fmt.Sprintf("wpkh(%s/0/*)#", xpub), "checksum is empty"},
		{"trailing garbage", fmt.Sprintf("wpkh(%s)garbage", xpub), "unexpected trailing input"},
		{"trailing garbage in key path", fmt.Sprintf("wpkh(%s/0/*junk)", xpub), "after wildcard"},
		{"missing close paren", fmt.Sprintf("wpkh(%s", xpub), "expected ')'"},
		{"extra close paren", fmt.Sprintf("wpkh(%s))", xpub), "unexpected trailing input"},
		{"unbalanced nested parens", fmt.Sprintf("sh(wpkh(%s)", xpub), "expected ')'"},
		{"empty parens", "wpkh()", "expected extended key"},
		{"unknown function", fmt.Sprintf("wsh(wpkh(%s))", xpub), "wsh() only supports multi or sortedmulti"},
		{"bare multi", fmt.Sprintf("multi(2,%s,%s)", xpub, xpub2), "must be wrapped"},
		{"tr with script tree", fmt.Sprintf("tr(%s,{pk(%s)})", xpub, xpub2), "taproot script trees are not supported"},
		{"wrong network key mix", fmt.Sprintf("wsh(multi(2,%s,%s))", xpub, tpub), "network mismatch"},
		{"mismatched multipath lengths", fmt.Sprintf("wsh(sortedmulti(2,%s/<0;1>/*,%s/<0;1;2>/*))", xpub, xpub2), "multipath length mismatch"},
		{"mismatched multipath path length", fmt.Sprintf("wsh(sortedmulti(2,%s/<0;1>/*,%s/0/0/*))", xpub, xpub2), "same derivation path length"},
		{"mismatched multipath structure", fmt.Sprintf("wsh(sortedmulti(2,%s/<0;1>/*,%s/0/*))", xpub, xpub2), "same path structure"},
		{"invalid extended key", "wpkh(notakey)", "invalid extended key"},
		{"upper case function", fmt.Sprintf("WPKH(%s)", xpub), "expected descriptor function"},
		{"missing origin bracket", fmt.Sprintf("wpkh([d34db33f/84h/0h/0h%s)", xpub), "expected ']'"},
		{"short fingerprint", fmt.Sprintf("wpkh([d34db3]%s)", xpub), "8 hex characters"},
		{"long fingerprint", fmt.Sprintf("wpkh([d34db33fa]%s)", xpub), "8 hex characters"},
		{"multipath in origin", fmt.Sprintf("wpkh([d34db33f/<0;1>]%s)", xpub), "multipath is not allowed in a key origin"},
		{"wildcard not final", fmt.Sprintf("wpkh(%s/*/0)", xpub), "wildcard must be the final derivation step"},
		{"path too long", fmt.Sprintf("wpkh(%s%s)", xpub, deepPath), "maximum length"},
		{"origin path too long", fmt.Sprintf("wpkh([d34db33f%s]%s)", deepOriginPath, xpub), "maximum length"},
		{"index out of range", fmt.Sprintf("wpkh(%s/2147483648/*)", xpub), "out of range"},
		{"threshold too high", fmt.Sprintf("wsh(multi(3,%s,%s))", xpub, xpub2), "exceeds key count"},
		{"threshold zero", fmt.Sprintf("wsh(multi(0,%s))", xpub), "at least 1"},
		{"too many keys", fmt.Sprintf("wsh(multi(1,%s))", strings.Join(tooManyKeys, ",")), "maximum 20"},
		{"depth exceeded", fmt.Sprintf("sh(wsh(sh(multi(1,%s))))", xpub), "nesting depth"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseDescriptorAST(tc.input)
			if err == nil {
				t.Fatalf("ParseDescriptorAST() expected error containing %q", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("ParseDescriptorAST() error = %q, want containing %q", err.Error(), tc.wantErr)
			}
			if !strings.Contains(err.Error(), "at position ") && tc.name != "empty" {
				t.Fatalf("ParseDescriptorAST() error %q has no position", err.Error())
			}
		})
	}
}

func TestParseDescriptorAST_ErrorOffset(t *testing.T) {
	xpub := descriptorTestXpub(NetworkMainnet, 1)
	input := fmt.Sprintf("wpkh(%s", xpub)
	_, err := ParseDescriptorAST(input)
	if err == nil {
		t.Fatal("expected error")
	}
	var parseErr *DescriptorParseError
	if !errors.As(err, &parseErr) {
		t.Fatalf("error type = %T, want *DescriptorParseError", err)
	}
	if parseErr.Pos != len(input) {
		t.Fatalf("Pos = %d, want %d", parseErr.Pos, len(input))
	}
	if got := err.Error(); got != fmt.Sprintf("at position %d: expected ')'", len(input)) {
		t.Fatalf("Error() = %q", got)
	}
}

func TestParseDescriptorAST_MultipathAllowsDifferentFixedSteps(t *testing.T) {
	xpub := descriptorTestXpub(NetworkMainnet, 1)
	xpub2 := descriptorTestXpub(NetworkMainnet, 2)
	input := fmt.Sprintf("wsh(sortedmulti(2,[d34db33f/48h/0h/0h/2h]%s/7/<0;1>/*,[d34db33f/48h/1h/0h/2h]%s/8/<0;1>/*))", xpub, xpub2)
	parsed, err := ParseDescriptorAST(input)
	if err != nil {
		t.Fatalf("ParseDescriptorAST() error = %v", err)
	}
	if got := parsed.String(); got != fmt.Sprintf("wsh(sortedmulti(2,[d34db33f/48'/0'/0'/2']%s/7/<0;1>/*,[d34db33f/48'/1'/0'/2']%s/8/<0;1>/*))", xpub, xpub2) {
		t.Fatalf("String() = %q", got)
	}
}

func TestParseDescriptor_MultipathAndHardenedEquivalence(t *testing.T) {
	xpub := descriptorTestXpub(NetworkTestnet, 4)
	xpub2 := descriptorTestXpub(NetworkTestnet, 5)

	singleSig := []string{
		fmt.Sprintf("wpkh([04120286/84h/1h/0h]%s/0/*)", xpub),
		fmt.Sprintf("wpkh([04120286/84h/1h/0h]%s/<0;1>/*)", xpub),
		fmt.Sprintf("wpkh([04120286/84'/1'/0']%s/<0;1>/*)", xpub),
	}
	var wantSingle *SingleSigDescriptorConfig
	for i, input := range singleSig {
		result, err := ParseDescriptor(input)
		if err != nil {
			t.Fatalf("ParseDescriptor(%q) error = %v", input, err)
		}
		if result.IsMultisig || result.SingleSigConfig == nil {
			t.Fatalf("ParseDescriptor(%q) did not return single-sig config", input)
		}
		if i == 0 {
			wantSingle = result.SingleSigConfig
			continue
		}
		if !reflect.DeepEqual(result.SingleSigConfig, wantSingle) {
			t.Fatalf("ParseDescriptor(%q) config = %+v, want %+v", input, result.SingleSigConfig, wantSingle)
		}
	}

	multisig := []string{
		fmt.Sprintf("wsh(sortedmulti(2,[73c5da0a/48h/1h/0h/2h]%s/0/*,[a1b2c3d4/48h/1h/0h/2h]%s/0/*))", xpub, xpub2),
		fmt.Sprintf("wsh(sortedmulti(2,[73c5da0a/48h/1h/0h/2h]%s/<0;1>/*,[a1b2c3d4/48h/1h/0h/2h]%s/<0;1>/*))", xpub, xpub2),
		fmt.Sprintf("wsh(sortedmulti(2,[73c5da0a/48'/1'/0'/2']%s/<0;1>/*,[a1b2c3d4/48'/1'/0'/2']%s/<0;1>/*))", xpub, xpub2),
	}
	var wantMulti *MultisigWalletConfig
	for i, input := range multisig {
		result, err := ParseDescriptor(input)
		if err != nil {
			t.Fatalf("ParseDescriptor(%q) error = %v", input, err)
		}
		if !result.IsMultisig || result.MultisigConfig == nil {
			t.Fatalf("ParseDescriptor(%q) did not return multisig config", input)
		}
		if i == 0 {
			wantMulti = result.MultisigConfig
			continue
		}
		if !reflect.DeepEqual(result.MultisigConfig, wantMulti) {
			t.Fatalf("ParseDescriptor(%q) config = %+v, want %+v", input, result.MultisigConfig, wantMulti)
		}
	}
}

func TestParseDescriptor_RejectsUnsupportedImportPaths(t *testing.T) {
	xpub := descriptorTestXpub(NetworkTestnet, 4)
	for _, input := range []string{
		fmt.Sprintf("wpkh(%s/2/*)", xpub),
		fmt.Sprintf("wpkh(%s/0/1)", xpub),
		fmt.Sprintf("wpkh(%s/<0;1;2>/*)", xpub),
		fmt.Sprintf("wsh(sortedmulti(2,%s/<0;1>/*,%s/<0;1>/*))", xpub, descriptorTestXpub(NetworkMainnet, 1)),
	} {
		if _, err := ParseDescriptor(input); err == nil {
			t.Fatalf("ParseDescriptor(%q) expected error", input)
		}
	}
}

func FuzzParseDescriptor(f *testing.F) {
	for _, tc := range descriptorValidCases() {
		f.Add(tc.input)
		f.Add(tc.canonical)
	}
	xpub := descriptorTestXpub(NetworkMainnet, 1)
	tpub := descriptorTestXpub(NetworkTestnet, 4)
	f.Add(fmt.Sprintf("wsh(sortedmulti(2,%s/<0;1>/*,%s/<0;1>/*))", xpub, xpub))
	f.Add(fmt.Sprintf("wsh(sortedmulti(2,%s/<0;1>/*,%s/<0;1>/*))", xpub, tpub))
	f.Add(fmt.Sprintf("tr(%s,{pk(%s)})", xpub, xpub))

	f.Fuzz(func(t *testing.T, input string) {
		parsed, err := ParseDescriptorAST(input)
		if err != nil {
			return
		}
		if parsed == nil || parsed.Top == nil {
			t.Fatal("successful parse returned nil AST")
		}
		canonical := parsed.String()
		if len(canonical) > maxDescriptorBytes {
			t.Fatalf("canonical descriptor too long: %d bytes", len(canonical))
		}
		reparsed, err := ParseDescriptorAST(canonical)
		if err != nil {
			t.Fatalf("canonical descriptor %q failed to reparse: %v", canonical, err)
		}
		if !reflect.DeepEqual(parsed.Top, reparsed.Top) {
			t.Fatalf("canonical descriptor %q reparsed to a different AST", canonical)
		}
		if reparsed.String() != canonical {
			t.Fatalf("canonical descriptor is not idempotent: %q -> %q", canonical, reparsed.String())
		}
		if with := parsed.WithChecksum(); with != canonical+"#"+DescriptorChecksum(canonical) {
			t.Fatalf("WithChecksum() = %q for canonical %q", with, canonical)
		}
	})
}
