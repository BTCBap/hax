package wallet

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

const (
	bip322MessageTag = "BIP0322-signed-message"

	// bip322SigPrefix is the optional prefix used by the newer BIP322
	// revision for simple signatures.
	bip322SigPrefix = "smp"

	// MaxBIP322MessageSize is the largest message accepted for BIP322 signing
	// and verification.
	MaxBIP322MessageSize = 4 * 1024

	maxBIP322SignatureBytes = 1024
	maxBIP322WitnessItems   = 8
	maxBIP322AddressBytes   = 128
)

// errInvalidBIP322Signature is returned for any malformed or rejected simple
// signature so callers see consistent errors for bad input.
var errInvalidBIP322Signature = errors.New("invalid BIP322 signature")

// MessageHash returns the BIP322 tagged hash of message.
func MessageHash(message string) [32]byte {
	hash := chainhash.TaggedHash([]byte(bip322MessageTag), []byte(message))
	return [32]byte(*hash)
}

// decodeBIP322Address decodes a mainnet or testnet address. Only encodings
// supported by hax are accepted and the decoded address must match the network
// it was decoded with.
func decodeBIP322Address(address string) (btcutil.Address, error) {
	if address == "" || len(address) > maxBIP322AddressBytes {
		return nil, fmt.Errorf("invalid address")
	}
	networks := []*chaincfg.Params{&chaincfg.MainNetParams, &TestNet4Params}
	for _, params := range networks {
		addr, err := btcutil.DecodeAddress(address, params)
		if err == nil && addr.IsForNet(params) {
			return addr, nil
		}
	}
	return nil, fmt.Errorf("invalid address")
}

// buildToSpend constructs the BIP322 to_spend transaction that commits to
// messageHash and the address scriptPubKey. The single input spends the
// virtual outpoint 000...000:0xffffffff.
func buildToSpend(scriptPubKey, messageHash []byte) (*wire.MsgTx, error) {
	if len(messageHash) != chainhash.HashSize {
		return nil, fmt.Errorf("invalid BIP322 message hash length %d", len(messageHash))
	}
	if len(scriptPubKey) == 0 {
		return nil, fmt.Errorf("empty BIP322 challenge script")
	}

	scriptSig, err := txscript.NewScriptBuilder().
		AddOp(txscript.OP_0).
		AddData(messageHash).
		Script()
	if err != nil {
		return nil, fmt.Errorf("failed to build BIP322 challenge script: %w", err)
	}

	tx := wire.NewMsgTx(0)
	tx.AddTxIn(&wire.TxIn{
		PreviousOutPoint: wire.OutPoint{Index: 0xffffffff},
		SignatureScript:  scriptSig,
		Sequence:         0,
	})
	tx.AddTxOut(&wire.TxOut{
		Value:    0,
		PkScript: append([]byte(nil), scriptPubKey...),
	})
	tx.LockTime = 0
	return tx, nil
}

// buildToSign constructs the unsigned BIP322 to_sign transaction spending the
// output of toSpend.
func buildToSign(toSpend *wire.MsgTx) (*wire.MsgTx, error) {
	if toSpend == nil || len(toSpend.TxOut) != 1 {
		return nil, fmt.Errorf("invalid BIP322 to_spend transaction")
	}
	tx := wire.NewMsgTx(0)
	tx.AddTxIn(&wire.TxIn{
		PreviousOutPoint: wire.OutPoint{
			Hash:  toSpend.TxHash(),
			Index: 0,
		},
		Sequence: 0,
	})
	tx.AddTxOut(&wire.TxOut{
		Value:    0,
		PkScript: []byte{txscript.OP_RETURN},
	})
	tx.LockTime = 0
	return tx, nil
}

