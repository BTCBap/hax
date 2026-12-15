package backend

import "testing"

func TestSavedServerMatchesNetwork(t *testing.T) {
	cases := []struct {
		name    string
		server  SavedServer
		network string
		want    bool
	}{
		{
			name:    "explicit mainnet matches mainnet",
			server:  SavedServer{Host: "main.example", Port: 50002, Network: "mainnet"},
			network: "mainnet",
			want:    true,
		},
		{
			name:    "explicit mainnet does not match testnet",
			server:  SavedServer{Host: "main.example", Port: 50002, Network: "mainnet"},
			network: "testnet",
			want:    false,
		},
		{
			name:    "testnet4 alias normalizes",
			server:  SavedServer{Host: "test.example", Port: 40002, Network: "testnet4"},
			network: "testnet",
			want:    true,
		},
		{
			name:    "legacy public mainnet server",
			server:  SavedServer{Host: "ELECTRUM.BLOCKSTREAM.INFO", Port: 50002},
			network: "mainnet",
			want:    true,
		},
		{
			name:    "legacy public testnet server is not mainnet",
			server:  SavedServer{Host: "mempool.space", Port: 40002},
			network: "mainnet",
			want:    false,
		},
		{
			name:    "legacy public testnet server",
			server:  SavedServer{Host: "mempool.space", Port: 40002},
			network: "testnet4",
			want:    true,
		},
		{
			name:    "legacy unknown server is excluded",
			server:  SavedServer{Host: "private.example", Port: 50002},
			network: "mainnet",
			want:    false,
		},
		{
			name:    "unknown network never matches",
			server:  SavedServer{Host: "main.example", Port: 50002, Network: "regtest"},
			network: "regtest",
			want:    false,
		},
		{
			name:    "empty network never matches",
			server:  SavedServer{Host: "electrum.blockstream.info", Port: 50002},
			network: "",
			want:    false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.server.MatchesNetwork(tc.network); got != tc.want {
				t.Fatalf("MatchesNetwork(%q) = %v, want %v", tc.network, got, tc.want)
			}
		})
	}
}

func TestFilterServersForNetworkIsBounded(t *testing.T) {
	servers := make([]SavedServer, 0, 150)
	for i := 0; i < 150; i++ {
		servers = append(servers, SavedServer{
			Name:    "server",
			Host:    "main.example",
			Port:    50002 + i,
			Network: "mainnet",
		})
	}
	servers = append(servers, SavedServer{Name: "test", Host: "test.example", Port: 40002, Network: "testnet"})

	got := FilterServersForNetwork(servers, "mainnet")
	if len(got) != maxFilteredServers {
		t.Fatalf("len = %d, want bounded %d", len(got), maxFilteredServers)
	}
	for _, s := range got {
		if !s.MatchesNetwork("mainnet") {
			t.Fatalf("offered server %+v for mainnet", s)
		}
	}
}
