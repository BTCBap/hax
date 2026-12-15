package wallet

import (
	"bytes"
	"testing"

	"github.com/BTCBap/hax/internal/api"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
)

func privacyAddr(t *testing.T, params *chaincfg.Params, kind string, seed byte) string {
	t.Helper()
	var addr btcutil.Address
	var err error
	switch kind {
	case "p2pkh":
		addr, err = btcutil.NewAddressPubKeyHash(bytes.Repeat([]byte{seed}, 20), params)
	case "p2sh":
		addr, err = btcutil.NewAddressScriptHash([]byte{0x51, seed}, params)
	case "p2wpkh":
		addr, err = btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{seed}, 20), params)
	case "p2wsh":
		addr, err = btcutil.NewAddressWitnessScriptHash(bytes.Repeat([]byte{seed}, 32), params)
	case "p2tr":
		addr, err = btcutil.NewAddressTaproot(bytes.Repeat([]byte{seed}, 32), params)
	default:
		t.Fatalf("unknown address kind %q", kind)
	}
	if err != nil {
		t.Fatalf("build %s address: %v", kind, err)
	}
	return addr.EncodeAddress()
}

func confirmedInput(addr string) UTXOWithPath {
	return UTXOWithPath{
		UTXO:    api.UTXO{Value: 100_000, Status: api.Status{Confirmed: true}},
		Address: addr,
	}
}

func unconfirmedInput(addr string) UTXOWithPath {
	return UTXOWithPath{
		UTXO:    api.UTXO{Value: 100_000},
		Address: addr,
	}
}

