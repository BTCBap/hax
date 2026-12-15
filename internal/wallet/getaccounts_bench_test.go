package wallet

import (
	"fmt"
	"testing"
)

var benchAccountsSink []AccountData

func BenchmarkGetAccounts(b *testing.B) {
	addresses := make([]AddressData, 0, 2000)
	for i := 0; i < 2000; i++ {
		addresses = append(addresses, AddressData{
			Index:   uint32(i),
			Address: fmt.Sprintf("tb1qaddr%036d", i),
			Path:    fmt.Sprintf("m/84'/1'/0'/0/%d", i),
			Change:  i%2 == 1,
		})
	}
	m := &WalletManager{
		data: &WalletData{
			Name: "bench",
			Accounts: []AccountData{{
				Index:     0,
				Name:      "Default",
				Addresses: addresses,
			}},
		},
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		benchAccountsSink = m.GetAccounts()
	}
}
