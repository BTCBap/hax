package backend

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/BTCBap/hax/internal/api"

	"github.com/btcsuite/btcd/wire"
)

const zeroTxID = "0000000000000000000000000000000000000000000000000000000000000000"

// prevTxRaw builds a minimal serialized transaction with the given output
// values (in satoshis) and returns its txid and hex.
func prevTxRaw(t *testing.T, values ...int64) (string, string) {
	t.Helper()
	mtx := wire.NewMsgTx(2)
	mtx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: 0}, nil, nil))
	for _, v := range values {
		mtx.AddTxOut(wire.NewTxOut(v, []byte{0x51}))
	}
	var buf bytes.Buffer
	if err := mtx.Serialize(&buf); err != nil {
		t.Fatal(err)
	}
	return mtx.TxHash().String(), hex.EncodeToString(buf.Bytes())
}

func newElectrumPopulateBackend(t *testing.T, prev map[string]string) (*ElectrumBackend, map[string]int, func()) {
	t.Helper()
	f := newFakeElectrum(t)
	var mu sync.Mutex
	fetches := make(map[string]int)
	f.setResponder(func(method string, params []interface{}) (interface{}, map[string]interface{}, bool) {
		if method != "blockchain.transaction.get" {
			return nil, nil, false
		}
		txid, _ := params[0].(string)
		mu.Lock()
		fetches[txid]++
		mu.Unlock()
		raw, ok := prev[txid]
		if !ok {
			return nil, map[string]interface{}{"code": 2, "message": "not found"}, true
		}
		return raw, nil, true
	})
	b := f.backend(t)
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	return b, fetches, func() { mu.Lock(); defer mu.Unlock() }
}

func TestElectrumPopulateInputValues_Characterization(t *testing.T) {
	t.Run("coinbase", func(t *testing.T) {
		prevTxID, raw := prevTxRaw(t, 1000)
		b, fetches, _ := newElectrumPopulateBackend(t, map[string]string{prevTxID: raw})
		tx := &api.Transaction{
			Vin: []api.Vin{
				{TxID: zeroTxID},
				{TxID: prevTxID, Vout: 0},
			},
			Vout: []api.Vout{{Value: 500}},
			Fee:  55,
		}
		if err := b.populateInputValues(tx); err != nil {
			t.Fatal(err)
		}
		if len(fetches) != 0 {
			t.Fatalf("coinbase should not fetch prev txs, got %v", fetches)
		}
		if tx.Vin[1].Prevout != nil {
			t.Fatalf("coinbase should not populate prevouts, got %+v", tx.Vin[1].Prevout)
		}
		if tx.Fee != 55 {
			t.Fatalf("coinbase fee changed to %d", tx.Fee)
		}
	})

	t.Run("repeated input txid fetches once", func(t *testing.T) {
		prevTxID, raw := prevTxRaw(t, 1000, 2000)
		b, fetches, _ := newElectrumPopulateBackend(t, map[string]string{prevTxID: raw})
		tx := &api.Transaction{
			Vin: []api.Vin{
				{TxID: prevTxID, Vout: 0},
				{TxID: prevTxID, Vout: 1},
			},
			Vout: []api.Vout{{Value: 2500}},
		}
		if err := b.populateInputValues(tx); err != nil {
			t.Fatal(err)
		}
		if fetches[prevTxID] != 1 {
			t.Fatalf("expected one fetch, got %d", fetches[prevTxID])
		}
		if tx.Vin[0].Prevout == nil || tx.Vin[0].Prevout.Value != 1000 {
			t.Fatalf("vin[0] prevout = %+v", tx.Vin[0].Prevout)
		}
		if tx.Vin[1].Prevout == nil || tx.Vin[1].Prevout.Value != 2000 {
			t.Fatalf("vin[1] prevout = %+v", tx.Vin[1].Prevout)
		}
		if tx.Fee != 500 {
			t.Fatalf("fee = %d, want 500", tx.Fee)
		}
	})

	t.Run("missing prev tx is skipped", func(t *testing.T) {
		prevTxID, raw := prevTxRaw(t, 500)
		b, fetches, _ := newElectrumPopulateBackend(t, map[string]string{prevTxID: raw})
		tx := &api.Transaction{
			Vin: []api.Vin{
				{TxID: "missing", Vout: 0},
				{TxID: prevTxID, Vout: 0},
			},
			Vout: []api.Vout{{Value: 100}},
		}
		if err := b.populateInputValues(tx); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if fetches["missing"] != 1 {
			t.Fatalf("missing fetch count = %d", fetches["missing"])
		}
		if tx.Vin[0].Prevout != nil {
			t.Fatalf("missing prevout should remain nil, got %+v", tx.Vin[0].Prevout)
		}
		if tx.Vin[1].Prevout == nil || tx.Vin[1].Prevout.Value != 500 {
			t.Fatalf("vin[1] prevout = %+v", tx.Vin[1].Prevout)
		}
		if tx.Fee != 400 {
			t.Fatalf("fee = %d, want 400", tx.Fee)
		}
	})

	t.Run("existing prevout is overwritten", func(t *testing.T) {
		prevTxID, raw := prevTxRaw(t, 1000)
		b, fetches, _ := newElectrumPopulateBackend(t, map[string]string{prevTxID: raw})
		tx := &api.Transaction{
			Vin: []api.Vin{{
				TxID:    prevTxID,
				Vout:    0,
				Prevout: &api.Vout{Value: 999, ScriptpubkeyType: "old", ScriptpubkeyAddress: "oldaddr"},
			}},
			Vout: []api.Vout{{Value: 200}},
		}
		if err := b.populateInputValues(tx); err != nil {
			t.Fatal(err)
		}
		if fetches[prevTxID] != 1 {
			t.Fatalf("existing prevout should still fetch, got %d", fetches[prevTxID])
		}
		if tx.Vin[0].Prevout.Value != 1000 {
			t.Fatalf("prevout value = %d, want overwritten 1000", tx.Vin[0].Prevout.Value)
		}
		if tx.Vin[0].Prevout.ScriptpubkeyType == "old" || tx.Vin[0].Prevout.ScriptpubkeyAddress == "oldaddr" {
			t.Fatalf("prevout fields not overwritten: %+v", tx.Vin[0].Prevout)
		}
		if tx.Fee != 800 {
			t.Fatalf("fee = %d, want 800", tx.Fee)
		}
	})

	t.Run("fee already set is overwritten", func(t *testing.T) {
		prevTxID, raw := prevTxRaw(t, 1000)
		b, _, _ := newElectrumPopulateBackend(t, map[string]string{prevTxID: raw})
		tx := &api.Transaction{
			Vin:  []api.Vin{{TxID: prevTxID, Vout: 0}},
			Vout: []api.Vout{{Value: 300}},
			Fee:  777,
		}
		if err := b.populateInputValues(tx); err != nil {
			t.Fatal(err)
		}
		if tx.Fee != 700 {
			t.Fatalf("fee = %d, want overwritten 700", tx.Fee)
		}
	})
}

