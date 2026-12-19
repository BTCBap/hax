package wallet

import (
	"encoding/csv"
	"fmt"
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/api"
)

func parseKoinlyCSV(t *testing.T, out string) [][]string {
	t.Helper()
	r := csv.NewReader(strings.NewReader(out))
	r.FieldsPerRecord = 10
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("CSV did not parse: %v\n%s", err, out)
	}
	if len(rows) == 0 {
		t.Fatal("CSV has no header")
	}
	wantHeader := []string{
		"Date", "Sent Amount", "Sent Currency", "Received Amount", "Received Currency",
		"Fee Amount", "Fee Currency", "Label", "Description", "TxHash",
	}
	if len(rows[0]) != len(wantHeader) {
		t.Fatalf("header has %d fields, want %d", len(rows[0]), len(wantHeader))
	}
	for i, want := range wantHeader {
		if rows[0][i] != want {
			t.Fatalf("header[%d] = %q, want %q", i, rows[0][i], want)
		}
	}
	return rows
}

func TestExportKoinly_EscapesLabelsAndNeutralizesFormulas(t *testing.T) {
	m, addr := labelWallet(t)
	if m.data.TransactionLabels == nil {
		m.data.TransactionLabels = make(map[string]string)
	}

	cases := []struct {
		name      string
		label     string
		wantDescr string
	}{
		{"newline", "first line\nsecond line", "first line\nsecond line"},
		{"carriage return", "carriage\rreturn", "carriage\rreturn"},
		{"comma", "food, rent", "food, rent"},
		{"double quote", `the "best" coffee`, `the "best" coffee`},
		{"formula equals", "=SUM(A1:A2)", "'=SUM(A1:A2)"},
		{"formula plus", "+cmd|' /C calc'!A0", "'+cmd|' /C calc'!A0"},
		{"formula minus", "-2+3", "'-2+3"},
		{"formula at", "@SUM(1,2)", "'@SUM(1,2)"},
		{"leading tab", "\tformula", "'\tformula"},
		{"leading carriage return", "\rcmd", "'\rcmd"},
		{"unicode", "café ☕ 日本語", "café ☕ 日本語"},
		{"empty", "", ""},
	}

	txs := make([]api.Transaction, 0, len(cases))
	origin := addr
	for i, tc := range cases {
		txid := fmt.Sprintf("tx-%02d", i)
		m.data.TransactionLabels[txid] = tc.label
		txs = append(txs, api.Transaction{
			TxID:   txid,
			Vout:   []api.Vout{{ScriptpubkeyAddress: origin, Value: api.Satoshi(100_000_000)}},
			Status: api.Status{Confirmed: true, BlockTime: 1_700_000_000},
		})
	}

	out, err := m.ExportKoinly(txs)
	if err != nil {
		t.Fatalf("ExportKoinly: %v", err)
	}
	rows := parseKoinlyCSV(t, out)
	if len(rows) != len(cases)+1 {
		t.Fatalf("got %d CSV rows, want %d (header + %d transactions)", len(rows), len(cases)+1, len(cases))
	}
	for i, tc := range cases {
		row := rows[i+1]
		if len(row) != 10 {
			t.Fatalf("%s: row has %d fields, want 10", tc.name, len(row))
		}
		if row[8] != tc.wantDescr {
			t.Errorf("%s: description = %q, want %q", tc.name, row[8], tc.wantDescr)
		}
		if row[9] != fmt.Sprintf("tx-%02d", i) {
			t.Errorf("%s: txhash = %q", tc.name, row[9])
		}
		if row[3] != "1.00000000" {
			t.Errorf("%s: received amount = %q, want 1.00000000", tc.name, row[3])
		}
	}
}

func TestExportKoinly_FormatsExactBTCAmounts(t *testing.T) {
	m, addr := labelWallet(t)

	txs := []api.Transaction{
		{
			TxID:   "max-supply",
			Vout:   []api.Vout{{ScriptpubkeyAddress: addr, Value: api.MaxMoney}},
			Status: api.Status{Confirmed: true, BlockTime: 1_700_000_000},
		},
		{
			TxID:   "one-sat",
			Vout:   []api.Vout{{ScriptpubkeyAddress: addr, Value: 1}},
			Status: api.Status{Confirmed: true, BlockTime: 1_700_000_000},
		},
	}

	out, err := m.ExportKoinly(txs)
	if err != nil {
		t.Fatalf("ExportKoinly: %v", err)
	}
	rows := parseKoinlyCSV(t, out)
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if got := rows[1][3]; got != "21000000.00000000" {
		t.Errorf("max supply received amount = %q, want 21000000.00000000", got)
	}
	if got := rows[1][4]; got != "BTC" {
		t.Errorf("max supply received currency = %q, want BTC", got)
	}
	if got := rows[2][3]; got != "0.00000001" {
		t.Errorf("1 sat received amount = %q, want 0.00000001", got)
	}
}
