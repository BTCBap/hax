package models

import (
	"strings"
	"testing"

	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/wallet"
)

func TestDisplayUnitCachedAndRefreshedOnActivate(t *testing.T) {
	cm, err := config.NewConfigManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := cm.Save(&config.AppConfig{Version: 1, DisplayUnit: config.DisplayUnitBTC}); err != nil {
		t.Fatal(err)
	}

	mock := NewMockWalletManager()
	mock.state.UpdateBalance(123456)

	dash := NewMainDashboardModel(mock, cm)
	addr := NewAddressesModel(mock, cm)
	utxo := NewUTXOsModel(mock, cm)

	if dash.getDisplayUnit() != wallet.DisplayUnitBTC ||
		addr.getDisplayUnit() != wallet.DisplayUnitBTC ||
		utxo.getDisplayUnit() != wallet.DisplayUnitBTC {
		t.Fatalf("initial units: dash=%q addr=%q utxo=%q, want BTC",
			dash.getDisplayUnit(), addr.getDisplayUnit(), utxo.getDisplayUnit())
	}

	// Simulate the settings screen saving a new display unit. Views keep using
	// the in-memory value until the screen is activated again.
	if err := cm.Save(&config.AppConfig{Version: 1, DisplayUnit: config.DisplayUnitBitcoin}); err != nil {
		t.Fatal(err)
	}
	if dash.getDisplayUnit() != wallet.DisplayUnitBTC ||
		addr.getDisplayUnit() != wallet.DisplayUnitBTC ||
		utxo.getDisplayUnit() != wallet.DisplayUnitBTC {
		t.Fatal("display unit changed without a config reload")
	}

	dashUpdated, _ := dash.Update(ScreenActiveMsg{})
	dash = dashUpdated.(MainDashboardModel)
	addrUpdated, _ := addr.Update(ScreenActiveMsg{})
	addr = addrUpdated.(AddressesModel)
	utxoUpdated, _ := utxo.Update(ScreenActiveMsg{})
	utxo = utxoUpdated.(UTXOsModel)

	if dash.getDisplayUnit() != wallet.DisplayUnitBitcoin ||
		addr.getDisplayUnit() != wallet.DisplayUnitBitcoin ||
		utxo.getDisplayUnit() != wallet.DisplayUnitBitcoin {
		t.Fatalf("after activation: dash=%q addr=%q utxo=%q, want Bitcoin",
			dash.getDisplayUnit(), addr.getDisplayUnit(), utxo.getDisplayUnit())
	}
	dash.width, dash.height = 120, 40
	dash.loading = false
	if out := dash.View(); !strings.Contains(out, "₿") {
		t.Fatalf("dashboard view did not use updated display unit:\n%s", out)
	}
}
