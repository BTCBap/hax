package backend

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/BTCBap/hax/internal/api"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

const electrumTestAddress = "tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx"

// newAddressTestBackend connects an Electrum backend using the testnet
// address params to the shared fake Electrum server.
func newAddressTestBackend(t *testing.T) (*fakeElectrum, *ElectrumBackend) {
	t.Helper()
	f := newFakeElectrum(t)
	host, portStr, err := net.SplitHostPort(f.l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewElectrumBackend(&BackendConfig{
		Type:     BackendTypeElectrum,
		Network:  "testnet",
		Electrum: &ElectrumConfig{Host: host, Port: port},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Disconnect() })
	return f, b
}

func testAddressScript(t *testing.T) ([]byte, string) {
	t.Helper()
	addr, err := btcutil.DecodeAddress(electrumTestAddress, &chaincfg.TestNet3Params)
	if err != nil {
		t.Fatal(err)
	}
	script, err := txscript.PayToAddrScript(addr)
	if err != nil {
		t.Fatal(err)
	}
	return script, addr.String()
}

// testAddressTx builds a transaction whose single input is a coinbase-style
// zero previous hash, so GetTransaction does not fetch previous transactions.
func testAddressTx(t *testing.T, value int64, script []byte) (txid, rawHex string) {
	t.Helper()
	tx := wire.NewMsgTx(2)
	tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{Index: 0xffffffff}, []byte{0x01, 0x02}, nil))
	tx.AddTxOut(wire.NewTxOut(value, script))
	var buf bytes.Buffer
	if err := tx.Serialize(&buf); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	return tx.TxHash().String(), hex.EncodeToString(raw)
}

func testBlockHeaderHex(timestamp uint32) string {
	header := make([]byte, 80)
	binary.LittleEndian.PutUint32(header[68:72], timestamp)
	return hex.EncodeToString(header)
}

func TestElectrumGetAddressInfo(t *testing.T) {
	addr := electrumTestAddress
	validTxID := strings.Repeat("ab", 32)

	t.Run("success", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			switch method {
			case "blockchain.scripthash.get_balance":
				return map[string]interface{}{"confirmed": 5000, "unconfirmed": 250}, nil, true
			case "blockchain.scripthash.get_history":
				return []interface{}{
					map[string]interface{}{"tx_hash": validTxID, "height": 10},
					map[string]interface{}{"tx_hash": strings.Repeat("cd", 32), "height": 0},
				}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressInfo(addr)
		if err != nil {
			t.Fatalf("GetAddressInfo: %v", err)
		}
		want := &api.AddressInfo{
			Address: addr,
			ChainStats: api.ChainStats{
				FundedTxoSum:   5000,
				FundedTxoCount: 1,
				TxCount:        2,
			},
			MempoolStats: api.MempoolStats{
				FundedTxoSum: 250,
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("GetAddressInfo = %+v, want %+v", got, want)
		}
	})

	t.Run("empty history", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			switch method {
			case "blockchain.scripthash.get_balance":
				return map[string]interface{}{"confirmed": 0, "unconfirmed": 0}, nil, true
			case "blockchain.scripthash.get_history":
				return []interface{}{}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressInfo(addr)
		if err != nil {
			t.Fatalf("GetAddressInfo: %v", err)
		}
		want := &api.AddressInfo{Address: addr}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("GetAddressInfo = %+v, want %+v", got, want)
		}
	})

	t.Run("malformed balance", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return map[string]interface{}{"confirmed": "five", "unconfirmed": 0}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressInfo(addr)
		if got != nil {
			t.Fatalf("GetAddressInfo returned %+v on error", got)
		}
		wantErr := "failed to parse balance: json: cannot unmarshal string into Go struct field .confirmed of type int64"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressInfo error = %v, want %q", err, wantErr)
		}
	})

	t.Run("malformed history", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			switch method {
			case "blockchain.scripthash.get_balance":
				return map[string]interface{}{"confirmed": 5000, "unconfirmed": 0}, nil, true
			case "blockchain.scripthash.get_history":
				return []interface{}{map[string]interface{}{"tx_hash": 123, "height": 1}}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressInfo(addr)
		if got != nil {
			t.Fatalf("GetAddressInfo returned %+v on error", got)
		}
		wantPrefix := "failed to parse history: "
		var typeErr *json.UnmarshalTypeError
		if err == nil || !strings.HasPrefix(err.Error(), wantPrefix) || !errors.As(err, &typeErr) || typeErr.Type != reflect.TypeOf("") {
			t.Fatalf("GetAddressInfo error = %v, want prefix %q wrapping a string *json.UnmarshalTypeError", err, wantPrefix)
		}
	})

	t.Run("balance server error", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return nil, &fakeElectrumRPCError{Code: -32000, Message: "balance unavailable"}, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressInfo(addr)
		if got != nil {
			t.Fatalf("GetAddressInfo returned %+v on error", got)
		}
		wantErr := "failed to get balance: electrum error [-32000]: balance unavailable"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressInfo error = %v, want %q", err, wantErr)
		}
	})

	t.Run("history server error", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			switch method {
			case "blockchain.scripthash.get_balance":
				return map[string]interface{}{"confirmed": 5000, "unconfirmed": 0}, nil, true
			case "blockchain.scripthash.get_history":
				return nil, &fakeElectrumRPCError{Code: -32001, Message: "history unavailable"}, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressInfo(addr)
		if got != nil {
			t.Fatalf("GetAddressInfo returned %+v on error", got)
		}
		wantErr := "failed to get history: electrum error [-32001]: history unavailable"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressInfo error = %v, want %q", err, wantErr)
		}
	})
}

