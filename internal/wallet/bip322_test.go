package wallet

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

func testBIP322Key(t *testing.T) *btcec.PrivateKey {
	t.Helper()
	keyBytes := make([]byte, 32)
	keyBytes[31] = 1
	privKey, _ := btcec.PrivKeyFromBytes(keyBytes)
	return privKey
}

func testBIP322Addrs(t *testing.T, privKey *btcec.PrivateKey) (wpkh, tr string) {
	t.Helper()
	pubKey := privKey.PubKey().SerializeCompressed()
	wpkhAddr, err := btcutil.NewAddressWitnessPubKeyHash(btcutil.Hash160(pubKey), &chaincfg.MainNetParams)
	if err != nil {
		t.Fatalf("p2wpkh address: %v", err)
	}
	internalKey, err := schnorr.ParsePubKey(schnorr.SerializePubKey(privKey.PubKey()))
	if err != nil {
		t.Fatalf("parse internal key: %v", err)
	}
	outputKey := txscript.ComputeTaprootKeyNoScript(internalKey)
	trAddr, err := btcutil.NewAddressTaproot(schnorr.SerializePubKey(outputKey), &chaincfg.MainNetParams)
	if err != nil {
		t.Fatalf("p2tr address: %v", err)
	}
	return wpkhAddr.EncodeAddress(), trAddr.EncodeAddress()
}

func TestMessageHashVectors(t *testing.T) {
	vectors := []struct {
		message string
		want    string
	}{
		{"", "c90c269c4f8fcbe6880f72a721ddfbf1914268a794cbb21cfafee13770ae19f1"},
		{"Hello World", "f0eb03b1a75ac6d9847f55c624a99169b5dccba2a31f5b23bea77ba270de0a7a"},
	}
	for _, v := range vectors {
		got := MessageHash(v.message)
		if hex.EncodeToString(got[:]) != v.want {
			t.Errorf("MessageHash(%q) = %x, want %s", v.message, got, v.want)
		}
	}
}

func TestBuildTransactionsVectors(t *testing.T) {
	scriptPubKey, err := hex.DecodeString("0014751e76e8199196d454941c45d1b3a323f1433bd6")
	if err != nil {
		t.Fatal(err)
	}
	msgHash := MessageHash("Hello World")
	toSpend, err := buildToSpend(scriptPubKey, msgHash[:])
	if err != nil {
		t.Fatalf("buildToSpend: %v", err)
	}
	const wantToSpend = "2ba405a795faa7983503d69af1824e82389068ad10fc0263f43c2c95b1d2a9c9"
	if got := toSpend.TxHash().String(); got != wantToSpend {
		t.Errorf("to_spend txid = %s, want %s", got, wantToSpend)
	}
	toSign, err := buildToSign(toSpend)
	if err != nil {
		t.Fatalf("buildToSign: %v", err)
	}
	const wantToSign = "65f7b0d5218ffbb56b87818232980fc23a5becc09550469ead3069b85c5c0b2a"
	if got := toSign.TxHash().String(); got != wantToSign {
		t.Errorf("to_sign txid = %s, want %s", got, wantToSign)
	}

	if len(toSpend.TxIn) != 1 || toSpend.TxIn[0].PreviousOutPoint.Index != 0xffffffff {
		t.Fatal("to_spend input does not use the null outpoint")
	}
	if toSpend.Version != 0 || toSpend.LockTime != 0 {
		t.Fatal("to_spend version/locktime must be zero")
	}
	wantScriptSig := append([]byte{txscript.OP_0, txscript.OP_DATA_32}, msgHash[:]...)
	if !bytes.Equal(toSpend.TxIn[0].SignatureScript, wantScriptSig) {
		t.Errorf("to_spend scriptSig = %x, want %x", toSpend.TxIn[0].SignatureScript, wantScriptSig)
	}
	if len(toSign.TxOut) != 1 || !bytes.Equal(toSign.TxOut[0].PkScript, []byte{txscript.OP_RETURN}) {
		t.Fatal("to_sign output must be OP_RETURN with value 0")
	}
	if err := verifyToSignShape(toSpend, toSign); err != nil {
		t.Errorf("verifyToSignShape: %v", err)
	}
}