func TestCheckTransactionPrivacy(t *testing.T) {
	testnet := &TestNet4Params
	mainnet := &chaincfg.MainNetParams

	ownA := privacyAddr(t, testnet, "p2wpkh", 1)
	ownB := privacyAddr(t, testnet, "p2wpkh", 2)
	ownC := privacyAddr(t, testnet, "p2wpkh", 3)
	extB := privacyAddr(t, testnet, "p2wpkh", 4)
	extLegacy := privacyAddr(t, testnet, "p2pkh", 5)
	mainOwn := privacyAddr(t, mainnet, "p2wpkh", 6)
	mainExtLegacy := privacyAddr(t, mainnet, "p2pkh", 8)
	mainChangeTaproot := privacyAddr(t, mainnet, "p2tr", 9)

	warnCommon2 := PrivacyFinding{
		Code: "common-input", Severity: "warn",
		Message: "Links 2 of your addresses together as one owner",
	}
	warnCommon3 := PrivacyFinding{
		Code: "common-input", Severity: "warn",
		Message: "Links 3 of your addresses together as one owner",
	}
	warnReuse := PrivacyFinding{
		Code: "address-reuse", Severity: "warn",
		Message: "Reuses an address; payments to it are linked",
	}
	infoRound := PrivacyFinding{
		Code: "round-amount", Severity: "info",
		Message: "Round payment amount makes the change output easy to spot",
	}
	infoMix := PrivacyFinding{
		Code: "script-mix", Severity: "info",
		Message: "Change uses a different address type than the payment",
	}
	infoUnconfirmed := PrivacyFinding{
		Code: "unconfirmed-input", Severity: "info",
		Message: "Spends an unconfirmed coin",
	}

	cases := []struct {
		name string
		in   PrivacyInput
		want []PrivacyFinding
	}{
		{
			name: "empty input",
			in:   PrivacyInput{},
			want: nil,
		},
		{
			name: "clean transaction",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: nil,
		},
		{
			name: "common-input fires for two addresses",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA), confirmedInput(ownB)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}, {Address: ownC, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: []PrivacyFinding{warnCommon2},
		},
		{
			name: "common-input fires for three addresses",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA), confirmedInput(ownB), confirmedInput(ownC)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}},
			},
			want: []PrivacyFinding{warnCommon3},
		},
		{
			name: "common-input does not fire for same address inputs",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA), confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}},
			},
			want: []PrivacyFinding{warnReuse},
		},
		{
			name: "address-reuse fires for repeated input address",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA), confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}},
			},
			want: []PrivacyFinding{warnReuse},
		},
		{
			name: "address-reuse fires for payment to used address",
			in: PrivacyInput{
				Inputs:        []UTXOWithPath{confirmedInput(ownA)},
				Outputs:       []PrivacyOutput{{Address: extB, Value: 123_456}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
				UsedAddresses: map[string]bool{extB: true},
			},
			want: []PrivacyFinding{warnReuse},
		},
		{
			name: "address-reuse ignores used address on change output",
			in: PrivacyInput{
				Inputs:        []UTXOWithPath{confirmedInput(ownA)},
				Outputs:       []PrivacyOutput{{Address: extB, Value: 123_456}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
				UsedAddresses: map[string]bool{ownB: true, extB: false},
			},
			want: nil,
		},
		{
			name: "address-reuse ignores unused payment address",
			in: PrivacyInput{
				Inputs:        []UTXOWithPath{confirmedInput(ownA)},
				Outputs:       []PrivacyOutput{{Address: extB, Value: 123_456}},
				UsedAddresses: map[string]bool{ownA: true, ownC: true},
			},
			want: nil,
		},
		{
			name: "round-amount fires for round payment with change",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 200_000}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: []PrivacyFinding{infoRound},
		},
		{
			name: "round-amount does not fire for non-round payment",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 200_001}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: nil,
		},
		{
			name: "round-amount does not fire without change",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 200_000}},
			},
			want: nil,
		},
		{
			name: "round-amount does not fire with two external outputs",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 200_000}, {Address: extLegacy, Value: 1_000}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: []PrivacyFinding{infoMix},
		},
		{
			name: "script-mix fires for different change type",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extLegacy, Value: 123_456}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: []PrivacyFinding{infoMix},
		},
		{
			name: "script-mix fires on mainnet taproot change",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(mainOwn)},
				Outputs: []PrivacyOutput{{Address: mainExtLegacy, Value: 123_456}, {Address: mainChangeTaproot, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: []PrivacyFinding{infoMix},
		},
		{
			name: "script-mix does not fire for matching types",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}, {Address: ownB, Value: 50_000, IsChange: true, IsOwn: true}},
			},
			want: nil,
		},
		{
			name: "script-mix does not fire without change",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extLegacy, Value: 123_456}},
			},
			want: nil,
		},
		{
			name: "unconfirmed-input fires for unconfirmed coin",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{unconfirmedInput(ownA)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}},
			},
			want: []PrivacyFinding{infoUnconfirmed},
		},
		{
			name: "unconfirmed-input does not fire for confirmed coins",
			in: PrivacyInput{
				Inputs:  []UTXOWithPath{confirmedInput(ownA), confirmedInput(ownB)},
				Outputs: []PrivacyOutput{{Address: extB, Value: 123_456}},
			},
			want: []PrivacyFinding{warnCommon2},
		},
		{
			name: "all findings in deterministic order",
			in: PrivacyInput{
				Inputs: []UTXOWithPath{
					confirmedInput(ownA),
					unconfirmedInput(ownA),
					confirmedInput(ownB),
				},
				Outputs: []PrivacyOutput{
					{Address: extLegacy, Value: 200_000},
					{Address: ownC, Value: 50_000, IsChange: true, IsOwn: true},
				},
				UsedAddresses: map[string]bool{extLegacy: true},
			},
			want: []PrivacyFinding{warnCommon2, warnReuse, infoRound, infoMix, infoUnconfirmed},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := CheckTransactionPrivacy(tc.in)
			if got == nil {
				t.Fatal("result must be a non-nil slice")
			}
			if len(got) != len(tc.want) {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
			for i := range tc.want {
				if got[i] != tc.want[i] {
					t.Errorf("finding[%d] = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
			for _, f := range got {
				if len(f.Message) > 70 {
					t.Errorf("%s message is %d chars, want <= 70", f.Code, len(f.Message))
				}
				if f.Severity != "info" && f.Severity != "warn" {
					t.Errorf("%s severity = %q", f.Code, f.Severity)
				}
			}
		})
	}
}

func TestScriptTypeForAddress(t *testing.T) {
	networks := map[string]*chaincfg.Params{
		"mainnet":  &chaincfg.MainNetParams,
		"testnet4": &TestNet4Params,
		"regtest":  &chaincfg.RegressionNetParams,
	}
	want := map[string]string{
		"p2pkh":  "p2pkh",
		"p2sh":   "p2sh",
		"p2wpkh": "p2wpkh",
		"p2wsh":  "p2wsh",
		"p2tr":   "p2tr",
	}
	for netName, params := range networks {
		for i, kind := range []string{"p2pkh", "p2sh", "p2wpkh", "p2wsh", "p2tr"} {
			addr := privacyAddr(t, params, kind, byte(20+i))
			if got := scriptTypeForAddress(addr); got != want[kind] {
				t.Errorf("%s %s (%s): got %q, want %q", netName, kind, addr, got, want[kind])
			}
		}
	}
	for _, addr := range []string{"", "invalid-address", "tb1zunknown"} {
		if got := scriptTypeForAddress(addr); got != "" {
			t.Errorf("scriptTypeForAddress(%q) = %q, want empty", addr, got)
		}
	}
	if got := scriptTypeForAddress("TB1QW508D6QEJXTDG4Y5R3ZARVARY0C5XW7KXPJZSX"); got != "p2wpkh" {
		t.Errorf("uppercase address: got %q, want p2wpkh", got)
	}
}
