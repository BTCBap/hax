package wallet

import (
	"testing"

	"github.com/btcsuite/btcd/wire"

	"github.com/BTCBap/hax/internal/api"
)

func TestLockWalletAdvancesSessionAndClearsChainData(t *testing.T) {
	state := NewWalletState()
	state.UpdateBalance(123456)
	state.UpdateTransactions([]api.Transaction{{TxID: "a"}})
	state.UpdateUTXOs([]api.UTXO{{TxID: "a"}})
	state.UpdateBlockHeight(800000)
	state.UpdateFeeEstimates(&api.FeeEstimates{FastestFee: 10})

	m := &WalletManager{state: state, unlocked: true, session: 1}
	m.prevTxs.put("cached", &wire.MsgTx{Version: 1})
	before := m.WalletSession()

	m.LockWallet()

	if m.IsUnlocked() {
		t.Fatal("wallet is still unlocked")
	}
	if got := m.WalletSession(); got != before+1 {
		t.Fatalf("session = %d, want %d", got, before+1)
	}
	snap := m.GetState()
	if snap.Balance != 0 || len(snap.Transactions) != 0 || len(snap.UTXOs) != 0 {
		t.Fatalf("wallet data survived lock: %+v", snap)
	}
	if snap.BlockHeight != 0 || snap.FeeEstimates != nil {
		t.Fatalf("chain data survived lock: height=%d fees=%+v", snap.BlockHeight, snap.FeeEstimates)
	}
	if m.prevTxs.get("cached") != nil {
		t.Fatal("previous transaction cache survived lock")
	}
}