// encodeWitnessStack consensus-encodes a witness stack as a vector of byte
// vectors.
func encodeWitnessStack(witness wire.TxWitness) ([]byte, error) {
	var buf bytes.Buffer
	if err := wire.WriteVarInt(&buf, 0, uint64(len(witness))); err != nil {
		return nil, err
	}
	for _, item := range witness {
		if err := wire.WriteVarBytes(&buf, 0, item); err != nil {
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

// decodeWitnessStack decodes a bounded consensus-encoded witness stack.
func decodeWitnessStack(raw []byte) (wire.TxWitness, error) {
	if len(raw) == 0 || len(raw) > maxBIP322SignatureBytes {
		return nil, errInvalidBIP322Signature
	}
	r := bytes.NewReader(raw)
	count, err := wire.ReadVarInt(r, 0)
	if err != nil || count == 0 || count > maxBIP322WitnessItems {
		return nil, errInvalidBIP322Signature
	}

	witness := make(wire.TxWitness, 0, count)
	for i := uint64(0); i < count; i++ {
		size, err := wire.ReadVarInt(r, 0)
		if err != nil || size > maxBIP322SignatureBytes {
			return nil, errInvalidBIP322Signature
		}
		item := make([]byte, size)
		if _, err := io.ReadFull(r, item); err != nil {
			return nil, errInvalidBIP322Signature
		}
		witness = append(witness, item)
	}
	if r.Len() != 0 {
		return nil, errInvalidBIP322Signature
	}
	return witness, nil
}

// SignSimple creates a BIP322 simple signature for address and message. It
// supports P2WPKH and P2TR (BIP86 key-path) addresses. The returned value is
// the plain base64 encoding of the consensus-encoded witness stack, without
// the "smp" prefix used by newer BIP322 revisions, matching what Sparrow and
// other wallets accept today.
func SignSimple(privKey *btcec.PrivateKey, address, message string) (string, error) {
	if privKey == nil {
		return "", fmt.Errorf("missing private key")
	}
	if len(message) > MaxBIP322MessageSize {
		return "", fmt.Errorf("message is too long (max %d bytes)", MaxBIP322MessageSize)
	}

	addr, err := decodeBIP322Address(address)
	if err != nil {
		return "", err
	}
	scriptPubKey, err := txscript.PayToAddrScript(addr)
	if err != nil {
		return "", fmt.Errorf("failed to build address script: %w", err)
	}

	msgHash := MessageHash(message)
	toSpend, err := buildToSpend(scriptPubKey, msgHash[:])
	if err != nil {
		return "", err
	}
	toSign, err := buildToSign(toSpend)
	if err != nil {
		return "", err
	}

	fetcher := txscript.NewCannedPrevOutputFetcher(scriptPubKey, 0)
	sigHashes := txscript.NewTxSigHashes(toSign, fetcher)

	var witness wire.TxWitness
	switch a := addr.(type) {
	case *btcutil.AddressWitnessPubKeyHash:
		pubKey := privKey.PubKey().SerializeCompressed()
		if !bytes.Equal(btcutil.Hash160(pubKey), a.WitnessProgram()) {
			return "", fmt.Errorf("private key does not match address")
		}
		sig, err := txscript.RawTxInWitnessSignature(
			toSign, sigHashes, 0, 0, scriptPubKey, txscript.SigHashAll, privKey,
		)
		if err != nil {
			return "", fmt.Errorf("failed to sign message: %w", err)
		}
		witness = wire.TxWitness{sig, pubKey}

	case *btcutil.AddressTaproot:
		pubKey := privKey.PubKey()
		internalKey, err := schnorr.ParsePubKey(schnorr.SerializePubKey(pubKey))
		if err != nil {
			return "", fmt.Errorf("failed to normalize taproot internal key: %w", err)
		}
		outputKey := txscript.ComputeTaprootKeyNoScript(internalKey)
		if !bytes.Equal(schnorr.SerializePubKey(outputKey), a.WitnessProgram()) {
			return "", fmt.Errorf("private key does not match address")
		}
		sig, err := txscript.RawTxInTaprootSignature(
			toSign, sigHashes, 0, 0, scriptPubKey, nil,
			txscript.SigHashDefault, privKey,
		)
		if err != nil {
			return "", fmt.Errorf("failed to sign message: %w", err)
		}
		witness = wire.TxWitness{sig}

	default:
		return "", fmt.Errorf("unsupported address type for BIP322 signing")
	}

	encoded, err := encodeWitnessStack(witness)
	if err != nil {
		return "", fmt.Errorf("failed to encode signature: %w", err)
	}
	return base64.StdEncoding.EncodeToString(encoded), nil
}

// decodeBIP322Signature decodes a base64 BIP322 simple signature. An optional
// leading "smp" prefix is stripped only when the remainder is valid base64, so
// plain base64 signatures are always accepted unchanged.
func decodeBIP322Signature(sig string) ([]byte, error) {
	maxLen := base64.StdEncoding.EncodedLen(maxBIP322SignatureBytes)
	if sig == "" || len(sig) > maxLen+len(bip322SigPrefix) {
		return nil, fmt.Errorf("%w: malformed encoding", errInvalidBIP322Signature)
	}
	if strings.ContainsAny(sig, " \t\r\n") {
		return nil, fmt.Errorf("%w: malformed encoding", errInvalidBIP322Signature)
	}
	raw, err := base64.StdEncoding.Strict().DecodeString(sig)
	if err != nil && strings.HasPrefix(sig, bip322SigPrefix) {
		rest := sig[len(bip322SigPrefix):]
		if rest != "" && len(rest) <= maxLen {
			raw, err = base64.StdEncoding.Strict().DecodeString(rest)
		}
	}
	if err != nil || len(raw) == 0 || len(raw) > maxBIP322SignatureBytes {
		return nil, fmt.Errorf("%w: malformed encoding", errInvalidBIP322Signature)
	}
	return raw, nil
}

// VerifySimple verifies a base64-encoded BIP322 simple signature for address
// and message. Both plain base64 signatures and signatures with the newer
// "smp" prefix are accepted. It accepts P2WPKH and P2TR key-path signatures
// and returns nil only when the witness satisfies the address script under
// standard flags.
func VerifySimple(address, message, sigBase64 string) error {
	if len(message) > MaxBIP322MessageSize {
		return fmt.Errorf("message is too long (max %d bytes)", MaxBIP322MessageSize)
	}
	addr, err := decodeBIP322Address(address)
	if err != nil {
		return err
	}
	switch addr.(type) {
	case *btcutil.AddressWitnessPubKeyHash, *btcutil.AddressTaproot:
	default:
		return fmt.Errorf("unsupported address type for BIP322 verification")
	}
	scriptPubKey, err := txscript.PayToAddrScript(addr)
	if err != nil {
		return fmt.Errorf("failed to build address script: %w", err)
	}

	raw, err := decodeBIP322Signature(sigBase64)
	if err != nil {
		return err
	}
	witness, err := decodeWitnessStack(raw)
	if err != nil {
		return err
	}

	switch a := addr.(type) {
	case *btcutil.AddressWitnessPubKeyHash:
		if len(witness) != 2 || len(witness[1]) != 33 {
			return fmt.Errorf("%w: unexpected P2WPKH witness shape", errInvalidBIP322Signature)
		}
		if !bytes.Equal(btcutil.Hash160(witness[1]), a.WitnessProgram()) {
			return fmt.Errorf("%w: public key does not match address", errInvalidBIP322Signature)
		}
		if len(witness[0]) == 0 || witness[0][len(witness[0])-1] != byte(txscript.SigHashAll) {
			return fmt.Errorf("%w: P2WPKH signature must use SIGHASH_ALL", errInvalidBIP322Signature)
		}

	case *btcutil.AddressTaproot:
		if len(witness) != 1 {
			return fmt.Errorf("%w: unexpected P2TR witness shape", errInvalidBIP322Signature)
		}
		switch len(witness[0]) {
		case 64:
			// SIGHASH_DEFAULT has no trailing sighash byte.
		case 65:
			if witness[0][64] != byte(txscript.SigHashAll) {
				return fmt.Errorf("%w: P2TR signature must use SIGHASH_DEFAULT or SIGHASH_ALL", errInvalidBIP322Signature)
			}
		default:
			return fmt.Errorf("%w: unexpected P2TR signature length", errInvalidBIP322Signature)
		}

	default:
		return fmt.Errorf("unsupported address type for BIP322 verification")
	}

	msgHash := MessageHash(message)
	toSpend, err := buildToSpend(scriptPubKey, msgHash[:])
	if err != nil {
		return err
	}
	toSign, err := buildToSign(toSpend)
	if err != nil {
		return err
	}
	toSign.TxIn[0].Witness = witness

	if err := verifyToSignShape(toSpend, toSign); err != nil {
		return err
	}

	fetcher := txscript.NewCannedPrevOutputFetcher(scriptPubKey, 0)
	sigHashes := txscript.NewTxSigHashes(toSign, fetcher)
	engine, err := txscript.NewEngine(
		scriptPubKey, toSign, 0, txscript.StandardVerifyFlags,
		nil, sigHashes, 0, fetcher,
	)
	if err != nil {
		return fmt.Errorf("%w: %v", errInvalidBIP322Signature, err)
	}
	if err := engine.Execute(); err != nil {
		return fmt.Errorf("%w: %v", errInvalidBIP322Signature, err)
	}
	return nil
}

// verifyToSignShape checks the fixed fields required for a BIP322 simple
// to_sign transaction.
func verifyToSignShape(toSpend, toSign *wire.MsgTx) error {
	if toSign == nil || len(toSign.TxIn) != 1 || len(toSign.TxOut) != 1 {
		return fmt.Errorf("%w: invalid to_sign shape", errInvalidBIP322Signature)
	}
	if toSign.Version != 0 || toSign.LockTime != 0 {
		return fmt.Errorf("%w: invalid to_sign version or locktime", errInvalidBIP322Signature)
	}
	in := toSign.TxIn[0]
	if in.PreviousOutPoint.Hash != toSpend.TxHash() || in.PreviousOutPoint.Index != 0 ||
		in.Sequence != 0 || len(in.SignatureScript) != 0 {
		return fmt.Errorf("%w: invalid to_sign input", errInvalidBIP322Signature)
	}
	out := toSign.TxOut[0]
	if out.Value != 0 || !bytes.Equal(out.PkScript, []byte{txscript.OP_RETURN}) {
		return fmt.Errorf("%w: invalid to_sign output", errInvalidBIP322Signature)
	}
	return nil
}
