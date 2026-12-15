package backend

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/api"
	"github.com/btcsuite/btcd/wire"
)

const addressMethodsTestAddr = "tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx"

func assertMalformedJSONError(t *testing.T, err error, prefix, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error starting with %q, got nil", prefix)
	}
	if !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("error = %q, want prefix %q", err, prefix)
	}
	var typeErr *json.UnmarshalTypeError
	if !errors.As(err, &typeErr) {
		t.Fatalf("error = %v, want wrapped *json.UnmarshalTypeError", err)
	}
	if !strings.HasSuffix(typeErr.Field, field) {
		t.Fatalf("UnmarshalTypeError field = %q, want suffix %q", typeErr.Field, field)
	}
}

func fakeBackendForNetwork(t *testing.T, f *fakeElectrum, network string) *ElectrumBackend {
	t.Helper()
	host, portStr, err := net.SplitHostPort(f.l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewElectrumBackend(&BackendConfig{
		Type: BackendTypeElectrum, Network: network,
		Electrum: &ElectrumConfig{Host: host, Port: port},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Disconnect() })
	return b
}

func makeSimpleRawTx(t *testing.T) (txid, rawHex string, size, weight int) {
	t.Helper()
	msgTx := wire.NewMsgTx(2)
	msgTx.LockTime = 42
	msgTx.AddTxIn(&wire.TxIn{
		PreviousOutPoint: wire.OutPoint{},
		Sequence:         0xffffffff,
	})
	msgTx.AddTxOut(&wire.TxOut{Value: 5000})
	var buf bytes.Buffer
	if err := msgTx.Serialize(&buf); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	return msgTx.TxHash().String(), hex.EncodeToString(raw), len(raw), msgTx.SerializeSizeStripped()*3 + len(raw)
}

// addressDataResponder answers the blockchain.scripthash.* queries with fixed
// data and checks that each request carries wantHash as its only parameter.
func addressDataResponder(txid, rawHex, wantHash string) func(string, []interface{}) (interface{}, map[string]interface{}, bool) {
	badParams := map[string]interface{}{"code": -1, "message": "bad params"}
	hasHash := func(params []interface{}) bool {
		return len(params) == 1 && params[0] == wantHash
	}
	return func(method string, params []interface{}) (interface{}, map[string]interface{}, bool) {
		switch method {
		case "blockchain.scripthash.get_balance":
			if !hasHash(params) {
				return nil, badParams, true
			}
			return map[string]interface{}{"confirmed": 150000, "unconfirmed": 25000}, nil, true
		case "blockchain.scripthash.get_history":
			if !hasHash(params) {
				return nil, badParams, true
			}
			return []map[string]interface{}{{"tx_hash": txid, "height": 0}}, nil, true
		case "blockchain.scripthash.listunspent":
			if !hasHash(params) {
				return nil, badParams, true
			}
			return []map[string]interface{}{{"tx_hash": txid, "tx_pos": 3, "value": 42000, "height": 7}}, nil, true
		case "blockchain.transaction.get":
			return rawHex, nil, true
		}
		return nil, nil, false
	}
}

func TestElectrumGetAddressInfo_Success(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}

	info, err := b.GetAddressInfo(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressInfo error: %v", err)
	}
	want := &api.AddressInfo{
		Address: addressMethodsTestAddr,
		ChainStats: api.ChainStats{
			FundedTxoCount: 1,
			FundedTxoSum:   150000,
			TxCount:        1,
		},
		MempoolStats: api.MempoolStats{
			FundedTxoSum: 25000,
		},
	}
	if !reflect.DeepEqual(info, want) {
		t.Fatalf("GetAddressInfo = %+v, want %+v", info, want)
	}
}

func TestElectrumGetAddressInfo_MalformedJSON(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}

	t.Run("balance", func(t *testing.T) {
		f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return map[string]interface{}{"confirmed": "oops"}, nil, true
			}
			return nil, nil, false
		})
		_, err := b.GetAddressInfo(addressMethodsTestAddr)
		const want = "failed to parse balance: json: cannot unmarshal string into Go struct field .confirmed of type int64"
		if err == nil || err.Error() != want {
			t.Fatalf("GetAddressInfo error = %v, want %q", err, want)
		}
	})

	t.Run("history", func(t *testing.T) {
		f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
			switch method {
			case "blockchain.scripthash.get_balance":
				return map[string]interface{}{"confirmed": 1, "unconfirmed": 0}, nil, true
			case "blockchain.scripthash.get_history":
				return []map[string]interface{}{{"tx_hash": 123, "height": 1}}, nil, true
			}
			return nil, nil, false
		})
		_, err := b.GetAddressInfo(addressMethodsTestAddr)
		assertMalformedJSONError(t, err, "failed to parse history: ", "tx_hash")
	})
}