func newRPCPopulateBackend(t *testing.T, prev map[string][]int64) (*RPCBackend, map[string]int) {
	t.Helper()
	var mu sync.Mutex
	fetches := make(map[string]int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req rpcRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return
		}
		resp := rpcResponse{ID: req.ID}
		if req.Method == "getrawtransaction" {
			params, _ := json.Marshal(req.Params)
			var args []interface{}
			_ = json.Unmarshal(params, &args)
			txid, _ := args[0].(string)
			mu.Lock()
			fetches[txid]++
			mu.Unlock()
			values, ok := prev[txid]
			if !ok {
				resp.Error = &rpcError{Code: -5, Message: "No such mempool transaction"}
			} else {
				vouts := make([]map[string]interface{}, len(values))
				for i, v := range values {
					vouts[i] = map[string]interface{}{
						"value":        float64(v) / 1e8,
						"n":            i,
						"scriptPubKey": map[string]interface{}{"hex": "51", "address": "addr", "type": "nonstandard"},
					}
				}
				result, _ := json.Marshal(map[string]interface{}{
					"txid":          txid,
					"version":       2,
					"vin":           []map[string]interface{}{},
					"vout":          vouts,
					"confirmations": 1,
				})
				resp.Result = result
			}
		} else {
			resp.Error = &rpcError{Code: -32601, Message: "Method not found"}
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	b := newTestRPCBackend(t, srv)
	b.baseURL = srv.URL
	b.client = srv.Client()
	return b, fetches
}

func TestRPCPopulateInputValuesAndFee_Characterization(t *testing.T) {
	t.Run("coinbase", func(t *testing.T) {
		b, fetches := newRPCPopulateBackend(t, map[string][]int64{"prev": {1000}})
		tx := &api.Transaction{
			Vin: []api.Vin{
				{TxID: zeroTxID},
				{TxID: "prev", Vout: 0},
			},
			Vout: []api.Vout{{Value: 500}},
			Fee:  55,
		}
		b.populateInputValuesAndFee(tx)
		if len(fetches) != 0 {
			t.Fatalf("coinbase should not fetch prev txs, got %v", fetches)
		}
		if tx.Vin[1].Prevout != nil {
			t.Fatalf("coinbase should not populate prevouts, got %+v", tx.Vin[1].Prevout)
		}
		if tx.Fee != 55 {
			t.Fatalf("coinbase fee changed to %d", tx.Fee)
		}
	})

	t.Run("repeated input txid fetches once", func(t *testing.T) {
		b, fetches := newRPCPopulateBackend(t, map[string][]int64{"prev": {1000, 2000}})
		tx := &api.Transaction{
			Vin: []api.Vin{
				{TxID: "prev", Vout: 0},
				{TxID: "prev", Vout: 1},
			},
			Vout: []api.Vout{{Value: 2500}},
		}
		b.populateInputValuesAndFee(tx)
		if fetches["prev"] != 1 {
			t.Fatalf("expected one fetch, got %d", fetches["prev"])
		}
		if tx.Vin[0].Prevout == nil || tx.Vin[0].Prevout.Value != 1000 {
			t.Fatalf("vin[0] prevout = %+v", tx.Vin[0].Prevout)
		}
		if tx.Vin[1].Prevout == nil || tx.Vin[1].Prevout.Value != 2000 {
			t.Fatalf("vin[1] prevout = %+v", tx.Vin[1].Prevout)
		}
		if tx.Fee != 500 {
			t.Fatalf("fee = %d, want 500", tx.Fee)
		}
	})

	t.Run("missing prev tx is skipped", func(t *testing.T) {
		b, fetches := newRPCPopulateBackend(t, map[string][]int64{"prev": {500}})
		tx := &api.Transaction{
			Vin: []api.Vin{
				{TxID: "missing", Vout: 0},
				{TxID: "prev", Vout: 0},
			},
			Vout: []api.Vout{{Value: 100}},
		}
		b.populateInputValuesAndFee(tx)
		if fetches["missing"] != 1 {
			t.Fatalf("missing fetch count = %d", fetches["missing"])
		}
		if tx.Vin[0].Prevout != nil {
			t.Fatalf("missing prevout should remain nil, got %+v", tx.Vin[0].Prevout)
		}
		if tx.Vin[1].Prevout == nil || tx.Vin[1].Prevout.Value != 500 {
			t.Fatalf("vin[1] prevout = %+v", tx.Vin[1].Prevout)
		}
		if tx.Fee != 400 {
			t.Fatalf("fee = %d, want 400", tx.Fee)
		}
	})

	t.Run("existing prevout is kept without fetch", func(t *testing.T) {
		b, fetches := newRPCPopulateBackend(t, map[string][]int64{"prev": {1000}})
		existing := &api.Vout{Value: 1234, ScriptpubkeyType: "old", ScriptpubkeyAddress: "oldaddr"}
		tx := &api.Transaction{
			Vin:  []api.Vin{{TxID: "prev", Vout: 0, Prevout: existing}},
			Vout: []api.Vout{{Value: 1000}},
		}
		b.populateInputValuesAndFee(tx)
		if len(fetches) != 0 {
			t.Fatalf("existing prevout should skip fetch, got %v", fetches)
		}
		if tx.Vin[0].Prevout != existing || tx.Vin[0].Prevout.Value != 1234 {
			t.Fatalf("existing prevout changed: %+v", tx.Vin[0].Prevout)
		}
		if tx.Fee != 234 {
			t.Fatalf("fee = %d, want 234", tx.Fee)
		}
	})

	t.Run("fee already set is preserved", func(t *testing.T) {
		b, _ := newRPCPopulateBackend(t, map[string][]int64{"prev": {1000}})
		tx := &api.Transaction{
			Vin:  []api.Vin{{TxID: "prev", Vout: 0}},
			Vout: []api.Vout{{Value: 300}},
			Fee:  777,
		}
		b.populateInputValuesAndFee(tx)
		if tx.Vin[0].Prevout == nil || tx.Vin[0].Prevout.Value != 1000 {
			t.Fatalf("prevout = %+v, want populated", tx.Vin[0].Prevout)
		}
		if tx.Fee != 777 {
			t.Fatalf("fee = %d, want preserved 777", tx.Fee)
		}
	})
}
