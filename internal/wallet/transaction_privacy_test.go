package wallet

import (
	"math"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

func privacyUTXO(txid string, value api.Satoshi, confirmed bool) UTXOWithPath {
	return UTXOWithPath{
		UTXO: api.UTXO{
			TxID:   txid,
			Vout:   0,
			Value:  value,
			Status: api.Status{Confirmed: confirmed},
		},
		Address: "tb1qtest",
		Path:    "m/84'/1'/0'/0/0",
	}
}

// legacyAutoSelection mirrors the automatic selection behavior before
// confirmed-first preference was added.
func legacyAutoSelection(available []UTXOWithPath, outputs []TxOutput, feeRate float64, inputType, outputType ScriptType, multisigM, multisigN int) ([]UTXOWithPath, api.Satoshi, error) {
	selected, totalInput, err := selectBnB(available, outputs, feeRate, inputType, outputType, multisigM, multisigN)
	if err == nil {
		return selected, totalInput, nil
	}
	return selectLargestFirst(available, outputs, feeRate, inputType, outputType, multisigM, multisigN)
}

func TestAutoSelection_PrefersConfirmedOverExactBnBMatch(t *testing.T) {
	feeRate := 1.0
	inputFee := api.Satoshi(math.Ceil(float64(EstimateInputVSize(ScriptTypeP2WPKH, 0, 0)) * feeRate))
	baseFee := bnbBaseFee(1, feeRate, ScriptTypeP2WPKH)
	outputAmount := api.Satoshi(50000)

	// An unconfirmed coin would give an exact changeless BnB match.
	exactVal := outputAmount + baseFee + inputFee
	unconfirmed := privacyUTXO("unconfirmed-exact", exactVal, false)
	confirmedA := privacyUTXO("confirmed-a", 70000, true)
	confirmedB := privacyUTXO("confirmed-b", 70000, true)
	available := []UTXOWithPath{unconfirmed, confirmedA, confirmedB}

	// Premise: the old behavior would have picked the unconfirmed exact match.
	oldSelection, _, oldErr := selectBnB(available, singleOutput(outputAmount), feeRate, ScriptTypeP2WPKH, ScriptTypeP2WPKH, 0, 0)
	if oldErr != nil || len(oldSelection) != 1 || oldSelection[0].Status.Confirmed {
		t.Fatalf("test premise failed: old BnB selection = %+v, err = %v", oldSelection, oldErr)
	}

	selected, totalInput, err := selectAutoUTXOs(
		available,
		singleOutput(outputAmount),
		feeRate, ScriptTypeP2WPKH, ScriptTypeP2WPKH, 0, 0,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(selected) == 0 {
		t.Fatal("expected confirmed coins to be selected")
	}
	for _, utxo := range selected {
		if !utxo.Status.Confirmed {
			t.Errorf("selected unconfirmed coin %s when confirmed coins were sufficient", utxo.TxID)
		}
	}
	if totalInput < outputAmount {
		t.Errorf("totalInput = %d, want at least %d", totalInput, outputAmount)
	}
}

func TestAutoSelection_FallsBackToUnconfirmedWhenConfirmedInsufficient(t *testing.T) {
	feeRate := 1.0
	outputAmount := api.Satoshi(50000)
	available := []UTXOWithPath{
		privacyUTXO("confirmed-small", 30000, true),
		privacyUTXO("unconfirmed-large", 100000, false),
	}

	selected, totalInput, err := selectAutoUTXOs(
		available,
		singleOutput(outputAmount),
		feeRate, ScriptTypeP2WPKH, ScriptTypeP2WPKH, 0, 0,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(selected) == 0 {
		t.Fatal("expected selection to fall back to unconfirmed coins")
	}
	usedUnconfirmed := false
	for _, utxo := range selected {
		if !utxo.Status.Confirmed {
			usedUnconfirmed = true
		}
	}
	if !usedUnconfirmed {
		t.Fatal("expected fallback selection to use unconfirmed coins")
	}

	var totalOutput api.Satoshi
	for _, out := range singleOutput(outputAmount) {
		totalOutput += out.Amount
	}
	fee := api.Satoshi(math.Ceil(float64(EstimateVSize(len(selected), 1, ScriptTypeP2WPKH, ScriptTypeP2WPKH, 0, 0)) * feeRate))
	if totalInput < totalOutput+fee {
		t.Errorf("totalInput = %d, want at least %d (output %d + fee %d)", totalInput, totalOutput+fee, totalOutput, fee)
	}
}

func TestAutoSelection_UniformConfirmationMatchesLegacyBehavior(t *testing.T) {
	feeRate := 1.0
	inputFee := api.Satoshi(math.Ceil(float64(EstimateInputVSize(ScriptTypeP2WPKH, 0, 0)) * feeRate))
	baseFee := bnbBaseFee(1, feeRate, ScriptTypeP2WPKH)
	outputAmount := api.Satoshi(50000)
	exactVal := outputAmount + baseFee + inputFee

	cases := []struct {
		name   string
		values []api.Satoshi
	}{
		{"bnb-exact", []api.Satoshi{exactVal}},
		{"largest-first", []api.Satoshi{60000, 30000, 20000}},
		{"insufficient", []api.Satoshi{1000}},
	}

	for _, confirmed := range []bool{true, false} {
		for _, tc := range cases {
			available := make([]UTXOWithPath, len(tc.values))
			for i, v := range tc.values {
				available[i] = privacyUTXO("coin", v, confirmed)
			}

			wantSelected, wantTotal, wantErr := legacyAutoSelection(
				available, singleOutput(outputAmount),
				feeRate, ScriptTypeP2WPKH, ScriptTypeP2WPKH, 0, 0,
			)
			gotSelected, gotTotal, gotErr := selectAutoUTXOs(
				available, singleOutput(outputAmount),
				feeRate, ScriptTypeP2WPKH, ScriptTypeP2WPKH, 0, 0,
			)

			if (wantErr == nil) != (gotErr == nil) {
				t.Fatalf("confirmed=%v %s: err = %v, want err = %v", confirmed, tc.name, gotErr, wantErr)
			}
			if gotTotal != wantTotal {
				t.Errorf("confirmed=%v %s: totalInput = %d, want %d", confirmed, tc.name, gotTotal, wantTotal)
			}
			if len(gotSelected) != len(wantSelected) {
				t.Fatalf("confirmed=%v %s: selected %d UTXOs, want %d", confirmed, tc.name, len(gotSelected), len(wantSelected))
			}
			for i := range wantSelected {
				if gotSelected[i].TxID != wantSelected[i].TxID || gotSelected[i].Value != wantSelected[i].Value || gotSelected[i].Status.Confirmed != wantSelected[i].Status.Confirmed {
					t.Errorf("confirmed=%v %s: selected[%d] = %+v, want %+v", confirmed, tc.name, i, gotSelected[i], wantSelected[i])
				}
			}
		}
	}
}
