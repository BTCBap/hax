package backend

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/BTCBap/hax/internal/api"

	"github.com/btcsuite/btcd/wire"
)

// decodeRawTx decodes a hex transaction and checks that it hashes to
// txid, so a server cannot substitute a different previous transaction.
func decodeRawTx(txid, rawHex string) (*wire.MsgTx, error) {
	raw, err := hex.DecodeString(rawHex)
	if err != nil {
		return nil, fmt.Errorf("failed to decode transaction hex: %w", err)
	}
	var tx wire.MsgTx
	if err := tx.Deserialize(bytes.NewReader(raw)); err != nil {
		return nil, fmt.Errorf("failed to deserialize transaction: %w", err)
	}
	if got := tx.TxHash().String(); !strings.EqualFold(got, txid) {
		return nil, fmt.Errorf("server returned transaction %s for %s", got, txid)
	}
	return &tx, nil
}

// verifyBroadcastTxID computes the transaction id locally and requires the
// server to report the same one (H3-26). A server cannot make a failed
// broadcast look successful by returning a different txid.
func verifyBroadcastTxID(rawTxHex, reported string) (string, error) {
	raw, err := hex.DecodeString(rawTxHex)
	if err != nil {
		return "", fmt.Errorf("failed to decode transaction hex: %w", err)
	}
	var tx wire.MsgTx
	if err := tx.Deserialize(bytes.NewReader(raw)); err != nil {
		return "", fmt.Errorf("failed to deserialize transaction: %w", err)
	}
	got := tx.TxHash().String()
	if !strings.EqualFold(reported, got) {
		return "", fmt.Errorf("server reported transaction %s but the transaction id is %s", reported, got)
	}
	return got, nil
}

const coinbasePrevoutTxID = "0000000000000000000000000000000000000000000000000000000000000000"

// prevoutOptions controls differences between how backends populate prevouts
// and transaction fees.
type prevoutOptions struct {
	// skipExistingPrevout keeps an input's existing Prevout (and uses its
	// value) instead of fetching and overwriting it.
	skipExistingPrevout bool
	// overwriteFee replaces tx.Fee whenever inputs were found, even if Fee
	// was already set.
	overwriteFee bool
}

// populatePrevoutsAndFee fetches previous transactions (cached per txid) to
// fill in each input's Prevout and derive the fee from inputs minus outputs.
func populatePrevoutsAndFee(tx *api.Transaction, fetch func(txid string) (*api.Transaction, error), opts prevoutOptions) {
	if len(tx.Vin) == 0 {
		return
	}
	// Skip coinbase
	if tx.Vin[0].TxID == coinbasePrevoutTxID {
		return
	}

	var totalInput api.Satoshi
	var totalOutput api.Satoshi
	txCache := make(map[string]*api.Transaction)

	for i := range tx.Vin {
		vin := &tx.Vin[i]
		if opts.skipExistingPrevout && vin.Prevout != nil {
			totalInput += vin.Prevout.Value
			continue
		}

		prevTx, ok := txCache[vin.TxID]
		if !ok {
			var err error
			prevTx, err = fetch(vin.TxID)
			if err != nil {
				continue
			}
			txCache[vin.TxID] = prevTx
		}

		if int(vin.Vout) < len(prevTx.Vout) {
			prevOut := &prevTx.Vout[vin.Vout]
			vin.Prevout = &api.Vout{
				ScriptpubkeyType:    prevOut.ScriptpubkeyType,
				ScriptpubkeyAddress: prevOut.ScriptpubkeyAddress,
				Value:               prevOut.Value,
			}
			totalInput += prevOut.Value
		}
	}

	for _, vout := range tx.Vout {
		totalOutput += vout.Value
	}

	if totalInput > 0 && (opts.overwriteFee || tx.Fee == 0) {
		tx.Fee = totalInput - totalOutput
	}
}
