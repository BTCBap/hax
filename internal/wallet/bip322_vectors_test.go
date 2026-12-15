package wallet

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/txscript"
)

// Vectors from bitcoin/bips bip-0322/basic-test-vectors.json, embedded here
// so tests do not depend on files outside the repository.
type bip322TxHashVector struct {
	message    string
	address    string
	messageHex string
	toSpendID  string
	toSignID   string
}

var officialBIP322TxHashVectors = []bip322TxHashVector{
	{
		message:    "",
		address:    "bc1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l",
		messageHex: "c90c269c4f8fcbe6880f72a721ddfbf1914268a794cbb21cfafee13770ae19f1",
		toSpendID:  "c5680aa69bb8d860bf82d4e9cd3504b55dde018de765a91bb566283c545a99a7",
		toSignID:   "1e9654e951a5ba44c8604c4de6c67fd78a27e81dcadcfe1edf638ba3aaebaed6",
	},
	{
		message:    "Hello World",
		address:    "bc1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l",
		messageHex: "f0eb03b1a75ac6d9847f55c624a99169b5dccba2a31f5b23bea77ba270de0a7a",
		toSpendID:  "b79d196740ad5217771c1098fc4a4b51e0535c32236c71f1ea4d61a2d603352b",
		toSignID:   "88737ae86f2077145f93cc4b153ae9a1cb8d56afa511988c149c5c8c9d93bddf",
	},
	{
		message:    "UTF-8 support: \u00f6\u00e4\u00fc\u00e9\u00e0\u00e8 \u6d4b\u8bd5\u6587\u672c \U0001F604",
		address:    "bc1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l",
		messageHex: "43936b237ea38c7794eb5d755e0d220b6db92ebfc5c8f482759d22b1286376d7",
		toSpendID:  "c8f4f525fe8afb1bc09b44175bd2096f079c98425e8a1be676b712add1fb62f0",
		toSignID:   "8f488e06b89eafd019ec528109eafaf7f1d1811fd617aa1eeb9658f1c1be6586",
	},
}

type bip322SimpleVector struct {
	message    string
	address    string
	wif        string
	typ        string
	signatures []string
}

// P2WSH multisig entries from the official file are skipped because hax only
// supports P2WPKH and P2TR simple signatures.
var officialBIP322SimpleVectors = []bip322SimpleVector{
	{
		message: "",
		address: "bc1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l",
		wif:     "L3VFeEujGtevx9w18HD1fhRbCH67Az2dpCymeRE1SoPK6XQtaN2k",
		typ:     "p2wpkh",
		signatures: []string{
			"smpAkcwRAIgM2gBAQqvZX15ZiysmKmQpDrG83avLIT492QBzLnQIxYCIBaTpOaD20qRlEylyxFSeEA2ba9YOixpX8z46TSDtS40ASECx/EgAxlkQpQ9hYjgGu6EBCPMVPwVIVJqO4XCsMvViHI=",
			"smpAkgwRQIhAPkJ1Q4oYS0htvyuSFHLxRQpFAY56b70UvE7Dxazen0ZAiAtZfFz1S6T6I23MWI2lK/pcNTWncuyL8UL+oMdydVgzAEhAsfxIAMZZEKUPYWI4BruhAQjzFT8FSFSajuFwrDL1Yhy",
		},
	},
	{
		message: "Hello World",
		address: "bc1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l",
		wif:     "L3VFeEujGtevx9w18HD1fhRbCH67Az2dpCymeRE1SoPK6XQtaN2k",
		typ:     "p2wpkh",
		signatures: []string{
			"smpAkcwRAIgZRfIY3p7/DoVTty6YZbWS71bc5Vct9p9Fia83eRmw2QCICK/ENGfwLtptFluMGs2KsqoNSk89pO7F29zJLUx9a/sASECx/EgAxlkQpQ9hYjgGu6EBCPMVPwVIVJqO4XCsMvViHI=",
			"smpAkgwRQIhAOzyynlqt93lOKJr+wmmxIens//zPzl9tqIOua93wO6MAiBi5n5EyAcPScOjf1lAqIUIQtr3zKNeavYabHyR8eGhowEhAsfxIAMZZEKUPYWI4BruhAQjzFT8FSFSajuFwrDL1Yhy",
		},
	},
	{
		message: "No prefix fallback",
		address: "bc1pss0zhytly75awhm6x2hhvd5lnzv3vssgrf9axfheq8ldyzn88ges79fler",
		wif:     "KyrSGCFPhqZMjCe5fNTYddiLMp4tMj4gLKuJ26TsB2rvr1VJGPbt",
		typ:     "p2tr",
		signatures: []string{
			"AUCJYOwOjxYAvatTAGYaVlNXBVyFuc4MwNQkOuK2tl8xhfKDONd0NjfYyNSYcRqeCp8hsAnCEPHAVEkO9h6vbQ/R",
		},
	},
}