func TestElectrumGetAddressBalance(t *testing.T) {
	addr := electrumTestAddress

	t.Run("success", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return map[string]interface{}{"confirmed": 1000, "unconfirmed": -250}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressBalance(addr)
		if err != nil {
			t.Fatalf("GetAddressBalance: %v", err)
		}
		if got != 750 {
			t.Fatalf("GetAddressBalance = %d, want 750", got)
		}
	})

	t.Run("malformed response", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return map[string]interface{}{"confirmed": "five", "unconfirmed": 0}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressBalance(addr)
		if got != 0 {
			t.Fatalf("GetAddressBalance = %d on error, want 0", got)
		}
		wantErr := "failed to parse balance: json: cannot unmarshal string into Go struct field .confirmed of type int64"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressBalance error = %v, want %q", err, wantErr)
		}
	})

	t.Run("server error", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return nil, &fakeElectrumRPCError{Code: -32000, Message: "boom"}, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressBalance(addr)
		if got != 0 {
			t.Fatalf("GetAddressBalance = %d on error, want 0", got)
		}
		wantErr := "electrum error [-32000]: boom"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressBalance error = %v, want %q", err, wantErr)
		}
	})
}

func TestElectrumGetAddressUTXOs(t *testing.T) {
	addr := electrumTestAddress
	txid1 := strings.Repeat("11", 32)
	txid2 := strings.Repeat("22", 32)

	t.Run("success", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.listunspent" {
				return []interface{}{
					map[string]interface{}{"tx_hash": txid1, "tx_pos": 0, "value": 1000, "height": 100},
					map[string]interface{}{"tx_hash": txid2, "tx_pos": 7, "value": 250, "height": 0},
				}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressUTXOs(addr)
		if err != nil {
			t.Fatalf("GetAddressUTXOs: %v", err)
		}
		want := []api.UTXO{
			{
				TxID:  txid1,
				Vout:  0,
				Value: 1000,
				Status: api.Status{
					Confirmed:   true,
					BlockHeight: 100,
				},
			},
			{
				TxID:  txid2,
				Vout:  7,
				Value: 250,
				Status: api.Status{
					Confirmed:   false,
					BlockHeight: 0,
				},
			},
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("GetAddressUTXOs = %+v, want %+v", got, want)
		}
	})

	t.Run("empty list", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.listunspent" {
				return []interface{}{}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressUTXOs(addr)
		if err != nil {
			t.Fatalf("GetAddressUTXOs: %v", err)
		}
		if got == nil || len(got) != 0 {
			t.Fatalf("GetAddressUTXOs = %#v, want empty non-nil slice", got)
		}
	})

	t.Run("malformed response", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.listunspent" {
				return []interface{}{map[string]interface{}{"tx_hash": 123, "tx_pos": 0, "value": 1, "height": 0}}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressUTXOs(addr)
		if got != nil {
			t.Fatalf("GetAddressUTXOs returned %+v on error", got)
		}
		wantPrefix := "failed to parse UTXOs: "
		var typeErr *json.UnmarshalTypeError
		if err == nil || !strings.HasPrefix(err.Error(), wantPrefix) || !errors.As(err, &typeErr) || typeErr.Type != reflect.TypeOf("") {
			t.Fatalf("GetAddressUTXOs error = %v, want prefix %q wrapping a string *json.UnmarshalTypeError", err, wantPrefix)
		}
	})

	t.Run("server error", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.listunspent" {
				return nil, &fakeElectrumRPCError{Code: -32000, Message: "boom"}, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressUTXOs(addr)
		if got != nil {
			t.Fatalf("GetAddressUTXOs returned %+v on error", got)
		}
		wantErr := "electrum error [-32000]: boom"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressUTXOs error = %v, want %q", err, wantErr)
		}
	})

	t.Run("invalid txid", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.listunspent" {
				return []interface{}{
					map[string]interface{}{"tx_hash": "not-a-txid", "tx_pos": 0, "value": 1000, "height": 100},
				}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressUTXOs(addr)
		if got != nil {
			t.Fatalf("GetAddressUTXOs returned %+v on error", got)
		}
		wantErr := "server returned an invalid transaction id"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressUTXOs error = %v, want %q", err, wantErr)
		}
	})
}