// TestSignSimpleVectors exercises signatures for the BIP322 reference private
// key (privkey 1) and the derived P2WPKH and P2TR addresses.
func TestSignSimpleVectors(t *testing.T) {
	privKey := testBIP322Key(t)
	wpkh, tr := testBIP322Addrs(t, privKey)
	if wpkh != "bc1qw508d6qejxtdg4y5r3zarvary0c5xw7kv8f3t4" {
		t.Fatalf("unexpected P2WPKH test address %s", wpkh)
	}

	otherKeyBytes := make([]byte, 32)
	otherKeyBytes[31] = 2
	otherKey, _ := btcec.PrivKeyFromBytes(otherKeyBytes)
	otherWPKH, otherTR := testBIP322Addrs(t, otherKey)

	for _, tc := range []struct {
		name    string
		address string
		other   string
	}{
		{"p2wpkh", wpkh, otherWPKH},
		{"p2tr", tr, otherTR},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sig, err := SignSimple(privKey, tc.address, "Hello World")
			if err != nil {
				t.Fatalf("SignSimple: %v", err)
			}
			if err := VerifySimple(tc.address, "Hello World", sig); err != nil {
				t.Fatalf("VerifySimple: %v", err)
			}
			if err := VerifySimple(tc.address, "Hello World!", sig); err == nil {
				t.Fatal("wrong message verified")
			}
			if err := VerifySimple(tc.other, "Hello World", sig); err == nil {
				t.Fatal("wrong address verified")
			}
			if err := VerifySimple(tc.address, "Hello World", sig[:len(sig)-4]); err == nil {
				t.Fatal("truncated signature verified")
			}
			if err := VerifySimple(tc.address, "Hello World", "not base64!!"); err == nil {
				t.Fatal("malformed base64 verified")
			}
			if err := VerifySimple(tc.address, "Hello World", ""); err == nil {
				t.Fatal("empty signature verified")
			}
			if _, err := SignSimple(otherKey, tc.address, "Hello World"); err == nil {
				t.Fatal("signing with a mismatched key succeeded")
			}
		})
	}
}

func TestSignSimpleUnsupportedAddresses(t *testing.T) {
	privKey := testBIP322Key(t)
	pubKey := privKey.PubKey().SerializeCompressed()
	legacy, err := btcutil.NewAddressPubKeyHash(btcutil.Hash160(pubKey), &chaincfg.MainNetParams)
	if err != nil {
		t.Fatal(err)
	}
	p2sh, err := btcutil.NewAddressScriptHash([]byte{0x51}, &chaincfg.MainNetParams)
	if err != nil {
		t.Fatal(err)
	}
	for _, address := range []string{legacy.EncodeAddress(), p2sh.EncodeAddress()} {
		if _, err := SignSimple(privKey, address, "hello"); err == nil ||
			!strings.Contains(err.Error(), "unsupported") {
			t.Errorf("SignSimple(%s) error = %v, want unsupported", address, err)
		}
		if err := VerifySimple(address, "hello", "AQ=="); err == nil ||
			!strings.Contains(err.Error(), "unsupported") {
			t.Errorf("VerifySimple(%s) error = %v, want unsupported", address, err)
		}
	}
}

func TestVerifySimpleRejectsMalformedStacks(t *testing.T) {
	privKey := testBIP322Key(t)
	wpkh, tr := testBIP322Addrs(t, privKey)

	encode := func(w wire.TxWitness) string {
		raw, err := encodeWitnessStack(w)
		if err != nil {
			t.Fatalf("encodeWitnessStack: %v", err)
		}
		return base64.StdEncoding.EncodeToString(raw)
	}

	// P2WPKH needs exactly signature and compressed pubkey.
	if err := VerifySimple(wpkh, "m", encode(wire.TxWitness{{1}, {2}})); err == nil {
		t.Fatal("short P2WPKH witness verified")
	}
	// P2TR simple is key-path only, one signature element.
	if err := VerifySimple(tr, "m", encode(wire.TxWitness{make([]byte, 64), make([]byte, 64)})); err == nil {
		t.Fatal("two-element P2TR witness verified")
	}
	// Explicit SIGHASH_DEFAULT byte is invalid in a 65-byte taproot signature.
	sig65 := make([]byte, 65)
	sig65[64] = 0x00
	if err := VerifySimple(tr, "m", encode(wire.TxWitness{sig65})); err == nil {
		t.Fatal("65-byte SIGHASH_DEFAULT signature verified")
	}
	// Oversized decoded signatures are rejected before parsing.
	big := base64.StdEncoding.EncodeToString(make([]byte, maxBIP322SignatureBytes+1))
	if err := VerifySimple(wpkh, "m", big); err == nil {
		t.Fatal("oversized signature verified")
	}
	// Trailing bytes after the stack are rejected.
	raw, err := encodeWitnessStack(wire.TxWitness{make([]byte, 64)})
	if err != nil {
		t.Fatal(err)
	}
	trailing := base64.StdEncoding.EncodeToString(append(raw, 0x00))
	if err := VerifySimple(tr, "m", trailing); err == nil {
		t.Fatal("witness with trailing bytes verified")
	}
	// Messages are capped at 4 KiB.
	large := strings.Repeat("a", MaxBIP322MessageSize+1)
	if _, err := SignSimple(privKey, wpkh, large); err == nil {
		t.Fatal("oversized message signed")
	}
	if err := VerifySimple(wpkh, large, encode(wire.TxWitness{make([]byte, 64)})); err == nil {
		t.Fatal("oversized message verified")
	}
}
