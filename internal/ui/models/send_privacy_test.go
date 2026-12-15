package models

import (
	"bytes"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/wallet"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/psbt"
	"github.com/btcsuite/btcd/txscript"
	"github.com/btcsuite/btcd/wire"
)

func privacyTestAddr(t *testing.T, kind string, seed byte) string {
	t.Helper()
	params := &wallet.TestNet4Params
	var addr btcutil.Address
	var err error
	switch kind {
	case "p2wpkh":
		addr, err = btcutil.NewAddressWitnessPubKeyHash(bytes.Repeat([]byte{seed}, 20), params)
	case "p2pkh":
		addr, err = btcutil.NewAddressPubKeyHash(bytes.Repeat([]byte{seed}, 20), params)
	case "p2tr":
		addr, err = btcutil.NewAddressTaproot(bytes.Repeat([]byte{seed}, 32), params)
	default:
		t.Fatalf("unknown address kind %q", kind)
	}
	if err != nil {
		t.Fatalf("build %s address: %v", kind, err)
	}
	return addr.EncodeAddress()
}

type privacyTestOut struct {
	addr  string
	value int64
}

func privacyTestPacket(t *testing.T, outputs []privacyTestOut) *psbt.Packet {
	t.Helper()
	tx := wire.NewMsgTx(2)
	for _, out := range outputs {
		addr, err := btcutil.DecodeAddress(out.addr, &wallet.TestNet4Params)
		if err != nil {
			t.Fatalf("decode %s: %v", out.addr, err)
		}
		script, err := txscript.PayToAddrScript(addr)
		if err != nil {
			t.Fatalf("script for %s: %v", out.addr, err)
		}
		tx.AddTxOut(wire.NewTxOut(out.value, script))
	}
	return &psbt.Packet{UnsignedTx: tx}
}

func newPrivacyReview(t *testing.T, result *wallet.PSBTResult, accounts []wallet.AddressData, recipients []Recipient, width, height int) SendModel {
	t.Helper()
	mock := NewMockWalletManager()
	mock.GetNetworkFn = func() string { return wallet.NetworkTestnet }
	mock.GetAccountsFn = func() []wallet.AccountData {
		return []wallet.AccountData{{Addresses: accounts}}
	}
	m := NewSendModel(mock, 0, nil)
	m.step = SendStepPreviewLoading
	m.recipients = recipients
	updated := asSendModel(t, mustUpdate(t, m, tea.WindowSizeMsg{Width: width, Height: height}))
	return asSendModel(t, mustUpdate(t, updated, TxPreviewMsg{Result: result}))
}

func mustUpdate(t *testing.T, m SendModel, msg tea.Msg) screenModel {
	t.Helper()
	next, _ := m.Update(msg)
	return next
}

func TestSendReview_PrivacyShowsCommonInputWarning(t *testing.T) {
	ownA := privacyTestAddr(t, "p2wpkh", 1)
	ownB := privacyTestAddr(t, "p2wpkh", 2)
	change := privacyTestAddr(t, "p2wpkh", 3)
	payee := privacyTestAddr(t, "p2wpkh", 4)

	result := &wallet.PSBTResult{
		Fee: 1_000, IntendedFee: 1_000, Change: 50_000, HasChange: true,
		ChangeAddress: change, VSize: 141,
		SelectedUTXOs: []wallet.UTXOWithPath{
			{UTXO: api.UTXO{Value: 100_000, Status: api.Status{Confirmed: true}}, Address: ownA},
			{UTXO: api.UTXO{Value: 70_000, Status: api.Status{Confirmed: true}}, Address: ownB},
		},
		Packet: privacyTestPacket(t, []privacyTestOut{
			{addr: payee, value: 119_000},
			{addr: change, value: 50_000},
		}),
	}
	accounts := []wallet.AddressData{
		{Address: ownA, Used: true},
		{Address: ownB, Used: true},
		{Address: change, Change: true},
	}
	m := newPrivacyReview(t, result, accounts, []Recipient{{Address: payee, Amount: 119_000}}, 80, 60)
	if !m.privacyChecked {
		t.Fatal("expected privacy check to run for a normal send")
	}
	plain := stripANSI(m.View())
	if !strings.Contains(plain, "! Links 2 of your addresses together as one owner") {
		t.Fatalf("review does not show common-input warning:\n%s", plain)
	}
}

