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
		addr, err := m.GetNewAddress(0)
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