func TestElectrumGetAddressInfo_ServerError(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	serverErr := map[string]interface{}{"code": -32000, "message": "boom"}

	t.Run("balance", func(t *testing.T) {
		f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
			if method == "blockchain.scripthash.get_balance" {
				return nil, serverErr, true
			}
			return nil, nil, false
		})
		_, err := b.GetAddressInfo(addressMethodsTestAddr)
		const want = "failed to get balance: electrum error [-32000]: boom"
		if err == nil || err.Error() != want {
			t.Fatalf("GetAddressInfo error = %v, want %q", err, want)
		}
	})

	t.Run("history", func(t *testing.T) {
		f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
			switch method {
			case "blockchain.scripthash.get_balance":
				return map[string]interface{}{"confirmed": 1, "unconfirmed": 0}, nil, true
			case "blockchain.scripthash.get_history":
				return nil, serverErr, true
			}
			return nil, nil, false
		})
		_, err := b.GetAddressInfo(addressMethodsTestAddr)
		const want = "failed to get history: electrum error [-32000]: boom"
		if err == nil || err.Error() != want {
			t.Fatalf("GetAddressInfo error = %v, want %q", err, want)
		}
	})
}

func TestElectrumGetAddressInfo_Reconnects(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if b.IsConnected() {
		t.Fatal("backend should start disconnected")
	}

	info, err := b.GetAddressInfo(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressInfo error: %v", err)
	}
	if !b.IsConnected() {
		t.Fatal("backend did not reconnect")
	}
	if info.Address != addressMethodsTestAddr || info.ChainStats.FundedTxoSum != 150000 || info.ChainStats.TxCount != 1 {
		t.Fatalf("unexpected info: %+v", info)
	}
}

func TestElectrumGetAddressBalance_Success(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}

	balance, err := b.GetAddressBalance(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressBalance error: %v", err)
	}
	if balance != api.Satoshi(175000) {
		t.Fatalf("GetAddressBalance = %d, want 175000", balance)
	}
}

func TestElectrumGetAddressBalance_MalformedJSON(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
		if method == "blockchain.scripthash.get_balance" {
			return map[string]interface{}{"confirmed": "oops"}, nil, true
		}
		return nil, nil, false
	})

	_, err := b.GetAddressBalance(addressMethodsTestAddr)
	const want = "failed to parse balance: json: cannot unmarshal string into Go struct field .confirmed of type int64"
	if err == nil || err.Error() != want {
		t.Fatalf("GetAddressBalance error = %v, want %q", err, want)
	}
}

func TestElectrumGetAddressBalance_ServerError(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
		if method == "blockchain.scripthash.get_balance" {
			return nil, map[string]interface{}{"code": -32000, "message": "boom"}, true
		}
		return nil, nil, false
	})

	_, err := b.GetAddressBalance(addressMethodsTestAddr)
	const want = "electrum error [-32000]: boom"
	if err == nil || err.Error() != want {
		t.Fatalf("GetAddressBalance error = %v, want %q", err, want)
	}
}

func TestElectrumGetAddressBalance_Reconnects(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if b.IsConnected() {
		t.Fatal("backend should start disconnected")
	}

	balance, err := b.GetAddressBalance(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressBalance error: %v", err)
	}
	if !b.IsConnected() {
		t.Fatal("backend did not reconnect")
	}
	if balance != api.Satoshi(175000) {
		t.Fatalf("GetAddressBalance = %d, want 175000", balance)
	}
}

func TestElectrumGetAddressUTXOs_Success(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}

	utxos, err := b.GetAddressUTXOs(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressUTXOs error: %v", err)
	}
	want := []api.UTXO{{
		TxID:  txid,
		Vout:  3,
		Value: 42000,
		Status: api.Status{
			Confirmed:   true,
			BlockHeight: 7,
		},
	}}
	if !reflect.DeepEqual(utxos, want) {
		t.Fatalf("GetAddressUTXOs = %+v, want %+v", utxos, want)
	}
}

func TestElectrumGetAddressUTXOs_MalformedJSON(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
		if method == "blockchain.scripthash.listunspent" {
			return []map[string]interface{}{{"tx_hash": 123}}, nil, true
		}
		return nil, nil, false
	})

	_, err := b.GetAddressUTXOs(addressMethodsTestAddr)
	assertMalformedJSONError(t, err, "failed to parse UTXOs: ", "tx_hash")
}