func TestOfficialBIP322TxHashVectors(t *testing.T) {
	for _, v := range officialBIP322TxHashVectors {
		hash := MessageHash(v.message)
		if got := hex.EncodeToString(hash[:]); got != v.messageHex {
			t.Errorf("message %q: message hash = %s, want %s", v.message, got, v.messageHex)
		}
		addr, err := decodeBIP322Address(v.address)
		if err != nil {
			t.Fatalf("address %s: %v", v.address, err)
		}
		scriptPubKey, err := txscript.PayToAddrScript(addr)
		if err != nil {
			t.Fatalf("script for %s: %v", v.address, err)
		}
		toSpend, err := buildToSpend(scriptPubKey, hash[:])
		if err != nil {
			t.Fatalf("build to_spend: %v", err)
		}
		if got := toSpend.TxHash().String(); got != v.toSpendID {
			t.Errorf("message %q: to_spend txid = %s, want %s", v.message, got, v.toSpendID)
		}
		toSign, err := buildToSign(toSpend)
		if err != nil {
			t.Fatalf("build to_sign: %v", err)
		}
		if got := toSign.TxHash().String(); got != v.toSignID {
			t.Errorf("message %q: to_sign txid = %s, want %s", v.message, got, v.toSignID)
		}
	}
}

func TestOfficialBIP322SimpleVectors(t *testing.T) {
	for _, v := range officialBIP322SimpleVectors {
		wif, err := btcutil.DecodeWIF(v.wif)
		if err != nil {
			t.Fatalf("decode WIF for %s: %v", v.address, err)
		}
		if got := bip322AddressFromKey(t, wif.PrivKey, v.typ); got != v.address {
			t.Fatalf("%s address = %s, want %s", v.typ, got, v.address)
		}

		plainSigs := make(map[string]bool, len(v.signatures))
		for _, sig := range v.signatures {
			if err := VerifySimple(v.address, v.message, sig); err != nil {
				t.Errorf("%s message %q: verify listed signature: %v", v.typ, v.message, err)
			}
			plain := strings.TrimPrefix(sig, bip322SigPrefix)
			plainSigs[plain] = true
			if err := VerifySimple(v.address, v.message, plain); err != nil {
				t.Errorf("%s message %q: verify unprefixed signature: %v", v.typ, v.message, err)
			}
		}

		if v.typ != "p2wpkh" {
			continue
		}
		signed, err := SignSimple(wif.PrivKey, v.address, v.message)
		if err != nil {
			t.Fatalf("p2wpkh message %q: sign: %v", v.message, err)
		}
		if strings.HasPrefix(signed, bip322SigPrefix) {
			t.Errorf("p2wpkh message %q: SignSimple returned smp prefix", v.message)
		}
		if !plainSigs[signed] {
			t.Errorf("p2wpkh message %q: signature %s does not match any official vector", v.message, signed)
		}
	}
}

func TestVerifySimplePrefixHandling(t *testing.T) {
	vector := officialBIP322SimpleVectors[0]
	plain := strings.TrimPrefix(vector.signatures[0], bip322SigPrefix)

	if err := VerifySimple(vector.address, vector.message, plain); err != nil {
		t.Errorf("plain signature rejected: %v", err)
	}
	if err := VerifySimple(vector.address, vector.message, bip322SigPrefix+plain); err != nil {
		t.Errorf("smp-prefixed signature rejected: %v", err)
	}

	overlong := strings.Repeat("A", base64.StdEncoding.EncodedLen(maxBIP322SignatureBytes)+len(bip322SigPrefix)+1)
	bad := []string{
		bip322SigPrefix,
		bip322SigPrefix + "!",
		bip322SigPrefix + "not-valid-base64!!!",
		bip322SigPrefix + overlong,
		overlong,
	}
	for _, sig := range bad {
		if err := VerifySimple(vector.address, vector.message, sig); !errors.Is(err, errInvalidBIP322Signature) {
			t.Errorf("signature %.20q: err = %v, want %v", sig, err, errInvalidBIP322Signature)
		}
	}
}

func bip322AddressFromKey(t *testing.T, privKey *btcec.PrivateKey, typ string) string {
	t.Helper()
	switch typ {
	case "p2wpkh":
		addr, err := btcutil.NewAddressWitnessPubKeyHash(
			btcutil.Hash160(privKey.PubKey().SerializeCompressed()), &chaincfg.MainNetParams,
		)
		if err != nil {
			t.Fatalf("p2wpkh address: %v", err)
		}
		return addr.EncodeAddress()
	case "p2tr":
		internalKey, err := schnorr.ParsePubKey(schnorr.SerializePubKey(privKey.PubKey()))
		if err != nil {
			t.Fatalf("parse internal key: %v", err)
		}
		outputKey := txscript.ComputeTaprootKeyNoScript(internalKey)
		addr, err := btcutil.NewAddressTaproot(schnorr.SerializePubKey(outputKey), &chaincfg.MainNetParams)
		if err != nil {
			t.Fatalf("p2tr address: %v", err)
		}
		return addr.EncodeAddress()
	default:
		t.Fatalf("unexpected address type %q", typ)
		return ""
	}
}