func TestSendReview_PrivacyShowsNoLeaksLine(t *testing.T) {
	own := privacyTestAddr(t, "p2wpkh", 11)
	change := privacyTestAddr(t, "p2wpkh", 12)
	payee := privacyTestAddr(t, "p2wpkh", 13)

	result := &wallet.PSBTResult{
		Fee: 1_000, IntendedFee: 1_000, Change: 50_000, HasChange: true,
		ChangeAddress: change, VSize: 141,
		SelectedUTXOs: []wallet.UTXOWithPath{
			{UTXO: api.UTXO{Value: 170_000, Status: api.Status{Confirmed: true}}, Address: own},
		},
		Packet: privacyTestPacket(t, []privacyTestOut{
			{addr: payee, value: 119_000},
			{addr: change, value: 50_000},
		}),
	}
	accounts := []wallet.AddressData{
		{Address: own, Used: true},
		{Address: change, Change: true},
	}
	m := newPrivacyReview(t, result, accounts, []Recipient{{Address: payee, Amount: 119_000}}, 80, 60)
	if !m.privacyChecked {
		t.Fatal("expected privacy check to run for a normal send")
	}
	plain := stripANSI(m.View())
	if !strings.Contains(plain, "Privacy: no common leaks found") {
		t.Fatalf("review does not show clean privacy line:\n%s", plain)
	}
}

func TestSendReview_PrivacySkippedForBumpAndImported(t *testing.T) {
	ownA := privacyTestAddr(t, "p2wpkh", 21)
	ownB := privacyTestAddr(t, "p2wpkh", 22)
	change := privacyTestAddr(t, "p2wpkh", 23)
	payee := privacyTestAddr(t, "p2wpkh", 24)
	result := &wallet.PSBTResult{
		Fee: 1_000, Change: 50_000, HasChange: true, ChangeAddress: change,
		SelectedUTXOs: []wallet.UTXOWithPath{
			{UTXO: api.UTXO{Value: 100_000, Status: api.Status{Confirmed: true}}, Address: ownA},
			{UTXO: api.UTXO{Value: 70_000, Status: api.Status{Confirmed: true}}, Address: ownB},
		},
		Packet: privacyTestPacket(t, []privacyTestOut{
			{addr: payee, value: 119_000},
			{addr: change, value: 50_000},
		}),
	}
	accounts := []wallet.AddressData{
		{Address: ownA, Used: true},
		{Address: ownB, Used: true},
		{Address: change, Change: true},
	}

	bump := newPrivacyReview(t, result, accounts, nil, 80, 24)
	bump.bump = &feeBumpState{}
	bump.refreshPrivacyCheck()
	if bump.privacyChecked || strings.Contains(stripANSI(bump.View()), "Privacy") {
		t.Fatal("privacy check should not show for a fee bump review")
	}

	imported := newPrivacyReview(t, result, accounts, nil, 80, 24)
	imported.setImportedPSBTResult(result)
	if imported.privacyChecked || strings.Contains(stripANSI(imported.View()), "Privacy") {
		t.Fatal("privacy check should not show for an imported PSBT")
	}
}

func TestSendReview_PrivacyFitsAt80x24(t *testing.T) {
	ownA := privacyTestAddr(t, "p2wpkh", 31)
	ownB := privacyTestAddr(t, "p2wpkh", 32)
	change := privacyTestAddr(t, "p2wpkh", 33)
	payee := privacyTestAddr(t, "p2wpkh", 34)
	result := &wallet.PSBTResult{
		Fee: 1_000, IntendedFee: 1_000, Change: 50_000, HasChange: true,
		ChangeAddress: change, VSize: 141,
		SelectedUTXOs: []wallet.UTXOWithPath{
			{UTXO: api.UTXO{Value: 100_000, Status: api.Status{Confirmed: true}}, Address: ownA},
			{UTXO: api.UTXO{Value: 70_000, Status: api.Status{Confirmed: true}}, Address: ownB},
		},
		Packet: privacyTestPacket(t, []privacyTestOut{
			{addr: payee, value: 119_000},
			{addr: change, value: 50_000},
		}),
	}
	accounts := []wallet.AddressData{
		{Address: ownA, Used: true},
		{Address: ownB, Used: true},
		{Address: change, Change: true},
	}
	m := newPrivacyReview(t, result, accounts, []Recipient{{Address: payee, Amount: 119_000}}, 80, 24)
	view := m.View()
	assertFits(t, view, 80)
	if got := requireLineCount(t, view); got > 24 {
		t.Fatalf("review view has %d lines, terminal is 24 high", got)
	}
	header, content, footer := m.buildReviewScrollable()
	if !strings.Contains(stripANSI(content), "! Links 2 of your addresses together as one owner") {
		t.Fatalf("scrollable content missing privacy warning:\n%s", stripANSI(content))
	}
	if header == "" || footer == "" {
		t.Fatal("review header or footer missing")
	}
}