func TestElectrumGetTransaction(t *testing.T) {
	script, addr := testAddressScript(t)
	validTxID, rawHex := testAddressTx(t, 4321, script)
	size := len(rawHex) / 2

	wantTx := func(t *testing.T) *api.Transaction {
		t.Helper()
		return &api.Transaction{
			TxID:     validTxID,
			Version:  2,
			Locktime: 0,
			Size:     size,
			Weight:   size * 4,
			Vin: []api.Vin{
				{
					TxID:      strings.Repeat("00", 32),
					Vout:      0xffffffff,
					Scriptsig: "0102",
					Sequence:  0xffffffff,
				},
			},
			Vout: []api.Vout{
				{
					ScriptpubkeyType:    "witness_v0_keyhash",
					ScriptpubkeyAddress: addr,
					Value:               4321,
				},
			},
			Status: api.Status{},
		}
	}

	t.Run("success", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.transaction.get" {
				return rawHex, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetTransaction(validTxID)
		if err != nil {
			t.Fatalf("GetTransaction: %v", err)
		}
		if want := wantTx(t); !reflect.DeepEqual(got, want) {
			t.Fatalf("GetTransaction = %+v, want %+v", got, want)
		}
	})

	t.Run("malformed JSON response", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.transaction.get" {
				return 123, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetTransaction(validTxID)
		if got != nil {
			t.Fatalf("GetTransaction returned %+v on error", got)
		}
		wantErr := "failed to parse transaction hex: json: cannot unmarshal number into Go value of type string"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetTransaction error = %v, want %q", err, wantErr)
		}
	})

	t.Run("server error", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.transaction.get" {
				return nil, &fakeElectrumRPCError{Code: -32000, Message: "tx unavailable"}, true
			}
			return nil, nil, false
		})

		got, err := b.GetTransaction(validTxID)
		if got != nil {
			t.Fatalf("GetTransaction returned %+v on error", got)
		}
		wantErr := "electrum error [-32000]: tx unavailable"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetTransaction error = %v, want %q", err, wantErr)
		}
	})
}

