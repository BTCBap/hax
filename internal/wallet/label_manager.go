package wallet

import (
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/BTCBap/hax/internal/api"
)

// GetTransactionLabel returns the label for a transaction (BIP-329)
func (m *WalletManager) GetTransactionLabel(txid string) string {
	if m.data == nil || m.data.TransactionLabels == nil {
		return ""
	}
	return m.data.TransactionLabels[txid]
}

// SetTransactionLabel sets a label for a transaction (BIP-329)
func (m *WalletManager) SetTransactionLabel(txid string, label string) error {
	if !m.unlocked {
		return fmt.Errorf("wallet is locked")
	}

	m.dataMu.Lock()
	defer m.dataMu.Unlock()

	// Initialize map if needed
	if m.data.TransactionLabels == nil {
		m.data.TransactionLabels = make(map[string]string)
	}

	// Set or delete label
	if label == "" {
		delete(m.data.TransactionLabels, txid)
	} else {
		// Truncate to 255 characters per BIP-329 recommendation
		if len(label) > 255 {
			label = label[:255]
		}
		m.data.TransactionLabels[txid] = label
	}

	// Save wallet (lock held via defer)
	if err := m.saveWalletTracked(m.data.Name, m.data); err != nil {
		return fmt.Errorf("failed to save label: %w", err)
	}

	return nil
}

// ErrNoLabels is returned when there is nothing to export.
var ErrNoLabels = errors.New("no labels to export")

// GetAddressLabel returns the label of one of the wallet's addresses.
func (m *WalletManager) GetAddressLabel(address string) string {
	m.dataMu.RLock()
	defer m.dataMu.RUnlock()
	if m.data == nil {
		return ""
	}
	for _, acc := range m.data.Accounts {
		if l, ok := acc.Labels[address]; ok {
			return l
		}
	}
	return ""
}

// GetSpentCoinLabel returns the label of the coin spent by input vin of
// transaction txid. An imported input label wins; otherwise it uses the
// previous output's address label, then the previous transaction's label.
func (m *WalletManager) GetSpentCoinLabel(txid string, vin uint32, prevTxID, prevAddr string) string {
	m.dataMu.RLock()
	defer m.dataMu.RUnlock()
	return m.spentCoinLabelLocked(txid, vin, prevTxID, prevAddr)
}

// SetAddressLabel labels one of the wallet's own addresses (BIP-329
// "addr"). Labels live in the account's Labels map inside the encrypted
// wallet file. An empty label removes it.
func (m *WalletManager) SetAddressLabel(address, label string) error {
	if !m.unlocked {
		return fmt.Errorf("wallet is locked")
	}
	m.dataMu.Lock()
	defer m.dataMu.Unlock()
	acc := m.accountForAddressLocked(address)
	if acc == nil {
		return fmt.Errorf("%s is not an address of this wallet", address)
	}
	setLabel(&acc.Labels, address, label)
	if err := m.saveWalletTracked(m.data.Name, m.data); err != nil {
		return fmt.Errorf("failed to save label: %w", err)
	}
	return nil
}

// accountForAddressLocked finds the account that derived address.
// Callers hold dataMu.
func (m *WalletManager) accountForAddressLocked(address string) *AccountData {
	if m.data == nil {
		return nil
	}
	for i := range m.data.Accounts {
		for _, a := range m.data.Accounts[i].Addresses {
			if a.Address == address {
				return &m.data.Accounts[i]
			}
		}
	}
	return nil
}

// normalizeLabel trims a label and caps it at 255 characters without
// splitting a UTF-8 sequence.
func normalizeLabel(label string) string {
	label = strings.TrimSpace(label)
	if r := []rune(label); len(r) > 255 {
		label = string(r[:255])
	}
	return label
}

// setLabel sets or (for an empty label) deletes a label.
func setLabel(labels *map[string]string, key, label string) {
	label = normalizeLabel(label)
	if label == "" {
		if *labels != nil {
			delete(*labels, key)
		}
		return
	}
	if *labels == nil {
		*labels = make(map[string]string)
	}
	(*labels)[key] = label
}

// maxBIP329InputIndex bounds the vin index accepted in a BIP-329 input ref.
const maxBIP329InputIndex = 100000

// bip329InputRef formats the reference of input vin in transaction txid.
func bip329InputRef(txid string, vin uint32) string {
	return outpointKey(strings.ToLower(txid), vin)
}