func TestElectrumGetAddressUTXOs_ServerError(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
		if method == "blockchain.scripthash.listunspent" {
			return nil, map[string]interface{}{"code": -32000, "message": "boom"}, true
		}
		return nil, nil, false
	})

	_, err := b.GetAddressUTXOs(addressMethodsTestAddr)
	const want = "electrum error [-32000]: boom"
	if err == nil || err.Error() != want {
		t.Fatalf("GetAddressUTXOs error = %v, want %q", err, want)
	}
}

func TestElectrumGetAddressUTXOs_Reconnects(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if b.IsConnected() {
		t.Fatal("backend should start disconnected")
	}

	utxos, err := b.GetAddressUTXOs(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressUTXOs error: %v", err)
	}
	if !b.IsConnected() {
		t.Fatal("backend did not reconnect")
	}
	if len(utxos) != 1 || utxos[0].TxID != txid || utxos[0].Vout != 3 || utxos[0].Value != 42000 {
		t.Fatalf("unexpected utxos: %+v", utxos)
	}
}

func TestElectrumGetAddressTransactions_Success(t *testing.T) {
	txid, rawHex, size, weight := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}

	txs, err := b.GetAddressTransactions(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressTransactions error: %v", err)
	}
	want := []api.Transaction{{
		TxID:     txid,
		Version:  2,
		Locktime: 42,
		Size:     size,
		Weight:   weight,
		Vin: []api.Vin{{
			TxID:     strings.Repeat("0", 64),
			Vout:     0,
			Sequence: 0xffffffff,
		}},
		Vout: []api.Vout{{
			ScriptpubkeyType: "nonstandard",
			Value:            5000,
		}},
	}}
	if !reflect.DeepEqual(txs, want) {
		t.Fatalf("GetAddressTransactions = %+v, want %+v", txs, want)
	}
}

func TestElectrumGetAddressTransactions_MalformedJSON(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
		if method == "blockchain.scripthash.get_history" {
			return []map[string]interface{}{{"tx_hash": 123, "height": 0}}, nil, true
		}
		return nil, nil, false
	})

	_, err := b.GetAddressTransactions(addressMethodsTestAddr)
	assertMalformedJSONError(t, err, "failed to parse history: ", "tx_hash")
}

func TestElectrumGetAddressTransactions_ServerError(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	f.setResponder(func(method string, _ []interface{}) (interface{}, map[string]interface{}, bool) {
		if method == "blockchain.scripthash.get_history" {
			return nil, map[string]interface{}{"code": -32000, "message": "boom"}, true
		}
		return nil, nil, false
	})

	_, err := b.GetAddressTransactions(addressMethodsTestAddr)
	const want = "electrum error [-32000]: boom"
	if err == nil || err.Error() != want {
		t.Fatalf("GetAddressTransactions error = %v, want %q", err, want)
	}
}

func TestElectrumGetAddressTransactions_Reconnects(t *testing.T) {
	txid, rawHex, _, _ := makeSimpleRawTx(t)
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	wantHash, err := b.addressToScriptHash(addressMethodsTestAddr)
	if err != nil {
		t.Fatal(err)
	}
	f.setResponder(addressDataResponder(txid, rawHex, wantHash))
	if b.IsConnected() {
		t.Fatal("backend should start disconnected")
	}

	txs, err := b.GetAddressTransactions(addressMethodsTestAddr)
	if err != nil {
		t.Fatalf("GetAddressTransactions error: %v", err)
	}
	if !b.IsConnected() {
		t.Fatal("backend did not reconnect")
	}
	if len(txs) != 1 || txs[0].TxID != txid || txs[0].Version != 2 || txs[0].Locktime != 42 {
		t.Fatalf("unexpected txs: %+v", txs)
	}
}

func TestElectrumAddressMethods_InvalidAddressErrorUnwrapped(t *testing.T) {
	f := newFakeElectrum(t)
	b := fakeBackendForNetwork(t, f, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	const bad = "not-a-bitcoin-address"
	_, addrErr := b.addressToScriptHash(bad)
	if addrErr == nil {
		t.Fatal("expected invalid address error")
	}
	if !strings.Contains(addrErr.Error(), "failed to decode address") {
		t.Fatalf("unexpected address error: %v", addrErr)
	}
	checks := []struct {
		name string
		call func() error
	}{
		{"GetAddressInfo", func() error { _, err := b.GetAddressInfo(bad); return err }},
		{"GetAddressBalance", func() error { _, err := b.GetAddressBalance(bad); return err }},
		{"GetAddressUTXOs", func() error { _, err := b.GetAddressUTXOs(bad); return err }},
		{"GetAddressTransactions", func() error { _, err := b.GetAddressTransactions(bad); return err }},
	}
	for _, c := range checks {
		if err := c.call(); err == nil || err.Error() != addrErr.Error() {
			t.Fatalf("%s error = %v, want %q", c.name, err, addrErr.Error())
		}
	}
}