func TestElectrumGetAddressTransactions(t *testing.T) {
	addr := electrumTestAddress
	script, outAddr := testAddressScript(t)
	txid1, raw1 := testAddressTx(t, 4321, script)
	txid2, raw2 := testAddressTx(t, 1000, script)
	size1 := len(raw1) / 2
	size2 := len(raw2) / 2
	const blockTime = int64(1700000000)
	headerHex := testBlockHeaderHex(uint32(blockTime))

	txWant := func(txid string, size int, value api.Satoshi, status api.Status) api.Transaction {
		return api.Transaction{
			TxID:     txid,
			Version:  2,
			Locktime: 0,
			Size:     size,
			Weight:   size * 4,
			Vin: []api.Vin{
				{
					TxID:      strings.Repeat("00", 32),
					Vout:      0xffffffff,
					Scriptsig: "0102",
					Sequence:  0xffffffff,
				},
			},
			Vout: []api.Vout{
				{
					ScriptpubkeyType:    "witness_v0_keyhash",
					ScriptpubkeyAddress: outAddr,
					Value:               value,
				},
			},
			Status: status,
		}
	}

	t.Run("success confirmed and unconfirmed", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			switch method {
			case "blockchain.scripthash.get_history":
				return []interface{}{
					map[string]interface{}{"tx_hash": txid1, "height": 100},
					map[string]interface{}{"tx_hash": txid2, "height": 0},
				}, nil, true
			case "blockchain.transaction.get":
				switch params[0] {
				case txid1:
					return raw1, nil, true
				case txid2:
					return raw2, nil, true
				}
			case "blockchain.block.header":
				if params[0].(float64) == 100 {
					return headerHex, nil, true
				}
			}
			return nil, nil, false
		})

		got, err := b.GetAddressTransactions(addr)
		if err != nil {
			t.Fatalf("GetAddressTransactions: %v", err)
		}
		want := []api.Transaction{
			txWant(txid1, size1, 4321, api.Status{
				Confirmed:   true,
				BlockHeight: 100,
				BlockTime:   blockTime,
			}),
			txWant(txid2, size2, 1000, api.Status{
				Confirmed:   false,
				BlockHeight: 0,
				BlockTime:   0,
			}),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("GetAddressTransactions = %+v, want %+v", got, want)
		}
	})

	t.Run("invalid txid is skipped without fetching", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		const invalidTxID = "not-a-valid-txid"
		failingTxID := strings.Repeat("cd", 32)
		badJSONTxID := strings.Repeat("ef", 32)

		var mu sync.Mutex
		var fetched []string
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			switch method {
			case "blockchain.scripthash.get_history":
				return []interface{}{
					map[string]interface{}{"tx_hash": invalidTxID, "height": 10},
					map[string]interface{}{"tx_hash": failingTxID, "height": 10},
					map[string]interface{}{"tx_hash": badJSONTxID, "height": 10},
					map[string]interface{}{"tx_hash": txid1, "height": 5},
				}, nil, true
			case "blockchain.transaction.get":
				txid := params[0].(string)
				mu.Lock()
				fetched = append(fetched, txid)
				mu.Unlock()
				switch txid {
				case failingTxID:
					return nil, &fakeElectrumRPCError{Code: -5, Message: "unknown transaction"}, true
				case badJSONTxID:
					return 123, nil, true
				case txid1:
					return raw1, nil, true
				}
			case "blockchain.block.header":
				if params[0].(float64) == 5 {
					return headerHex, nil, true
				}
			}
			return nil, nil, false
		})

		got, err := b.GetAddressTransactions(addr)
		if err != nil {
			t.Fatalf("GetAddressTransactions: %v", err)
		}
		want := []api.Transaction{
			txWant(txid1, size1, 4321, api.Status{
				Confirmed:   true,
				BlockHeight: 5,
				BlockTime:   blockTime,
			}),
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("GetAddressTransactions = %+v, want %+v", got, want)
		}
		mu.Lock()
		defer mu.Unlock()
		if strings.Join(fetched, ",") != strings.Join([]string{failingTxID, badJSONTxID, txid1}, ",") {
			t.Fatalf("fetched txids = %v, want failing, malformed, and valid only", fetched)
		}
	})

	t.Run("malformed history", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_history" {
				return []interface{}{map[string]interface{}{"tx_hash": 123, "height": 1}}, nil, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressTransactions(addr)
		if got != nil {
			t.Fatalf("GetAddressTransactions returned %+v on error", got)
		}
		wantPrefix := "failed to parse history: "
		var typeErr *json.UnmarshalTypeError
		if err == nil || !strings.HasPrefix(err.Error(), wantPrefix) || !errors.As(err, &typeErr) || typeErr.Type != reflect.TypeOf("") {
			t.Fatalf("GetAddressTransactions error = %v, want prefix %q wrapping a string *json.UnmarshalTypeError", err, wantPrefix)
		}
	})

	t.Run("history server error", func(t *testing.T) {
		f, b := newAddressTestBackend(t)
		f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
			if method == "blockchain.scripthash.get_history" {
				return nil, &fakeElectrumRPCError{Code: -32000, Message: "history unavailable"}, true
			}
			return nil, nil, false
		})

		got, err := b.GetAddressTransactions(addr)
		if got != nil {
			t.Fatalf("GetAddressTransactions returned %+v on error", got)
		}
		wantErr := "electrum error [-32000]: history unavailable"
		if err == nil || err.Error() != wantErr {
			t.Fatalf("GetAddressTransactions error = %v, want %q", err, wantErr)
		}
	})
}
