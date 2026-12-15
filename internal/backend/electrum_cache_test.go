package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"reflect"
	"sync"
	"testing"

	"github.com/BTCBap/hax/internal/api"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

type cacheHistoryEntry struct {
	TxHash string `json:"tx_hash"`
	Height int64  `json:"height"`
}

// cacheScenario is a wallet-like Electrum history: 3 addresses, 5 confirmed
// transactions with 2 inputs each (one touching two addresses), and one
// unconfirmed transaction.
type cacheScenario struct {
	addresses   []string
	history     map[string][]cacheHistoryEntry // scripthash -> history
	rawTxs      map[string]string              // txid -> raw hex
	headerTimes map[int64]int64                // height -> timestamp

	mu sync.Mutex
}

func testnetAddress(t *testing.T, seed byte) (string, []byte) {
	t.Helper()
	hash := make([]byte, 20)
	for i := range hash {
		hash[i] = seed + byte(i)
	}
	addr, err := btcutil.NewAddressWitnessPubKeyHash(hash, &chaincfg.TestNet3Params)
	if err != nil {
		t.Fatal(err)
	}
	script, err := txscript.PayToAddrScript(addr)
	if err != nil {
		t.Fatal(err)
	}
	return addr.EncodeAddress(), script
}

func encodeTx(t *testing.T, tx *wire.MsgTx) (string, string) {
	t.Helper()
	var buf bytes.Buffer
	if err := tx.Serialize(&buf); err != nil {
		t.Fatal(err)
	}
	return tx.TxHash().String(), hex.EncodeToString(buf.Bytes())
}

func headerHexWithTime(ts uint32) string {
	header := make([]byte, 80)
	header[68] = byte(ts)
	header[69] = byte(ts >> 8)
	header[70] = byte(ts >> 16)
	header[71] = byte(ts >> 24)
	return hex.EncodeToString(header)
}

func (s *cacheScenario) addRawTx(t *testing.T, tx *wire.MsgTx) string {
	t.Helper()
	txid, raw := encodeTx(t, tx)
	s.mu.Lock()
	s.rawTxs[txid] = raw
	s.mu.Unlock()
	return txid
}

func (s *cacheScenario) install(f *fakeElectrum) {
	f.setHandler(func(method string, params []interface{}) (interface{}, bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		switch method {
		case "blockchain.scripthash.get_history":
			sh, _ := params[0].(string)
			return append([]cacheHistoryEntry(nil), s.history[sh]...), true
		case "blockchain.transaction.get":
			txid, _ := params[0].(string)
			if raw, ok := s.rawTxs[txid]; ok {
				return raw, true
			}
			return "", true
		case "blockchain.block.header":
			height := int64(params[0].(float64))
			ts, ok := s.headerTimes[height]
			if !ok {
				ts = 1700000000 + height*600
			}
			return headerHexWithTime(uint32(ts)), true
		}
		return nil, false
	})
}

func newCacheScenario(t *testing.T) *cacheScenario {
	t.Helper()
	s := &cacheScenario{
		history:     make(map[string][]cacheHistoryEntry),
		rawTxs:      make(map[string]string),
		headerTimes: make(map[int64]int64),
	}
	addrA, scriptA := testnetAddress(t, 0x11)
	addrB, scriptB := testnetAddress(t, 0x22)
	addrC, _ := testnetAddress(t, 0x33)
	s.addresses = []string{addrA, addrB, addrC}

	b := &ElectrumBackend{config: &BackendConfig{Network: "testnet"}}
	shA, err := b.addressToScriptHash(addrA)
	if err != nil {
		t.Fatal(err)
	}
	shB, err := b.addressToScriptHash(addrB)
	if err != nil {
		t.Fatal(err)
	}
	shC, err := b.addressToScriptHash(addrC)
	if err != nil {
		t.Fatal(err)
	}

	// Two funding transactions per wallet transition, sending 10000 and
	// 20000 satoshis. Unique locktimes and values keep every txid distinct.
	locktime := uint32(1)
	nextFunding := func(value int64) *wire.OutPoint {
		tx := wire.NewMsgTx(2)
		tx.AddTxIn(wire.NewTxIn(&wire.OutPoint{}, nil, nil))
		tx.AddTxOut(wire.NewTxOut(value, scriptA))
		tx.LockTime = locktime
		locktime++
		txid := s.addRawTx(t, tx)
		return &wire.OutPoint{Hash: mustHash(t, txid), Index: 0}
	}

	makeWalletTx := func(outputs []*wire.TxOut) *wire.MsgTx {
		tx := wire.NewMsgTx(2)
		tx.AddTxIn(wire.NewTxIn(nextFunding(10000), nil, nil))
		tx.AddTxIn(wire.NewTxIn(nextFunding(20000), nil, nil))
		for _, out := range outputs {
			tx.AddTxOut(out)
		}
		s.addRawTx(t, tx)
		return tx
	}
	out := func(script []byte, value int64) *wire.TxOut {
		return wire.NewTxOut(value, script)
	}

	tx1 := makeWalletTx([]*wire.TxOut{out(scriptA, 25000)})
	tx2 := makeWalletTx([]*wire.TxOut{out(scriptA, 25000)})
	tx3 := makeWalletTx([]*wire.TxOut{out(scriptA, 25000)})
	tx4 := makeWalletTx([]*wire.TxOut{out(scriptB, 25000)})
	// One transaction paying both A and B; it appears in both histories.
	tx5 := makeWalletTx([]*wire.TxOut{out(scriptA, 10000), out(scriptB, 15000)})
	u1 := makeWalletTx([]*wire.TxOut{out(scriptB, 27000)})

	txid := func(tx *wire.MsgTx) string { return tx.TxHash().String() }
	s.history[shA] = []cacheHistoryEntry{
		{TxHash: txid(tx1), Height: 80},
		{TxHash: txid(tx2), Height: 81},
		{TxHash: txid(tx3), Height: 82},
		{TxHash: txid(tx5), Height: 84},
	}
	s.history[shB] = []cacheHistoryEntry{
		{TxHash: txid(tx4), Height: 83},
		{TxHash: txid(tx5), Height: 84},
	}
	s.history[shC] = []cacheHistoryEntry{
		{TxHash: txid(u1), Height: 0},
	}
	return s
}

