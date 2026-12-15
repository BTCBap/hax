package wallet

import (
	"strings"
	"testing"
)

func newMessageSigningWallet(t *testing.T, addrType AddressType) (*WalletManager, uint32) {
	t.Helper()
	b := newFundedBackend(&TestNet4Params)
	m, err := NewWalletManager(t.TempDir(), b)
	if err != nil {
		t.Fatal(err)
	}
	const pw = "correct horse battery"
	if err := m.RestoreWalletOnNetwork("w", pw, testMnemonic, "", NetworkTestnet); err != nil {
		t.Fatal(err)
	}
	if err := m.UnlockWallet("w", pw); err != nil {
		t.Fatal(err)
	}
	m.StopBackgroundSync()
	t.Cleanup(m.LockWallet)
	account, err := m.CreateAccount("Signing", addrType, "")
	if err != nil {
		t.Fatal(err)
	}
	return m, account
}

func TestWalletManagerSignMessage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		addrType AddressType
	}{
		{"p2wpkh", AddressTypeSegWitNative},
		{"p2tr", AddressTypeTaproot},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, account := newMessageSigningWallet(t, tc.addrType)
			receive, err := m.GetNewAddress(account)
			if err != nil {
				t.Fatal(err)
			}
			for _, address := range []string{receive} {
				sig, err := m.SignMessage(address, "Hello World")
				if err != nil {
					t.Fatalf("SignMessage(%s): %v", address, err)
				}
				if err := VerifySimple(address, "Hello World", sig); err != nil {
					t.Fatalf("VerifySimple(%s): %v", address, err)
				}
			}

			change, err := m.GetNewChangeAddress(account)
			if err != nil {
				t.Fatal(err)
			}
			sig, err := m.SignMessage(change, "change proof")
			if err != nil {
				t.Fatalf("SignMessage(change): %v", err)
			}
			if err := VerifySimple(change, "change proof", sig); err != nil {
				t.Fatalf("VerifySimple(change): %v", err)
			}

			if _, err := m.SignMessage("bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4", "hi"); err == nil ||
				!strings.Contains(err.Error(), "not found") {
				t.Fatalf("unknown address error = %v", err)
			}
			large := strings.Repeat("x", MaxBIP322MessageSize+1)
			if _, err := m.SignMessage(receive, large); err == nil {
				t.Fatal("oversized message accepted")
			}

			m.LockWallet()
			if _, err := m.SignMessage(receive, "hi"); err == nil ||
				!strings.Contains(err.Error(), "locked") {
				t.Fatalf("locked wallet error = %v", err)
			}
		})
	}
}

func TestWalletManagerSignMessageCapabilities(t *testing.T) {
	t.Run("legacy unsupported", func(t *testing.T) {
		m, account := newMessageSigningWallet(t, AddressTypeLegacy)
		address, err := m.GetNewAddress(account)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := m.SignMessage(address, "hi"); err == nil ||
			!strings.Contains(err.Error(), "unsupported") {
			t.Fatalf("legacy error = %v", err)
		}
	})

	t.Run("hardware needs seed", func(t *testing.T) {
		m, _ := newSignerTestManager(t, NetworkTestnet, AddressTypeSegWitNative, 84, true)
		if _, err := m.SignMessage("tb1qanything", "hi"); err == nil ||
			!strings.Contains(err.Error(), "seed wallet") {
			t.Fatalf("hardware error = %v", err)
		}
	})

	t.Run("multisig unsupported", func(t *testing.T) {
		s := setupMultisigTest(t, 2, 2, MultisigNativeSegwit)
		b := newFundedBackend(&TestNet4Params)
		m, err := NewWalletManager(t.TempDir(), b)
		if err != nil {
			t.Fatal(err)
		}
		const pw = "correct horse battery"
		if err := m.CreateMultisigWalletOnNetwork("ms", pw, 2, s.cosigners, MultisigNativeSegwit, NetworkTestnet); err != nil {
			t.Fatal(err)
		}
		if err := m.UnlockWallet("ms", pw); err != nil {
			t.Fatal(err)
		}
		m.StopBackgroundSync()
		t.Cleanup(m.LockWallet)
		if _, err := m.SignMessage(s.addr, "hi"); err == nil ||
			!strings.Contains(err.Error(), "multisig") {
			t.Fatalf("multisig error = %v", err)
		}
	})
}
