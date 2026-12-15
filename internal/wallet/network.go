package wallet

import (
	"fmt"
	"strings"

	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
)

// Network identifiers stored in wallet files. "testnet" means testnet4.
const (
	NetworkMainnet = "mainnet"
	NetworkTestnet = "testnet"
)

// ParamsForNetwork maps a stored network name to chain params. Unknown names
// are an error rather than a silent default.
func ParamsForNetwork(name string) (*chaincfg.Params, error) {
	switch name {
	case NetworkMainnet:
		return &chaincfg.MainNetParams, nil
	case NetworkTestnet, "testnet4":
		return &TestNet4Params, nil
	default:
		return nil, fmt.Errorf("unknown network %q", name)
	}
}

// NetworkDisplayName returns a human label for UI ("Mainnet", "Testnet4").
func NetworkDisplayName(name string) string {
	if name == NetworkMainnet {
		return "Mainnet"
	}
	return "Testnet4"
}

// ExplorerTxURL returns a mempool.space URL for txid on the given network.
func ExplorerTxURL(network, txid string) string {
	if network == NetworkMainnet {
		return "https://mempool.space/tx/" + txid
	}
	return "https://mempool.space/testnet4/tx/" + txid
}

// ValidExplorerURLTemplate reports whether template is an http(s) URL
// containing the {txid} placeholder.
func ValidExplorerURLTemplate(template string) bool {
	return (strings.HasPrefix(template, "https://") || strings.HasPrefix(template, "http://")) &&
		strings.Contains(template, "{txid}")
}

func validTxID(txid string) bool {
	if len(txid) != 64 {
		return false
	}
	for i := 0; i < len(txid); i++ {
		c := txid[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

// ExplorerTxURLWith resolves the configured explorer template for txid.
// An empty or invalid template uses the default mempool.space URL, "off"
// disables links, and any other template substitutes {txid}. The txid must be
// 64 hex characters.
func ExplorerTxURLWith(template, network, txid string) (string, bool) {
	if template == "off" {
		return "", false
	}
	if !validTxID(txid) {
		return "", false
	}
	if template == "" || !ValidExplorerURLTemplate(template) {
		return ExplorerTxURL(network, txid), true
	}
	return strings.ReplaceAll(template, "{txid}", txid), true
}

// ValidateAddressForNetwork decodes address strictly for network: it must
// parse with that network's params and IsForNet must hold.
func ValidateAddressForNetwork(address, network string) error {
	params, err := ParamsForNetwork(network)
	if err != nil {
		return err
	}
	addr, err := btcutil.DecodeAddress(address, params)
	if err != nil {
		return fmt.Errorf("invalid %s address: %w", NetworkDisplayName(network), err)
	}
	if !addr.IsForNet(params) {
		return fmt.Errorf("address is not a %s address", NetworkDisplayName(network))
	}
	return nil
}

// ValidateAddress checks a recipient address against the unlocked wallet's network.
func (m *WalletManager) ValidateAddress(address string) error {
	return ValidateAddressForNetwork(address, m.GetNetwork())
}

// expectedXpubHint names the extended key prefix used on network.
func expectedXpubHint(network string) string {
	if network == NetworkMainnet {
		return "mainnet expects xpub"
	}
	return "testnet4 expects tpub"
}

// CoinTypeForNetwork returns the BIP44 coin type: 0 for mainnet, 1 otherwise.
func CoinTypeForNetwork(network string) uint32 {
	if network == NetworkMainnet {
		return 0
	}
	return 1
}

// NetworkOfXpub returns NetworkMainnet for a mainnet extended key and
// NetworkTestnet otherwise (including keys that fail to parse).
func NetworkOfXpub(xpub string) string {
	k, err := hdkeychain.NewKeyFromString(xpub)
	if err == nil && k.IsForNet(&chaincfg.MainNetParams) {
		return NetworkMainnet
	}
	return NetworkTestnet
}
