package wallet

import (
	"bytes"
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/ur"
)

// TestExportDescriptorHardwareMatchesSoftware: a watch-only wallet from
// the account xpub exports the same descriptor as the seed it came from,
// including the receive and change paths.
func TestExportDescriptorHardwareMatchesSoftware(t *testing.T) {
	for _, network := range []string{NetworkTestnet, NetworkMainnet} {
		for _, tt := range signerTestTypes {
			sw, _ := newSignerTestManager(t, network, tt.addr, tt.purpose, false)
			hw, _ := newSignerTestManager(t, network, tt.addr, tt.purpose, true)
			want, err := sw.ExportDescriptor(0)
			if err != nil {
				t.Fatal(err)
			}
			got, err := hw.ExportDescriptor(0)
			if err != nil {
				t.Fatal(err)
			}
			if got != want {
				t.Errorf("%s %s:\n hw %s\n sw %s", network, tt.name, got, want)
			}
			if !strings.Contains(got, "/<0;1>/*)") {
				t.Errorf("%s %s: %s has no receive/change range", network, tt.name, got)
			}
		}
	}
}

// TestExportDescriptorPerAccount uses wallets with several accounts to check
// that the text, UR and bundle exports each follow the chosen account.
func TestExportDescriptorPerAccount(t *testing.T) {
	m, err := NewWalletManager(t.TempDir(), newFundedBackend(&TestNet4Params))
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

	if _, err := m.CreateAccount("Native", AddressTypeSegWitNative, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateAccount("Legacy", AddressTypeLegacy, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.CreateAccount("Custom", AddressTypeSegWitNative, "m/84'/1'/5'"); err != nil {
		t.Fatal(err)
	}

	all, err := m.ExportAllDescriptors()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Fatalf("got %d descriptors, want 3", len(all))
	}
	seen := make(map[string]uint32, len(all))
	for i, ad := range all {
		if ad.Index != uint32(i) {
			t.Errorf("entry %d index = %d, want %d", i, ad.Index, i)
		}
		want, err := m.ExportDescriptor(uint32(i))
		if err != nil {
			t.Fatal(err)
		}
		if ad.Descriptor != want {
			t.Errorf("account %d descriptor = %q, want %q", i, ad.Descriptor, want)
		}
		if prev, ok := seen[ad.Descriptor]; ok {
			t.Errorf("accounts %d and %d share descriptor", prev, i)
		}
		seen[ad.Descriptor] = uint32(i)
	}
	if all[0].Name != "Native" || all[0].AddressType != "segwit_native" {
		t.Errorf("account 0 metadata = %+v", all[0])
	}
	if all[1].Name != "Legacy" || all[1].AddressType != "legacy" {
		t.Errorf("account 1 metadata = %+v", all[1])
	}
	if !strings.Contains(all[0].Descriptor, "/84h/1h/0h]") {
		t.Errorf("account 0 descriptor lacks origin 0h: %s", all[0].Descriptor)
	}
	if !strings.Contains(all[1].Descriptor, "/44h/1h/1h]") {
		t.Errorf("account 1 descriptor lacks origin 1h: %s", all[1].Descriptor)
	}
	if !strings.Contains(all[2].Descriptor, "/84h/1h/5h]") {
		t.Errorf("custom account descriptor lacks origin 5h: %s", all[2].Descriptor)
	}

	ur0, err := m.ExportDescriptorUR()
	if err != nil {
		t.Fatal(err)
	}
	ur0Account, err := m.ExportDescriptorURForAccount(0)
	if err != nil {
		t.Fatal(err)
	}
	if ur0 != ur0Account {
		t.Fatal("ExportDescriptorUR no longer matches account 0")
	}
	ur1, err := m.ExportDescriptorURForAccount(1)
	if err != nil {
		t.Fatal(err)
	}
	if ur1 == ur0 {
		t.Fatal("account 1 UR equals account 0 UR")
	}

	fp, err := m.wallet.GetMasterFingerprintHex()
	if err != nil {
		t.Fatal(err)
	}
	xpub1, err := m.wallet.GetExtendedPublicKey(1, AddressTypeLegacy)
	if err != nil {
		t.Fatal(err)
	}
	info1, err := m.xpubToKeyInfo(xpub1, fp+"/44h/1h/1h", fp, "")
	if err != nil {
		t.Fatal(err)
	}
	wantUR1, err := ur.EncodeDescriptorAsUR(ur.DescriptorInfo{
		ScriptType: "pkh",
		Keys:       []ur.KeyInfo{info1},
		Network:    1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ur1 != wantUR1 {
		t.Fatalf("account 1 UR does not encode account 1:\n got %s\nwant %s", ur1, wantUR1)
	}
	payload1, err := ur.DecodeSinglePart(strings.TrimPrefix(ur1, "ur:crypto-output/"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(payload1, info1.PublicKey) || !bytes.Contains(payload1, info1.ChainCode) {
		t.Fatal("account 1 UR payload lacks account 1 key material")
	}
	// Origin components [44h, 1h, 1h] encode as [44,true,1,true,1,true].
	originAccount1 := []byte{0x86, 0x18, 0x2c, 0xf5, 0x01, 0xf5, 0x01, 0xf5}
	if !bytes.Contains(payload1, originAccount1) {
		t.Fatal("account 1 UR payload lacks account 1 origin path")
	}

	ur2, err := m.ExportDescriptorURForAccount(2)
	if err != nil {
		t.Fatal(err)
	}
	xpub2, err := m.wallet.GetExtendedPublicKeyAtPath("m/84'/1'/5'")
	if err != nil {
		t.Fatal(err)
	}
	info2, err := m.xpubToKeyInfo(xpub2, fp+"/84h/1h/5h", fp, "")
	if err != nil {
		t.Fatal(err)
	}
	wantUR2, err := ur.EncodeDescriptorAsUR(ur.DescriptorInfo{
		ScriptType: "wpkh",
		Keys:       []ur.KeyInfo{info2},
		Network:    1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ur2 != wantUR2 {
		t.Fatalf("custom account UR does not encode its path:\n got %s\nwant %s", ur2, wantUR2)
	}

	if _, err := m.ExportDescriptorURForAccount(3); err == nil {
		t.Fatal("out-of-range account UR did not fail")
	}

	m.LockWallet()
	if _, err := m.ExportAllDescriptors(); err == nil {
		t.Fatal("ExportAllDescriptors succeeded while locked")
	}
}

func TestExportAllDescriptorsSingleAccount(t *testing.T) {
	m, _ := newSignerTestManager(t, NetworkTestnet, AddressTypeSegWitNative, 84, false)
	all, err := m.ExportAllDescriptors()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("got %d descriptors, want 1", len(all))
	}
	want, err := m.ExportDescriptor(0)
	if err != nil {
		t.Fatal(err)
	}
	if all[0].Index != 0 || all[0].Descriptor != want {
		t.Fatalf("single-account bundle = %+v, want descriptor %q", all[0], want)
	}
}

func TestExportAllDescriptorsMultisig(t *testing.T) {
	cos := testMultiCosigners(t, MultisigNativeSegwit)
	config := &MultisigWalletConfig{
		M:          2,
		N:          len(cos),
		ScriptType: int(MultisigNativeSegwit),
		Cosigners:  cos,
	}
	m := walletFromMultisigConfig(t, "multi-export", config)
	all, err := m.ExportAllDescriptors()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("got %d descriptors, want 1", len(all))
	}
	want, err := m.ExportDescriptor(0)
	if err != nil {
		t.Fatal(err)
	}
	if all[0].Descriptor != want || all[0].Name == "" {
		t.Fatalf("multisig bundle = %+v, want descriptor %q", all[0], want)
	}
}
