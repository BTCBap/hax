package models

import (
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/wallet"
)

// loadDisplayUnit reads the configured display unit once, falling back to BTC.
func loadDisplayUnit(cm *config.ConfigManager) wallet.DisplayUnit {
	if cm == nil {
		return wallet.DisplayUnitBTC
	}
	cfg, err := cm.Load()
	if err != nil || cfg == nil {
		return wallet.DisplayUnitBTC
	}
	switch cfg.DisplayUnit {
	case config.DisplayUnitBitcoin:
		return wallet.DisplayUnitBitcoin
	default:
		return wallet.DisplayUnitBTC
	}
}
