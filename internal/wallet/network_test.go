package wallet

import (
	"strings"
	"testing"
)

func TestValidateAddressForNetwork_Strict(t *testing.T) {
	cases := []struct {
		addr, network string
		ok            bool
	}{
		{"bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", NetworkMainnet, true},
		{"bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", NetworkTestnet, false},
		{"tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx", NetworkTestnet, true},
		{"tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx", NetworkMainnet, false},
		{"1BvBMSEYstWetqTFn5Au4m4GFg7xJaNVN2", NetworkMainnet, true},
		{"1BvBMSEYstWetqTFn5Au4m4GFg7xJaNVN2", NetworkTestnet, false},
		{"mipcBbFg9gMiCh81Kj8tqqdgoZub1ZJRfn", NetworkTestnet, true},
		{"mipcBbFg9gMiCh81Kj8tqqdgoZub1ZJRfn", NetworkMainnet, false},
		{"bcrt1qw508d6qejxtdg4y5r3zarvary0c5xw7kygt080", NetworkTestnet, false},
		{"tb1qw508d6qejxtdg4y5r3zarvary0c5xw7kxpjzsx", "", false},
	}
	for _, c := range cases {
		if err := ValidateAddressForNetwork(c.addr, c.network); (err == nil) != c.ok {
			t.Errorf("%s on %q: err=%v want ok=%v", c.addr, c.network, err, c.ok)
		}
	}
}

func TestExplorerTxURL(t *testing.T) {
	if ExplorerTxURL(NetworkMainnet, "ab") != "https://mempool.space/tx/ab" ||
		ExplorerTxURL(NetworkTestnet, "ab") != "https://mempool.space/testnet4/tx/ab" {
		t.Fatal("bad explorer url")
	}
}

func TestExplorerTxURLWith(t *testing.T) {
	txid := strings.Repeat("ab", 32)
	cases := []struct {
		name     string
		template string
		network  string
		txid     string
		wantURL  string
		wantOK   bool
	}{
		{
			name:    "empty uses mainnet default",
			network: NetworkMainnet,
			txid:    txid,
			wantURL: "https://mempool.space/tx/" + txid,
			wantOK:  true,
		},
		{
			name:    "empty uses testnet default",
			network: NetworkTestnet,
			txid:    txid,
			wantURL: "https://mempool.space/testnet4/tx/" + txid,
			wantOK:  true,
		},
		{
			name:     "off",
			template: "off",
			network:  NetworkMainnet,
			txid:     txid,
			wantOK:   false,
		},
		{
			name:     "self-hosted template",
			template: "https://mempool.example.com/tx/{txid}",
			network:  NetworkMainnet,
			txid:     txid,
			wantURL:  "https://mempool.example.com/tx/" + txid,
			wantOK:   true,
		},
		{
			name:     "http template replaces all placeholders",
			template: "http://localhost:8080/tx/{txid}/raw/{txid}",
			network:  NetworkTestnet,
			txid:     txid,
			wantURL:  "http://localhost:8080/tx/" + txid + "/raw/" + txid,
			wantOK:   true,
		},
		{
			name:     "invalid template falls back to default",
			template: "https://mempool.example.com/no-placeholder",
			network:  NetworkTestnet,
			txid:     txid,
			wantURL:  "https://mempool.space/testnet4/tx/" + txid,
			wantOK:   true,
		},
		{
			name:     "short txid rejected",
			template: "https://mempool.example.com/tx/{txid}",
			network:  NetworkMainnet,
			txid:     "ab",
			wantOK:   false,
		},
		{
			name:     "non-hex txid rejected",
			template: "https://mempool.example.com/tx/{txid}",
			network:  NetworkMainnet,
			txid:     strings.Repeat("zz", 32),
			wantOK:   false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotURL, gotOK := ExplorerTxURLWith(tc.template, tc.network, tc.txid)
			if gotURL != tc.wantURL || gotOK != tc.wantOK {
				t.Fatalf("ExplorerTxURLWith(%q, %q, %q) = (%q, %v), want (%q, %v)",
					tc.template, tc.network, tc.txid, gotURL, gotOK, tc.wantURL, tc.wantOK)
			}
		})
	}
}
