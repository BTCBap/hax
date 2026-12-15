package wallet

import (
	"fmt"
	"strings"

	"github.com/BTCBap/hax/internal/api"
)

// PrivacyFinding describes one privacy weakness in a transaction being built.
type PrivacyFinding struct {
	Code     string
	Severity string // "info" or "warn"
	Message  string // one plain-English line, <= 70 chars
}

// PrivacyOutput is one transaction output as seen by the privacy check.
type PrivacyOutput struct {
	Address  string
	Value    api.Satoshi
	IsChange bool
	IsOwn    bool // our address, including change
}

// PrivacyInput is the transaction shape evaluated by CheckTransactionPrivacy.
type PrivacyInput struct {
	Inputs        []UTXOWithPath
	Outputs       []PrivacyOutput
	UsedAddresses map[string]bool // wallet addresses that received funds before this tx
}

// CheckTransactionPrivacy returns at most one finding per heuristic, in a
// fixed order. A clean transaction returns an empty slice.
func CheckTransactionPrivacy(in PrivacyInput) []PrivacyFinding {
	findings := []PrivacyFinding{}

	distinctInputAddrs := map[string]bool{}
	inputAddrCounts := map[string]int{}
	for _, u := range in.Inputs {
		if u.Address == "" {
			continue
		}
		distinctInputAddrs[u.Address] = true
		inputAddrCounts[u.Address]++
	}
	if len(distinctInputAddrs) >= 2 {
		findings = append(findings, PrivacyFinding{
			Code:     "common-input",
			Severity: "warn",
			Message:  fmt.Sprintf("Links %d of your addresses together as one owner", len(distinctInputAddrs)),
		})
	}

	reusesInputAddr := false
	for _, n := range inputAddrCounts {
		if n >= 2 {
			reusesInputAddr = true
			break
		}
	}
	reusesOutputAddr := false
	for _, out := range in.Outputs {
		if !out.IsChange && out.Address != "" && in.UsedAddresses[out.Address] {
			reusesOutputAddr = true
			break
		}
	}
	if reusesInputAddr || reusesOutputAddr {
		findings = append(findings, PrivacyFinding{
			Code:     "address-reuse",
			Severity: "warn",
			Message:  "Reuses an address; payments to it are linked",
		})
	}

	hasChange := false
	for _, out := range in.Outputs {
		if out.IsChange {
			hasChange = true
			break
		}
	}

	var externalOutputs []PrivacyOutput
	for _, out := range in.Outputs {
		if !out.IsChange && !out.IsOwn {
			externalOutputs = append(externalOutputs, out)
		}
	}
	if hasChange && len(externalOutputs) == 1 && externalOutputs[0].Value%100000 == 0 {
		findings = append(findings, PrivacyFinding{
			Code:     "round-amount",
			Severity: "info",
			Message:  "Round payment amount makes the change output easy to spot",
		})
	}

	scriptMix := false
	if hasChange {
		for _, ch := range in.Outputs {
			if !ch.IsChange {
				continue
			}
			chType := scriptTypeForAddress(ch.Address)
			if chType == "" {
				continue
			}
			for _, ext := range externalOutputs {
				extType := scriptTypeForAddress(ext.Address)
				if extType != "" && extType != chType {
					scriptMix = true
					break
				}
			}
			if scriptMix {
				break
			}
		}
	}
	if scriptMix {
		findings = append(findings, PrivacyFinding{
			Code:     "script-mix",
			Severity: "info",
			Message:  "Change uses a different address type than the payment",
		})
	}

	for _, u := range in.Inputs {
		if !u.Status.Confirmed {
			findings = append(findings, PrivacyFinding{
				Code:     "unconfirmed-input",
				Severity: "info",
				Message:  "Spends an unconfirmed coin",
			})
			break
		}
	}

	return findings
}

// scriptTypeForAddress classifies an address by prefix, following the same
// conventions as GetDustLimit. Unknown addresses return "".
func scriptTypeForAddress(address string) string {
	if address == "" {
		return ""
	}
	lower := strings.ToLower(address)
	switch {
	case lower[0] == '1' || lower[0] == 'm' || lower[0] == 'n':
		return "p2pkh"
	case lower[0] == '3' || lower[0] == '2':
		return "p2sh"
	case strings.HasPrefix(lower, "bc1q") || strings.HasPrefix(lower, "tb1q") || strings.HasPrefix(lower, "bcrt1q"):
		if len(lower) > 50 {
			return "p2wsh"
		}
		return "p2wpkh"
	case strings.HasPrefix(lower, "bc1p") || strings.HasPrefix(lower, "tb1p") || strings.HasPrefix(lower, "bcrt1p"):
		return "p2tr"
	default:
		return ""
	}
}
