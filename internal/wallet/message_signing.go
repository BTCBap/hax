package wallet

import "fmt"

// SignMessage signs message with the wallet's key for address using a BIP322
// simple signature. The address must be one of the wallet's receive or change
// addresses. Only seed-backed single-signature software wallets can sign.
func (m *WalletManager) SignMessage(address, message string) (string, error) {
	if len(message) > MaxBIP322MessageSize {
		return "", fmt.Errorf("message is too long (max %d bytes)", MaxBIP322MessageSize)
	}
	if !m.unlocked || m.data == nil {
		return "", fmt.Errorf("wallet is locked")
	}
	if m.IsMultisig() {
		return "", fmt.Errorf("message signing is not supported for multisig wallets")
	}
	if m.IsHardwareWallet() || m.IsWatchOnly() {
		return "", fmt.Errorf("message signing needs a seed wallet")
	}
	if address == "" {
		return "", fmt.Errorf("address is required")
	}

	m.dataMu.RLock()
	var path string
	found := false
	for _, account := range m.data.Accounts {
		for _, addr := range account.Addresses {
			if addr.Address == address {
				path = addr.Path
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	hdWallet := m.wallet
	m.dataMu.RUnlock()

	if !found {
		return "", fmt.Errorf("address not found in this wallet")
	}
	if hdWallet == nil {
		return "", fmt.Errorf("message signing needs a seed wallet")
	}
	if path == "" {
		return "", fmt.Errorf("address has no derivation path")
	}

	bipPath, err := ParseBIP44Path(path)
	if err != nil {
		return "", fmt.Errorf("invalid derivation path %q: %w", path, err)
	}
	extKey, err := hdWallet.DeriveKey(bipPath)
	if err != nil {
		return "", fmt.Errorf("failed to derive signing key: %w", err)
	}
	defer extKey.Zero()
	privKey, err := extKey.ECPrivKey()
	if err != nil {
		return "", fmt.Errorf("failed to derive signing key: %w", err)
	}
	defer privKey.Zero()

	return SignSimple(privKey, address, message)
}
