package backend

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
	addresses    []string
	scripthashes map[string]string              // address -> scripthash
	history      map[string][]cacheHistoryEntry // scripthash -> history
	rawTxs       map[string]string              // txid -> raw hex
	headerTimes  map[int64]int64                // height -> timestamp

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
	binary.LittleEndian.PutUint32(header[68:], ts)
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
	f.setHandler(func(method string, params []interface{}) (interface{}, *fakeElectrumRPCError, bool) {
		s.mu.Lock()
		defer s.mu.Unlock()
		switch method {
		case "blockchain.scripthash.get_history":
			sh, _ := params[0].(string)
			return append([]cacheHistoryEntry(nil), s.history[sh]...), nil, true
		case "blockchain.transaction.get":
			txid, _ := params[0].(string)
			if raw, ok := s.rawTxs[txid]; ok {
				return raw, nil, true
			}
			return "", nil, true
		case "blockchain.block.header":
			height := int64(params[0].(float64))
			ts, ok := s.headerTimes[height]
			if !ok {
				ts = 1700000000 + height*600
			}
			return headerHexWithTime(uint32(ts)), nil, true // #nosec G115 -- test fixture header timestamps fit in uint32
		}
		return nil, nil, false
	})
}

func newCacheScenario(t *testing.T) *cacheScenario {
	t.Helper()
	s := &cacheScenario{
		scripthashes: make(map[string]string),
		history:      make(map[string][]cacheHistoryEntry),
		rawTxs:       make(map[string]string),
		headerTimes:  make(map[int64]int64),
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
	s.scripthashes[addrA] = shA
	s.scripthashes[addrB] = shB
	s.scripthashes[addrC] = shC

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

	wantCounts1 := map[string]int{
		"blockchain.scripthash.get_history": 3,
		"blockchain.transaction.get":        18,
		"blockchain.block.header":           5,
	}
	wantCounts2 := map[string]int{
		"blockchain.scripthash.get_history": 3,
	}
	if !reflect.DeepEqual(counts1, wantCounts1) {
		t.Fatalf("sweep1 counts = %v; want %v", counts1, wantCounts1)
	}
	if !reflect.DeepEqual(counts2, wantCounts2) {
		t.Fatalf("sweep2 counts = %v; want %v", counts2, wantCounts2)
	}
	const wantSignature = "cd99250a6be30b65e9eadbc8aacbd4bc6db629c799d9196c627aa0c11198c250"
	if got := scenarioSignature(t, s.addresses, results1); got != wantSignature {
		t.Fatalf("result signature = %s; want unchanged %s", got, wantSignature)
	}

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

func TestElectrumCacheUnconfirmedStatusUpdates(t *testing.T) {
	s := newCacheScenario(t)
	f := newFakeElectrum(t)
	f.tip.Store(100)
	s.install(f)
	b := f.backendForNetwork(t, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SubscribeHeaders(); err != nil {
		t.Fatal(err)
	}

	addrC := s.addresses[2]
	shC := s.scripthashes[addrC]
	s.mu.Lock()
	u1 := s.history[shC][0].TxHash
	s.mu.Unlock()

	results1, _ := sweepAddresses(t, f, b, []string{addrC})
	if tx := findTx(results1[addrC], u1); tx == nil || tx.Status.Confirmed {
		t.Fatalf("first sweep tx = %+v; want unconfirmed", tx)
	}

	// The transaction confirms while the raw transaction bytes stay cached.
	s.mu.Lock()
	s.history[shC][0].Height = 90
	s.mu.Unlock()

	f.resetCounts()
	txs, err := b.GetAddressTransactions(addrC)
	if err != nil {
		t.Fatal(err)
	}
	counts := f.requestCounts()
	if counts["blockchain.scripthash.get_history"] != 1 || counts["blockchain.transaction.get"] != 0 ||
		counts["blockchain.block.header"] != 1 {
		t.Fatalf("counts after confirmation = %v", counts)
	}
	tx := findTx(txs, u1)
	if tx == nil || !tx.Status.Confirmed || tx.Status.BlockHeight != 90 ||
		tx.Status.BlockTime != 1700000000+90*600 {
		t.Fatalf("confirmed status = %+v", tx)
	}
	if tx.Fee != 3000 || tx.Vin[0].Prevout == nil || tx.Vin[0].Prevout.Value != 10000 {
		t.Fatalf("cached tx lost fee/prevout fields: %+v", tx)
	}
}

func TestElectrumCacheRecentHeaderRefetched(t *testing.T) {
	s := newCacheScenario(t)
	f := newFakeElectrum(t)
	f.tip.Store(100)
	s.install(f)
	b := f.backendForNetwork(t, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SubscribeHeaders(); err != nil {
		t.Fatal(err)
	}

	// Keep only two confirmed transactions: height 94 is 6 below tip 100
	// (settled), height 95 is within 6 of tip (reorg window).
	addrA := s.addresses[0]
	shA := s.scripthashes[addrA]
	s.mu.Lock()
	tx94 := s.history[shA][0].TxHash
	tx95 := s.history[shA][1].TxHash
	s.history[shA] = []cacheHistoryEntry{
		{TxHash: tx94, Height: 94},
		{TxHash: tx95, Height: 95},
	}
	s.history[s.scripthashes[s.addresses[1]]] = nil
	s.history[s.scripthashes[s.addresses[2]]] = nil
	old94 := int64(1700000000 + 94*600)
	old95 := int64(1700000000 + 95*600)
	s.headerTimes[94] = old94
	s.headerTimes[95] = old95
	s.mu.Unlock()

	results1, counts1 := sweepAddresses(t, f, b, []string{addrA})
	if counts1["blockchain.block.header"] != 2 {
		t.Fatalf("first sweep header counts = %v; want 2", counts1)
	}
	if tx := findTx(results1[addrA], tx94); tx == nil || tx.Status.BlockTime != old94 {
		t.Fatalf("first sweep settled tx = %+v", tx)
	}
	if tx := findTx(results1[addrA], tx95); tx == nil || tx.Status.BlockTime != old95 {
		t.Fatalf("first sweep recent tx = %+v", tx)
	}

	// Change the server timestamps: only the recent header is fetched again.
	new94 := old94 + 111
	new95 := old95 + 222
	s.mu.Lock()
	s.headerTimes[94] = new94
	s.headerTimes[95] = new95
	s.mu.Unlock()

	results2, counts2 := sweepAddresses(t, f, b, []string{addrA})
	if counts2["blockchain.block.header"] != 1 || counts2["blockchain.transaction.get"] != 0 ||
		counts2["blockchain.scripthash.get_history"] != 1 {
		t.Fatalf("second sweep counts = %v; want history 1, block.header 1, transaction.get 0", counts2)
	}
	if tx := findTx(results2[addrA], tx94); tx == nil || tx.Status.BlockTime != old94 {
		t.Fatalf("settled header was refetched or changed: %+v", tx)
	}
	if tx := findTx(results2[addrA], tx95); tx == nil || tx.Status.BlockTime != new95 {
		t.Fatalf("recent header was not refreshed: %+v", tx)
	}
}

func TestElectrumCacheUnknownTipDoesNotCacheHeaders(t *testing.T) {
	s := newCacheScenario(t)
	f := newFakeElectrum(t)
	f.tip.Store(100)
	s.install(f)
	b := f.backendForNetwork(t, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	// No SubscribeHeaders: the backend does not know the tip.
	addrA := s.addresses[0]
	results1, counts1 := sweepAddresses(t, f, b, []string{addrA})
	results2, counts2 := sweepAddresses(t, f, b, []string{addrA})
	if len(results1[addrA]) != 4 || len(results2[addrA]) != 4 {
		t.Fatalf("history sizes = %d/%d; want 4/4", len(results1[addrA]), len(results2[addrA]))
	}
	if counts1["blockchain.block.header"] != 4 || counts2["blockchain.block.header"] != 4 {
		t.Fatalf("header counts with unknown tip = %v / %v; want 4 / 4", counts1, counts2)
	}
	if counts2["blockchain.transaction.get"] != 0 {
		t.Fatalf("second sweep transaction.get = %d; want 0", counts2["blockchain.transaction.get"])
	}
}

func TestElectrumCacheReturnsCopies(t *testing.T) {
	s := newCacheScenario(t)
	f := newFakeElectrum(t)
	f.tip.Store(100)
	s.install(f)
	b := f.backendForNetwork(t, "testnet")
	if err := b.Connect(); err != nil {
		t.Fatal(err)
	}
	if _, err := b.SubscribeHeaders(); err != nil {
		t.Fatal(err)
	}
	addrA := s.addresses[0]
	first, err := b.GetAddressTransactions(addrA)
	if err != nil {
		t.Fatal(err)
	}
	mutated, err := b.GetAddressTransactions(addrA)
	if err != nil {
		t.Fatal(err)
	}
	mutated[0].Fee = 999999
	mutated[0].Status.BlockHeight = 1
	mutated[0].Vout[0].Value = 1
	if mutated[0].Vin[0].Prevout != nil {
		mutated[0].Vin[0].Prevout.Value = 1
	}
	third, err := b.GetAddressTransactions(addrA)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, third) {
		t.Fatal("mutating a returned transaction changed later results")
	}
}

func TestElectrumCacheBound(t *testing.T) {
	b := &ElectrumBackend{}
	for i := 0; i < maxTxCacheEntries+100; i++ {
		b.storeTxHex(fmt.Sprintf("%064x", i), "00")
	}
	b.cacheMu.Lock()
	txEntries := len(b.txHexCache)
	b.cacheMu.Unlock()
	if txEntries > maxTxCacheEntries {
		t.Fatalf("tx cache entries = %d; cap %d", txEntries, maxTxCacheEntries)
	}

	b.subMu.Lock()
	b.lastTip = int64(maxHeaderCacheEntries + 1000)
	b.subMu.Unlock()
	for i := 1; i <= maxHeaderCacheEntries+100; i++ {
		b.storeHeaderTime(int64(i), 1700000000+int64(i))
	}
	b.cacheMu.Lock()
	headerEntries := len(b.headerTimeCache)
	b.cacheMu.Unlock()
	if headerEntries > maxHeaderCacheEntries {
		t.Fatalf("header cache entries = %d; cap %d", headerEntries, maxHeaderCacheEntries)
	}
}

func TestElectrumCacheIsolatedPerBackend(t *testing.T) {
	s1 := newCacheScenario(t)
	f1 := newFakeElectrum(t)
	f1.tip.Store(100)
	s1.install(f1)
	b1 := f1.backendForNetwork(t, "testnet")
	if err := b1.Connect(); err != nil {
		t.Fatal(err)
	}
	if _, err := b1.SubscribeHeaders(); err != nil {
		t.Fatal(err)
	}
	addrA := s1.addresses[0]
	addrB := s1.addresses[1]
	results1, err := b1.GetAddressTransactions(addrA)
	if err != nil {
		t.Fatal(err)
	}
	sharedID := results1[3].TxID

	s2 := newCacheScenario(t)
	f2 := newFakeElectrum(t)
	f2.tip.Store(100)
	s2.headerTimes[84] = 1700000123
	s2.install(f2)
	b2 := f2.backendForNetwork(t, "testnet")
	if err := b2.Connect(); err != nil {
		t.Fatal(err)
	}
	if _, err := b2.SubscribeHeaders(); err != nil {
		t.Fatal(err)
	}
	f2.resetCounts()
	results2, err := b2.GetAddressTransactions(addrB)
	if err != nil {
		t.Fatal(err)
	}
	counts2 := f2.requestCounts()
	if counts2["blockchain.transaction.get"] == 0 || counts2["blockchain.block.header"] == 0 {
		t.Fatalf("second backend reused another server's cache: %v", counts2)
	}
	tx := findTx(results2, sharedID)
	if tx == nil || tx.Status.BlockTime != 1700000123 {
		t.Fatalf("second backend tx = %+v; want timestamp from its own server", tx)
	}
}
