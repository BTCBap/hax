package wallet

import (
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

// labelTestWallet returns an unlocked wallet and three of its addresses.
func labelTestWallet(t *testing.T) (*WalletManager, []string) {
	t.Helper()
	b := newChainBackend(&TestNet4Params)
	m := newBumpTestManager(t, AddressTypeSegWitNative, b)
	var addrs []string
	for i := 0; i < 3; i++ {
		addr, _, err := m.GetAddressByIndex(0, uint32(i))
		if err != nil {
			t.Fatal(err)
		}
		addrs = append(addrs, addr)
	}
	return m, addrs
}

func TestBIP329_ExportInputRecords(t *testing.T) {
	m, addrs := labelTestWallet(t)
	our1, our2, our3 := addrs[0], addrs[1], addrs[2]
	prev1 := strings.Repeat("a1", 32)
	prev2 := strings.Repeat("b2", 32)
	prev3 := strings.Repeat("e5", 32)
	spend1 := strings.Repeat("c3", 32)
	spend2 := strings.Repeat("d4", 32)
	foreign := "tb1qforeign0000000000000000000000000000000"

	if err := m.SetTransactionLabel(prev1, "rent"); err != nil {
		t.Fatal(err)
	}
	if err := m.SetTransactionLabel(prev2, "salary"); err != nil {
		t.Fatal(err)
	}
	if err := m.SetAddressLabel(our1, "cold storage"); err != nil {
		t.Fatal(err)
	}

	// prev1 is cached without Prevout data, so the export resolves its
	// output address from the previous transaction.
	m.cache.SetTransactions([]api.Transaction{
		{TxID: prev1, Vout: []api.Vout{
			{ScriptpubkeyAddress: "bc1qother", Value: 1},
			{ScriptpubkeyAddress: our1, Value: 100_000},
		}},
		{TxID: prev2},
		{TxID: spend2, Vin: []api.Vin{
			{TxID: prev2, Vout: 0, Prevout: &api.Vout{ScriptpubkeyAddress: our2, Value: 50_000}},
		}},
		{TxID: spend1, Vin: []api.Vin{
			{TxID: prev1, Vout: 1},
			{TxID: prev3, Vout: 0, Prevout: &api.Vout{ScriptpubkeyAddress: our3, Value: 10_000}},
			{TxID: prev3, Vout: 1, Prevout: &api.Vout{ScriptpubkeyAddress: foreign, Value: 20_000}},
		}},
	})

	out, err := m.ExportLabelsBIP329()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"type":"tx","ref":"` + prev1 + `","label":"rent"}` + "\n" +
		`{"type":"tx","ref":"` + prev2 + `","label":"salary"}` + "\n" +
		`{"type":"addr","ref":"` + our1 + `","label":"cold storage"}` + "\n" +
		`{"type":"input","ref":"` + spend1 + `:0","label":"cold storage"}` + "\n" +
		`{"type":"input","ref":"` + spend2 + `:0","label":"salary"}` + "\n"
	if out != want {
		t.Fatalf("export:\n%s\nwant:\n%s", out, want)
	}
}

func TestBIP329_ExportInputRecordsNoneForUnlabeled(t *testing.T) {
	m, addrs := labelTestWallet(t)
	prev := strings.Repeat("12", 32)
	spend := strings.Repeat("34", 32)
	m.cache.SetTransactions([]api.Transaction{{
		TxID: spend,
		Vin: []api.Vin{{TxID: prev, Vout: 0, Prevout: &api.Vout{
			ScriptpubkeyAddress: addrs[0], Value: 10_000}}},
	}})
	if _, err := m.ExportLabelsBIP329(); err != ErrNoLabels {
		t.Fatalf("export err = %v, want ErrNoLabels", err)
	}
}

func TestBIP329_ParseInputRef(t *testing.T) {
	txid := strings.Repeat("ab", 32)
	valid := []struct {
		ref  string
		vin  uint32
		want string
	}{
		{txid + ":0", 0, txid},
		{strings.ToUpper(txid) + ":99999", 99999, txid},
		{txid + ":00042", 42, txid},
	}
	for _, tc := range valid {
		gotTx, gotVin, ok := parseInputRef(tc.ref)
		if !ok || gotTx != tc.want || gotVin != tc.vin {
			t.Errorf("parseInputRef(%q) = %q, %d, %v; want %q, %d, true",
				tc.ref, gotTx, gotVin, ok, tc.want, tc.vin)
		}
	}
	invalid := []string{
		"", txid, txid + ":", ":" + "0", txid + ":100000", txid + ":9999999999",
		txid + ":-1", txid + ":+1", txid + ":0:1", txid + ": 0",
		strings.Repeat("gg", 32) + ":0", strings.Repeat("ab", 31) + ":0",
		txid[:63] + ":0",
	}
	for _, ref := range invalid {
		if gotTx, gotVin, ok := parseInputRef(ref); ok {
			t.Errorf("parseInputRef(%q) = %q, %d, true; want false", ref, gotTx, gotVin)
		}
	}
}

func TestBIP329_ImportInputRecordsAddsOnlyNewInfo(t *testing.T) {
	m, addrs := labelTestWallet(t)
	our := addrs[0]
	prev := strings.Repeat("a1", 32)
	spend := strings.Repeat("c3", 32)
	ref := spend + ":0"
	if err := m.SetAddressLabel(our, "savings"); err != nil {
		t.Fatal(err)
	}
	m.cache.SetTransactions([]api.Transaction{{
		TxID: spend,
		Vin: []api.Vin{{TxID: prev, Vout: 0, Prevout: &api.Vout{
			ScriptpubkeyAddress: our, Value: 100_000}}},
	}})

	importLine := func(label string) int {
		t.Helper()
		n, err := m.ImportLabelsBIP329(`{"type":"input","ref":"` + ref + `","label":"` + label + `"}` + "\n")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	loadInputLabels := func() map[string]string {
		t.Helper()
		d, err := m.storage.LoadWallet("w", "correct horse battery")
		if err != nil {
			t.Fatal(err)
		}
		return d.InputLabels
	}

	// Same label as the address: derived on export, so not stored again.
	if n := importLine("  savings  "); n != 1 {
		t.Fatalf("imported %d, want 1", n)
	}
	if got := loadInputLabels(); len(got) != 0 {
		t.Fatalf("redundant input label stored: %v", got)
	}

	// A different label adds info and is persisted.
	if n := importLine("vault"); n != 1 {
		t.Fatalf("imported %d, want 1", n)
	}
	if got := loadInputLabels(); got[ref] != "vault" {
		t.Fatalf("input labels = %v, want %q", got, "vault")
	}
	out, err := m.ExportLabelsBIP329()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `{"type":"input","ref":"`+ref+`","label":"vault"}`) {
		t.Fatalf("explicit input label not exported:\n%s", out)
	}

	// Importing the derived label again removes the explicit override.
	if n := importLine("savings"); n != 1 {
		t.Fatalf("imported %d, want 1", n)
	}
	if got := loadInputLabels(); len(got) != 0 {
		t.Fatalf("explicit input label not cleared: %v", got)
	}
	out, err = m.ExportLabelsBIP329()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `{"type":"input","ref":"`+ref+`","label":"savings"}`) {
		t.Fatalf("derived input label not exported:\n%s", out)
	}
}

func TestBIP329_ImportInputRecordsSkipsUnknownAndMalformed(t *testing.T) {
	m, addrs := labelTestWallet(t)
	our := addrs[0]
	prev := strings.Repeat("a1", 32)
	spend := strings.Repeat("c3", 32)
	foreignSpend := strings.Repeat("d4", 32)
	unknown := strings.Repeat("99", 32)
	m.cache.SetTransactions([]api.Transaction{
		{TxID: spend, Vin: []api.Vin{{TxID: prev, Vout: 0, Prevout: &api.Vout{
			ScriptpubkeyAddress: our, Value: 100_000}}}},
		{TxID: foreignSpend, Vin: []api.Vin{{TxID: prev, Vout: 0, Prevout: &api.Vout{
			ScriptpubkeyAddress: "tb1qforeign", Value: 100_000}}}},
	})
	in := `{"type":"input","ref":"` + spend + `:0"}` + "\n" +
		`{"type":"input","ref":"` + spend + `:0","label":"   "}` + "\n" +
		`{"type":"input","ref":"` + spend + `:1","label":"out of range"}` + "\n" +
		`{"type":"input","ref":"` + unknown + `:0","label":"unknown tx"}` + "\n" +
		`{"type":"input","ref":"` + foreignSpend + `:0","label":"foreign"}` + "\n" +
		`{"type":"input","ref":"` + spend + `:100000","label":"too high"}` + "\n" +
		`{"type":"input","ref":"nonsense","label":"bad ref"}` + "\n"
	n, err := m.ImportLabelsBIP329(in)
	if err != nil || n != 0 {
		t.Fatalf("imported %d, %v; want 0", n, err)
	}
	if _, err := m.ExportLabelsBIP329(); err != ErrNoLabels {
		t.Fatalf("export err = %v, want ErrNoLabels", err)
	}
}

func TestBIP329_InputRecordsRoundTrip(t *testing.T) {
	src, addrs := labelTestWallet(t)
	our1, our2 := addrs[0], addrs[1]
	prev1 := strings.Repeat("a1", 32)
	prev2 := strings.Repeat("b2", 32)
	spend := strings.Repeat("c3", 32)
	if err := src.SetAddressLabel(our1, "cold"); err != nil {
		t.Fatal(err)
	}
	if err := src.SetTransactionLabel(prev2, "payroll"); err != nil {
		t.Fatal(err)
	}
	spendTx := api.Transaction{
		TxID: spend,
		Vin: []api.Vin{
			{TxID: prev1, Vout: 0, Prevout: &api.Vout{ScriptpubkeyAddress: our1, Value: 100_000}},
			{TxID: prev2, Vout: 1, Prevout: &api.Vout{ScriptpubkeyAddress: our2, Value: 50_000}},
		},
	}
	src.cache.SetTransactions([]api.Transaction{spendTx})
	if n, err := src.ImportLabelsBIP329(
		`{"type":"input","ref":"` + spend + `:1","label":"bonus"}` + "\n"); err != nil || n != 1 {
		t.Fatalf("explicit import = %d, %v", n, err)
	}

	out1, err := src.ExportLabelsBIP329()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out1, `{"type":"input","ref":"`+spend+`:0","label":"cold"}`) ||
		!strings.Contains(out1, `{"type":"input","ref":"`+spend+`:1","label":"bonus"}`) {
		t.Fatalf("export missing input records:\n%s", out1)
	}

	dst, dstAddrs := labelTestWallet(t)
	if dstAddrs[0] != our1 || dstAddrs[1] != our2 {
		t.Fatalf("restored addresses differ: %v", dstAddrs)
	}
	dst.cache.SetTransactions([]api.Transaction{spendTx})
	if _, err := dst.ImportLabelsBIP329(out1); err != nil {
		t.Fatal(err)
	}
	out2, err := dst.ExportLabelsBIP329()
	if err != nil {
		t.Fatal(err)
	}
	if out2 != out1 {
		t.Fatalf("round trip changed export:\nfirst:\n%s\nsecond:\n%s", out1, out2)
	}
}

func TestGetSpentCoinLabelPrecedence(t *testing.T) {
	m, addrs := labelTestWallet(t)
	our := addrs[0]
	prev := strings.Repeat("a1", 32)
	spend := strings.Repeat("c3", 32)
	m.cache.SetTransactions([]api.Transaction{{
		TxID: spend,
		Vin: []api.Vin{{TxID: prev, Vout: 0, Prevout: &api.Vout{
			ScriptpubkeyAddress: our, Value: 100_000}}},
	}})
	if got := m.GetSpentCoinLabel(spend, 0, prev, our); got != "" {
		t.Fatalf("unlabeled coin = %q, want empty", got)
	}
	if err := m.SetTransactionLabel(prev, "rent"); err != nil {
		t.Fatal(err)
	}
	if got := m.GetSpentCoinLabel(spend, 0, prev, our); got != "rent" {
		t.Fatalf("transaction label = %q, want rent", got)
	}
	if err := m.SetAddressLabel(our, "savings"); err != nil {
		t.Fatal(err)
	}
	if got := m.GetSpentCoinLabel(spend, 0, prev, our); got != "savings" {
		t.Fatalf("address label = %q, want savings", got)
	}
	if _, err := m.ImportLabelsBIP329(
		`{"type":"input","ref":"` + spend + `:0","label":"vault"}` + "\n"); err != nil {
		t.Fatal(err)
	}
	if got := m.GetSpentCoinLabel(spend, 0, prev, our); got != "vault" {
		t.Fatalf("input label = %q, want vault", got)
	}
}