func mustHash(t *testing.T, txid string) chainhash.Hash {
	t.Helper()
	var h chainhash.Hash
	if err := h.SetBytes(reverseBytes(t, txid)); err != nil {
		t.Fatal(err)
	}
	return h
}

func reverseBytes(t *testing.T, hexStr string) []byte {
	t.Helper()
	b, err := hex.DecodeString(hexStr)
	if err != nil {
		t.Fatal(err)
	}
	for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
		b[i], b[j] = b[j], b[i]
	}
	return b
}

func sweepAddresses(t *testing.T, f *fakeElectrum, b *ElectrumBackend, addresses []string) (map[string][]api.Transaction, map[string]int) {
	t.Helper()
	f.resetCounts()
	results := make(map[string][]api.Transaction, len(addresses))
	for _, addr := range addresses {
		txs, err := b.GetAddressTransactions(addr)
		if err != nil {
			t.Fatalf("GetAddressTransactions(%s): %v", addr, err)
		}
		results[addr] = txs
	}
	return results, f.requestCounts()
}

func scenarioSignature(t *testing.T, addresses []string, results map[string][]api.Transaction) string {
	t.Helper()
	type item struct {
		Address string
		Txs     []api.Transaction
	}
	items := make([]item, 0, len(addresses))
	for _, addr := range addresses {
		items = append(items, item{Address: addr, Txs: results[addr]})
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func findTx(txs []api.Transaction, txid string) *api.Transaction {
	for i := range txs {
		if txs[i].TxID == txid {
			return &txs[i]
		}
	}
	return nil
}

func TestElectrumSyncRequestCounts(t *testing.T) {
	s := newCacheScenario(t)
	f := newFakeElectrum(t)
	f.tip.Store(100)
	s.install(f)

	b := f.backendForNetwork(t, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	if tip, err := b.SubscribeHeaders(); err != nil || tip != 100 {
		t.Fatalf("SubscribeHeaders = %d, %v; want 100", tip, err)
	}

	results1, counts1 := sweepAddresses(t, f, b, s.addresses)
	results2, counts2 := sweepAddresses(t, f, b, s.addresses)

	t.Logf("sweep1 counts: %v", counts1)
	t.Logf("sweep2 counts: %v", counts2)
	t.Logf("result signature: %s", scenarioSignature(t, s.addresses, results1))

	if !reflect.DeepEqual(results1, results2) {
		t.Fatal("second sweep returned different transactions than the first")
	}

	txsA := results1[s.addresses[0]]
	txsB := results1[s.addresses[1]]
	txsC := results1[s.addresses[2]]
	if len(txsA) != 4 || len(txsB) != 2 || len(txsC) != 1 {
		t.Fatalf("history sizes = %d/%d/%d; want 4/2/1", len(txsA), len(txsB), len(txsC))
	}

	sharedA := txsA[3]
	sharedB := txsB[1]
	if sharedA.TxID != sharedB.TxID {
		t.Fatalf("shared tx ids differ: %s vs %s", sharedA.TxID, sharedB.TxID)
	}
	if sharedA.Fee != 5000 || sharedA.Vin[0].Prevout == nil || sharedA.Vin[0].Prevout.Value != 10000 ||
		sharedA.Vin[1].Prevout == nil || sharedA.Vin[1].Prevout.Value != 20000 {
		t.Fatalf("shared tx fee/prevouts wrong: fee=%d vin=%+v", sharedA.Fee, sharedA.Vin)
	}
	if !sharedA.Status.Confirmed || sharedA.Status.BlockHeight != 84 || sharedA.Status.BlockTime != 1700000000+84*600 {
		t.Fatalf("shared tx status = %+v", sharedA.Status)
	}
	if sharedA.Vout[0].ScriptpubkeyAddress != s.addresses[0] || sharedA.Vout[1].ScriptpubkeyAddress != s.addresses[1] {
		t.Fatalf("shared tx output addresses = %q, %q", sharedA.Vout[0].ScriptpubkeyAddress, sharedA.Vout[1].ScriptpubkeyAddress)
	}

	unconfirmed := txsC[0]
	if unconfirmed.Status.Confirmed || unconfirmed.Status.BlockHeight != 0 || unconfirmed.Fee != 3000 {
		t.Fatalf("unconfirmed tx status/fee = %+v / %d", unconfirmed.Status, unconfirmed.Fee)
	}
}