// parseInputRef validates a BIP-329 input ref: 64 hex characters, a colon,
// and a decimal vin index below maxBIP329InputIndex.
func parseInputRef(ref string) (string, uint32, bool) {
	txid, n, ok := strings.Cut(ref, ":")
	if !ok || len(txid) != 64 || len(n) == 0 || len(n) > 5 {
		return "", 0, false
	}
	if _, err := hex.DecodeString(txid); err != nil {
		return "", 0, false
	}
	var vin uint32
	for i := 0; i < len(n); i++ {
		c := n[i]
		if c < '0' || c > '9' {
			return "", 0, false
		}
		vin = vin*10 + uint32(c-'0')
	}
	if vin >= maxBIP329InputIndex {
		return "", 0, false
	}
	return strings.ToLower(txid), vin, true
}

// inputPrevAddress returns the previous output address of vin, falling back
// to the cached previous transaction when Prevout is missing.
func inputPrevAddress(txs map[string]api.Transaction, vin api.Vin) string {
	if vin.Prevout != nil {
		return vin.Prevout.ScriptpubkeyAddress
	}
	prev, ok := txs[strings.ToLower(vin.TxID)]
	if !ok || uint64(vin.Vout) >= uint64(len(prev.Vout)) {
		return ""
	}
	return prev.Vout[vin.Vout].ScriptpubkeyAddress
}

// ExportLabelsBIP329 exports transaction and address labels, frozen coins
// as outputs with spendable:false, and input labels for coins this wallet
// spends, in BIP-329 JSON Lines format, sorted for stable output.
func (m *WalletManager) ExportLabelsBIP329() (string, error) {
	if !m.unlocked {
		return "", fmt.Errorf("wallet is locked")
	}
	m.dataMu.RLock()
	defer m.dataMu.RUnlock()

	var recs []bip329Record
	for txid, label := range m.data.TransactionLabels {
		recs = append(recs, bip329Record{Type: "tx", Ref: txid, Label: strPtr(label)})
	}
	for _, acc := range m.data.Accounts {
		for addr, label := range acc.Labels {
			recs = append(recs, bip329Record{Type: "addr", Ref: addr, Label: strPtr(label)})
		}
	}
	notSpendable := false
	for ref := range m.data.FrozenOutputs {
		recs = append(recs, bip329Record{Type: "output", Ref: ref, Spendable: &notSpendable})
	}
	recs = append(recs, m.bip329InputRecordsLocked()...)
	if len(recs) == 0 {
		return "", ErrNoLabels
	}
	order := map[string]int{"tx": 0, "addr": 1, "output": 2, "input": 3}
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].Type != recs[j].Type {
			return order[recs[i].Type] < order[recs[j].Type]
		}
		return recs[i].Ref < recs[j].Ref
	})

	var output strings.Builder
	for _, r := range recs {
		jsonBytes, err := json.Marshal(r)
		if err != nil {
			return "", fmt.Errorf("failed to marshal label: %w", err)
		}
		output.Write(jsonBytes)
		output.WriteByte('\n')
	}

	return output.String(), nil
}

// bip329InputRecordsLocked emits an input record for each input of a
// cached wallet transaction that spends one of our coins and has a label.
// Callers hold dataMu.
func (m *WalletManager) bip329InputRecordsLocked() []bip329Record {
	if m.cache == nil || m.data == nil {
		return nil
	}
	txs := m.cache.GetTransactionsForDisplay()
	if len(txs) == 0 {
		return nil
	}
	ourAddrs := make(map[string]bool)
	for _, acc := range m.data.Accounts {
		for _, addr := range acc.Addresses {
			ourAddrs[addr.Address] = true
		}
	}
	byID := make(map[string]api.Transaction, len(txs))
	for _, tx := range txs {
		byID[strings.ToLower(tx.TxID)] = tx
	}
	seen := make(map[string]bool)
	var recs []bip329Record
	for _, tx := range txs {
		for i, vin := range tx.Vin {
			if i >= maxBIP329InputIndex {
				break
			}
			prevAddr := inputPrevAddress(byID, vin)
			if prevAddr == "" || !ourAddrs[prevAddr] {
				continue
			}
			ref := bip329InputRef(tx.TxID, uint32(i)) // #nosec G115 -- capped below maxBIP329InputIndex
			if seen[ref] {
				continue
			}
			label := m.spentCoinLabelLocked(tx.TxID, uint32(i), vin.TxID, prevAddr)
			if label == "" {
				continue
			}
			seen[ref] = true
			recs = append(recs, bip329Record{Type: "input", Ref: ref, Label: strPtr(label)})
		}
	}
	return recs
}

// spentCoinLabelLocked returns the label of the coin input vin of txid
// spends: an imported input label, else the previous output's address
// label, else the previous transaction's label. Callers hold dataMu.
func (m *WalletManager) spentCoinLabelLocked(txid string, vin uint32, prevTxID, prevAddr string) string {
	if m.data == nil {
		return ""
	}
	if label := m.data.InputLabels[bip329InputRef(txid, vin)]; label != "" {
		return label
	}
	return m.derivedCoinLabelLocked(prevTxID, prevAddr)
}

// derivedCoinLabelLocked returns the coin label from the previous output's
// address label or, failing that, the previous transaction's label.
// Callers hold dataMu.
func (m *WalletManager) derivedCoinLabelLocked(prevTxID, prevAddr string) string {
	if m.data == nil {
		return ""
	}
	if prevAddr != "" {
		for _, acc := range m.data.Accounts {
			if label := acc.Labels[prevAddr]; label != "" {
				return label
			}
		}
	}
	if prevTxID != "" && m.data.TransactionLabels != nil {
		return m.data.TransactionLabels[prevTxID]
	}
	return ""
}

// bip329Record is one line of a BIP-329 export. Label and Spendable are
// optional; an import leaves the value alone when they are absent.
type bip329Record struct {
	Type      string  `json:"type"`
	Ref       string  `json:"ref"`
	Label     *string `json:"label,omitempty"`
	Spendable *bool   `json:"spendable,omitempty"`
}

func strPtr(s string) *string { return &s }

// ImportLabelsBIP329 imports BIP-329 JSON Lines: transaction labels,
// labels of this wallet's addresses, the spendable flag of outputs
// (spendable:false freezes a coin), and labels of inputs spending our
// coins. Other records are skipped.
func (m *WalletManager) ImportLabelsBIP329(data string) (int, error) {
	if !m.unlocked {
		return 0, fmt.Errorf("wallet is locked")
	}

	m.dataMu.Lock()
	defer m.dataMu.Unlock()

	// Initialize map if nil
	if m.data.TransactionLabels == nil {
		m.data.TransactionLabels = make(map[string]string)
	}

	var inputTxs map[string]api.Transaction
	var ourAddrs map[string]bool
	ensureInputIndex := func() {
		if inputTxs != nil {
			return
		}
		inputTxs = make(map[string]api.Transaction)
		if m.cache != nil {
			for _, tx := range m.cache.GetTransactionsForDisplay() {
				inputTxs[strings.ToLower(tx.TxID)] = tx
			}
		}
		ourAddrs = make(map[string]bool)
		for _, acc := range m.data.Accounts {
			for _, addr := range acc.Addresses {
				ourAddrs[addr.Address] = true
			}
		}
	}

	imported := 0
	lines := strings.Split(data, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var r bip329Record
		if err := json.Unmarshal([]byte(line), &r); err != nil || r.Ref == "" {
			// Skip invalid lines
			continue
		}

		switch r.Type {
		case "tx":
			if r.Label != nil {
				m.data.TransactionLabels[r.Ref] = *r.Label
				imported++
			}
		case "addr":
			// Only addresses this wallet derived; others are skipped.
			if acc := m.accountForAddressLocked(r.Ref); acc != nil && r.Label != nil {
				setLabel(&acc.Labels, r.Ref, *r.Label)
				imported++
			}
		case "output":
			// spendable:false freezes the coin, true unfreezes it.
			if txid, vout, ok := parseOutpoint(r.Ref); ok && r.Spendable != nil {
				setFrozenLocked(m.data, outpointKey(txid, vout), !*r.Spendable)
				imported++
			}
		case "input":
			if r.Label == nil {
				continue
			}
			txid, vin, ok := parseInputRef(r.Ref)
			if !ok {
				continue
			}
			ensureInputIndex()
			tx, ok := inputTxs[txid]
			if !ok || uint64(vin) >= uint64(len(tx.Vin)) {
				continue
			}
			in := tx.Vin[vin]
			prevAddr := inputPrevAddress(inputTxs, in)
			if prevAddr == "" || !ourAddrs[prevAddr] {
				continue
			}
			label := normalizeLabel(*r.Label)
			if label == "" {
				continue
			}
			ref := bip329InputRef(tx.TxID, vin)
			if label == m.derivedCoinLabelLocked(in.TxID, prevAddr) {
				delete(m.data.InputLabels, ref)
			} else if m.data.InputLabels[ref] != label {
				if m.data.InputLabels == nil {
					m.data.InputLabels = make(map[string]string)
				}
				m.data.InputLabels[ref] = label
			}
			imported++
		}
	}

	// Save wallet with new labels
	if imported > 0 {
		if err := m.saveWalletTracked(m.data.Name, m.data); err != nil {
			return imported, fmt.Errorf("failed to save imported labels: %w", err)
		}
	}

	return imported, nil
}

// neutralizeCSVField prefixes a leading quote to free-text cells that a
// spreadsheet would otherwise interpret as a formula (=, +, -, @, tab, CR).
func neutralizeCSVField(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// formatBTCExact formats satoshis as a decimal BTC amount using integer
// arithmetic so every value renders exactly without float rounding.
func formatBTCExact(sats api.Satoshi) string {
	v := int64(sats)
	sign := ""
	if v < 0 {
		sign = "-"
		if v == math.MinInt64 {
			return "-92233720368.54775808"
		}
		v = -v
	}
	return fmt.Sprintf("%s%d.%08d", sign, v/100_000_000, v%100_000_000)
}

// ExportKoinly exports transaction history in Koinly CSV format for tax reporting
// Format: Date,Sent Amount,Sent Currency,Received Amount,Received Currency,Fee Amount,Fee Currency,Label,Description,TxHash
func (m *WalletManager) ExportKoinly(transactions []api.Transaction) (string, error) {
	if !m.unlocked {
		return "", fmt.Errorf("wallet is locked")
	}

	if len(transactions) == 0 {
		return "", fmt.Errorf("no transactions to export")
	}

	// Build address map for our wallet
	ourAddresses := make(map[string]bool)
	for _, account := range m.data.Accounts {
		for _, addr := range account.Addresses {
			ourAddresses[addr.Address] = true
		}
	}

	// CSV header
	var sb strings.Builder
	w := csv.NewWriter(&sb)
	if err := w.Write([]string{"Date", "Sent Amount", "Sent Currency", "Received Amount", "Received Currency", "Fee Amount", "Fee Currency", "Label", "Description", "TxHash"}); err != nil {
		return "", fmt.Errorf("failed to write CSV header: %w", err)
	}

	// Process each transaction
	for _, tx := range transactions {
		// Skip unconfirmed transactions for tax purposes (or include with note?)
		timestamp := ""
		if tx.Status.Confirmed && tx.Status.BlockTime > 0 {
			t := time.Unix(tx.Status.BlockTime, 0).UTC()
			timestamp = t.Format("2006-01-02 15:04:05")
		} else {
			// Use current time for unconfirmed
			t := time.Now().UTC()
			timestamp = t.Format("2006-01-02 15:04:05")
		}

		// Analyze transaction
		var totalIn, totalOut api.Satoshi
		for _, vin := range tx.Vin {
			if vin.Prevout != nil && ourAddresses[vin.Prevout.ScriptpubkeyAddress] {
				totalIn += vin.Prevout.Value
			}
		}
		for _, vout := range tx.Vout {
			if ourAddresses[vout.ScriptpubkeyAddress] {
				totalOut += vout.Value
			}
		}

		netAmount := totalOut - totalIn
		sentAmount := ""
		sentCurrency := ""
		receivedAmount := ""
		receivedCurrency := ""
		feeAmount := ""
		feeCurrency := ""
		label := ""

		if netAmount < 0 {
			// Outgoing transaction - we sent BTC
			absAmount := -netAmount
			sentAmount = formatBTCExact(absAmount)
			sentCurrency = "BTC"

			// Calculate fee (only for outgoing)
			fee := tx.Fee
			if fee > 0 {
				feeAmount = formatBTCExact(fee)
				feeCurrency = "BTC"
			}

			label = "withdrawal"
		} else if netAmount > 0 {
			// Incoming transaction
			receivedAmount = formatBTCExact(netAmount)
			receivedCurrency = "BTC"
			label = "deposit"
		} else if totalIn > 0 && totalOut > 0 {
			// Self-send (consolidation or internal transfer)
			fee := tx.Fee
			if fee > 0 {
				feeAmount = formatBTCExact(fee)
				feeCurrency = "BTC"
			}
			label = "cost" // Fee-only for self-sends
		}

		// Get label from wallet if set
		description := ""
		if m.data.TransactionLabels != nil {
			if walletLabel, ok := m.data.TransactionLabels[tx.TxID]; ok {
				description = walletLabel
			}
		}

		if err := w.Write([]string{
			timestamp,
			sentAmount,
			sentCurrency,
			receivedAmount,
			receivedCurrency,
			feeAmount,
			feeCurrency,
			label,
			neutralizeCSVField(description),
			tx.TxID,
		}); err != nil {
			return "", fmt.Errorf("failed to write CSV row: %w", err)
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return "", fmt.Errorf("failed to write CSV export: %w", err)
	}

	return sb.String(), nil
}
