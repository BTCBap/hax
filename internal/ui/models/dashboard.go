package models

import (
	"fmt"
	"image/color"
	"math"
	"sort"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
	"github.com/charmbracelet/harmonica"
	"github.com/lucasb-eyer/go-colorful"
)

const dashboardMenuItems = 9

type MainDashboardModel struct {
	width  int
	height int

	walletManager WalletService
	configManager *config.ConfigManager
	balance       api.Satoshi
	balanceLoaded bool
	err           error
	loading       bool
	spinner       spinner.Model
	cursor        int // Track selected menu item

	// Animation state for balance display
	balanceSpring harmonica.Spring
	balanceValue  float64
	balanceTarget float64
	balanceVel    float64

	// Animation state for menu cursor highlight
	cursorSpring harmonica.Spring
	cursorY      float64 // animated position (slides between items)
	cursorVel    float64

	// Animation state for status breathing
	pulseFrame int
	isActive   bool

	// Chain state for confirmation calculation
	blockHeight int64

	// Re-trust flow for an Electrum server whose TLS key changed.
	retrustPrompt *backend.PinMismatchError
	retrustErr    error

	// stealth hides balances and amounts.
	stealth bool

	// Cached sorted recent transactions (at most the 4 shown) and total count.
	recentTxs     []api.Transaction
	recentTxTotal int
	// pendingTxCount counts unconfirmed transactions from the cached state.
	pendingTxCount int
	// highlightPendingTxID marks the pending row highlighted once on landing.
	highlightPendingTxID string

	// ourAddresses is rebuilt when accounts may have changed instead of on
	// every render; the set can hold thousands of derived addresses.
	ourAddresses map[string]bool

	displayUnit wallet.DisplayUnit
}

// BalanceMsg is sent when balance is fetched
type BalanceMsg struct {
	Balance api.Satoshi
	Err     error
	// Session is the wallet session that requested the balance.
	Session int
}

// RefreshBalanceMsg triggers a balance refresh with sync
type RefreshBalanceMsg struct{}

func NewMainDashboardModel(walletManager WalletService, configManager *config.ConfigManager) MainDashboardModel {
	m := MainDashboardModel{
		walletManager: walletManager,
		configManager: configManager,
		loading:       true,
		spinner:       styles.NewStandardSpinner(),
		balanceSpring: harmonica.NewSpring(harmonica.FPS(60), 4.0, 0.7),
		// Menu cursor spring: low stiffness + low damping = visible, bouncy glide
		cursorSpring: harmonica.NewSpring(harmonica.FPS(30), 3.5, 0.5),
		isActive:     true,
		displayUnit:  loadDisplayUnit(configManager),
	}
	if walletManager != nil {
		m.setRecentTransactions(walletManager.GetState().Transactions)
		m.ourAddresses = dashboardAddressSet(walletManager.GetAccounts())
	}
	return m
}

// resetForBackendSwitch drops data cached from the previous server.
func (m MainDashboardModel) resetForBackendSwitch() MainDashboardModel {
	m.balance = 0
	m.balanceLoaded = false
	m.balanceValue = 0
	m.balanceTarget = 0
	m.balanceVel = 0
	m.err = nil
	m.loading = true
	m.blockHeight = 0
	m.retrustPrompt = nil
	m.retrustErr = nil
	m.recentTxs = nil
	m.recentTxTotal = 0
	return m
}

// dashboardAddressSet collects every wallet-owned address from accounts.
func dashboardAddressSet(accounts []wallet.AccountData) map[string]bool {
	set := make(map[string]bool)
	for _, acc := range accounts {
		for _, addr := range acc.Addresses {
			set[addr.Address] = true
		}
	}
	return set
}

// setRecentTransactions recomputes the cached recent list. The dashboard never
// shows more than 4 entries, so only the first 4 sorted transactions are kept.
func (m *MainDashboardModel) setRecentTransactions(txs []api.Transaction) {
	m.recentTxTotal = len(txs)
	m.pendingTxCount = 0
	for _, tx := range txs {
		if !tx.Status.Confirmed {
			m.pendingTxCount++
		}
	}
	sorted := make([]api.Transaction, len(txs))
	copy(sorted, txs)
	sort.Slice(sorted, func(i, j int) bool {
		// Pending transactions (no block time) should appear first
		if !sorted[i].Status.Confirmed && sorted[j].Status.Confirmed {
			return true
		}
		if sorted[i].Status.Confirmed && !sorted[j].Status.Confirmed {
			return false
		}
		// Both confirmed or both pending - sort by block time descending
		if sorted[i].Status.BlockTime != sorted[j].Status.BlockTime {
			return sorted[i].Status.BlockTime > sorted[j].Status.BlockTime
		}
		// Same block time - use TxID for deterministic ordering
		return sorted[i].TxID > sorted[j].TxID
	})
	if len(sorted) > 4 {
		sorted = sorted[:4:4]
	}
	m.recentTxs = sorted
}

// highlightPendingTx returns the model set to highlight txID on landing.
func (m MainDashboardModel) highlightPendingTx(txID string) MainDashboardModel {
	m.highlightPendingTxID = txID
	return m
}

func (m MainDashboardModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, fetchBalance(m.walletManager), m.breatheTick())
}

// animateTick drives the cursor slide animation.
func (m MainDashboardModel) animateTick() tea.Cmd {
	if !m.isActive {
		return nil
	}
	return tea.Tick(time.Second/30, func(t time.Time) tea.Msg {
		return TickMsg(t)
	})
}

type breatheTickMsg time.Time

// breatheTick drives the status pulse.
func (m MainDashboardModel) breatheTick() tea.Cmd {
	if !m.isActive {
		return nil
	}
	return tea.Tick(200*time.Millisecond, func(t time.Time) tea.Msg {
		return breatheTickMsg(t)
	})
}

func (m MainDashboardModel) refreshCacheCmd() tea.Cmd {
	session := walletSessionOf(m.walletManager)
	return func() tea.Msg {
		m.walletManager.RefreshCache()
		return StateChangedMsg{State: m.walletManager.GetState(), Session: session}
	}
}

// fetchBalance prefers cached balance data and falls back to the backend.
func fetchBalance(wm WalletService) tea.Cmd {
	session := walletSessionOf(wm)
	return func() tea.Msg {
		if !wm.IsUnlocked() {
			return BalanceMsg{
				Balance: 0,
				Err:     fmt.Errorf("wallet is not unlocked"),
				Session: session,
			}
		}

		if cached, ok := wm.GetCachedBalance(); ok {
			return BalanceMsg{
				Balance: cached,
				Err:     nil,
				Session: session,
			}
		}

		balance, err := wm.GetBalance(0)
		if err != nil {
			return BalanceMsg{
				Balance: 0,
				Err:     fmt.Errorf("could not fetch balance: %v", err),
				Session: session,
			}
		}
		return BalanceMsg{
			Balance: balance,
			Err:     nil,
			Session: session,
		}
	}
}

func (m MainDashboardModel) Update(msg tea.Msg) (screenModel, tea.Cmd) {
	var cmds []tea.Cmd

	switch msg := msg.(type) {
	case StealthToggledMsg:
		m.stealth = msg.On
		m.highlightPendingTxID = ""

	case ScreenActiveMsg:
		m.isActive = true
		m.highlightPendingTxID = ""
		m.displayUnit = loadDisplayUnit(m.configManager)
		state := m.walletManager.GetState()
		m.setRecentTransactions(state.Transactions)
		m.ourAddresses = dashboardAddressSet(m.walletManager.GetAccounts())
		animCmds := []tea.Cmd{m.breatheTick()}
		needsSpinner := m.loading || state.Status == wallet.SyncStatusConnecting || state.Status == wallet.SyncStatusSyncing || state.Status == wallet.SyncStatusReconnecting
		if needsSpinner {
			animCmds = append(animCmds, m.spinner.Tick)
		}
		return m, tea.Batch(animCmds...)

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height

	case ThemeChangedMsg:
		m.spinner = styles.NewStandardSpinner()

	case RefreshBalanceMsg:
		m.loading = true
		if cached, ok := m.walletManager.GetCachedBalance(); ok {
			m.balance = cached
			m.balanceLoaded = true
		}
		return m, tea.Batch(m.spinner.Tick, m.refreshCacheCmd())

	case BalanceMsg:
		m.loading = false
		if msg.Err != nil {
			m.err = msg.Err
		} else {
			m.balance = msg.Balance
			m.balanceLoaded = true
			m.balanceTarget = float64(msg.Balance)
		}

	case StateChangedMsg:
		m.highlightPendingTxID = ""
		m.balance = msg.State.Balance
		m.balanceLoaded = true
		m.balanceTarget = float64(msg.State.Balance)
		if msg.State.BlockHeight > 0 {
			m.blockHeight = msg.State.BlockHeight
		}
		m.setRecentTransactions(msg.State.Transactions)
		m.ourAddresses = dashboardAddressSet(m.walletManager.GetAccounts())
		currentState := m.walletManager.GetStateHeader()
		if currentState.Status == wallet.SyncStatusSynced {
			m.loading = false
		}
		cmds = append(cmds, m.spinner.Tick)
		cmds = append(cmds, tea.Tick(time.Second/60, func(t time.Time) tea.Msg {
			return TickMsg(t)
		}))

	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		state := m.walletManager.GetStateHeader()
		needsSpinner := m.loading || state.Status == wallet.SyncStatusConnecting || state.Status == wallet.SyncStatusSyncing || state.Status == wallet.SyncStatusReconnecting
		if needsSpinner && cmd != nil {
			cmds = append(cmds, cmd)
		}

	case breatheTickMsg:
		if !m.isActive {
			return m, nil
		}
		state := m.walletManager.GetStateHeader()
		if state.Status == wallet.SyncStatusSynced || state.Status == wallet.SyncStatusConnected {
			m.pulseFrame++
		}
		return m, m.breatheTick()

	case TickMsg:
		if !m.isActive {
			return m, nil
		}
		cursorTarget := float64(m.cursor)
		cursorDiff := math.Abs(m.cursorY - cursorTarget)
		if cursorDiff > 0.01 {
			m.cursorY, m.cursorVel = m.cursorSpring.Update(m.cursorY, m.cursorVel, cursorTarget)
			cmds = append(cmds, m.animateTick())
		} else {
			m.cursorY = cursorTarget
			m.cursorVel = 0
		}

	case tea.KeyPressMsg:
		m.highlightPendingTxID = ""
		if m.retrustPrompt != nil {
			return m.handleRetrustKey(msg)
		}
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit

		case "T":
			if pe := pinMismatch(m.walletManager.GetStateHeader()); pe != nil {
				m.retrustPrompt = pe
				m.retrustErr = nil
				return m, nil
			}

		// Arrow key navigation
		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
				// Snap highlight immediately to avoid perceived input lag.
				m.cursorY = float64(m.cursor)
				m.cursorVel = 0
			}
		case "down", "j":
			if m.cursor < dashboardMenuItems-1 {
				m.cursor++
				// Snap highlight immediately to avoid perceived input lag.
				m.cursorY = float64(m.cursor)
				m.cursorVel = 0
			}

		// Enter selects current cursor position
		case "enter":
			switch m.cursor {
			case 0: // Receive
				return m, Navigate(StateReceive)
			case 1: // Send
				return m, Navigate(StateSend)
			case 2: // History
				return m, Navigate(StateTransactionHistory)
			case 3: // Addresses
				return m, Navigate(StateAddresses)
			case 4: // UTXOs
				return m, Navigate(StateUTXOs)
			case 5: // Fees
				return m, Navigate(StateFees)
			case 6: // Settings
				return m, Navigate(StateSettings)
			case 7: // Help
				return m, Navigate(StateHelp)
			case 8: // Quit
				return m, tea.Quit
			}

		// Letter shortcuts still work
		case "r":
			return m, Navigate(StateReceive)
		case "s":
			return m, Navigate(StateSend)
		case "h":
			return m, Navigate(StateTransactionHistory)
		case "a":
			return m, Navigate(StateAddresses)
		case "u":
			return m, Navigate(StateUTXOs)
		case "F":
			return m, Navigate(StateFees)
		case "t":
			return m, Navigate(StateSettings)
		case "?":
			return m, Navigate(StateHelp)
		}
	}

	// Update balance animation - use tolerance to prevent infinite loop
	// Floating point comparison needs epsilon to avoid CPU spin
	const epsilon = 0.01
	diff := m.balanceTarget - m.balanceValue
	if diff < 0 {
		diff = -diff
	}
	if diff > epsilon {
		m.balanceValue, m.balanceVel = m.balanceSpring.Update(
			m.balanceValue,
			m.balanceVel,
			m.balanceTarget,
		)
		cmds = append(cmds, tea.Tick(time.Second/60, func(t time.Time) tea.Msg {
			return TickMsg(t)
		}))
	} else {
		// Snap to target when close enough to stop animation
		m.balanceValue = m.balanceTarget
		m.balanceVel = 0
	}

	return m, tea.Batch(cmds...)
}

func (m MainDashboardModel) View() string {
	grid := m.viewGrid()
	state := m.walletManager.GetStateHeader()
	if panel := m.renderRetrustPanel(state); panel != "" {
		return lipgloss.JoinVertical(lipgloss.Left, grid, panel)
	}
	return grid
}

// CapturesTextInput keeps root-level shortcuts out of the re-trust prompt.
func (m MainDashboardModel) CapturesTextInput() bool {
	return m.retrustPrompt != nil
}

func (m MainDashboardModel) viewGrid() string {
	// Get unified state for status display
	state := m.walletManager.GetStateHeader()
	displayUnit := m.getDisplayUnit()

	// Determine layout mode based on terminal width
	singleColumn := m.width < 80

	var colWidth int
	if singleColumn {
		// Single column: use full width minus borders
		colWidth = m.width - 2
		if colWidth < 30 {
			colWidth = 30
		}
	} else {
		// Two columns: subtract gap (2) + borders (2 per column = 4)
		colWidth = (m.width - 6) / 2
		if colWidth < 30 {
			colWidth = 30
		}
		if colWidth > 60 {
			colWidth = 60
		}
	}

	// --- Wallet Info Box ---
	contentWidth := colWidth - 6 // borders and horizontal padding
	if contentWidth < 10 {
		contentWidth = 10
	}
	walletName := walletNameWithBadge(m.walletManager.GetWalletName(), m.walletManager.HasPassphrase(), contentWidth)
	walletTitle := styles.HighlightText.Render(walletName)

	// Add multisig indicator if applicable
	if m.walletManager.IsMultisig() {
		config := m.walletManager.GetMultisigConfig()
		if config != nil {
			walletTitle += " " + styles.DimText.Render(fmt.Sprintf("(%d-of-%d multisig)", config.M, config.N))
		}
	}

	// Status indicator
	var statusIndicator string
	switch state.Status {
	case wallet.SyncStatusDisconnected:
		statusIndicator = styles.DimText.Render("○ Disconnected")
	case wallet.SyncStatusConnecting:
		msg := "Connecting..."
		if state.StatusMsg != "" {
			msg = state.StatusMsg
		}
		statusIndicator = m.spinner.View() + " " + styles.StatusConnectingStyle.Render(msg)
	case wallet.SyncStatusConnected:
		dotStyle := m.breathingDotStyle(styles.PastelBlue)
		statusIndicator = dotStyle.Render("●") + " " + styles.StatusConnectedStyle.Render("Connected")
	case wallet.SyncStatusSyncing:
		msg := "Syncing..."
		if state.StatusMsg != "" {
			msg = state.StatusMsg
		}
		statusIndicator = m.spinner.View() + " " + styles.StatusSyncingStyle.Render(msg)
	case wallet.SyncStatusSynced:
		dotStyle := m.breathingDotStyle(styles.PastelGreen)
		statusIndicator = dotStyle.Render("●") + " " + dotStyle.Render("Synced") +
			styles.DimText.Render(fmt.Sprintf(" · block %d", state.BlockHeight)+syncAgeSuffix(time.Now(), state.LastSyncAt))
	case wallet.SyncStatusError:
		errMsg := "Error"
		if state.LastError != nil {
			errMsg = state.LastError.Error()
			errMsg = truncateRunes(errMsg, 33, "...")
		}
		if pinMismatch(state) != nil {
			errMsg = "Server key changed"
		}
		statusIndicator = styles.StatusErrorStyle.Render("● " + errMsg)
	case wallet.SyncStatusReconnecting:
		statusIndicator = m.spinner.View() + " " + styles.StatusConnectingStyle.Render(reconnectStatus(time.Now(), state))
	}

	// Balance display
	displayBalance := state.Balance
	if state.Balance == 0 && m.balance > 0 {
		displayBalance = m.balance
	}
	var balanceDisplay string
	if m.err != nil {
		balanceDisplay = styles.ErrorText.Render(fmt.Sprintf("Error: %v", m.err))
	} else {
		balanceFormatted := wallet.FormatAmount(displayBalance, displayUnit)
		balanceDisplay = styles.DimText.Render("Balance: ") +
			styles.BalanceValueStyle.Render(maskAmount(balanceFormatted, m.stealth))
	}

	// Script type, followed by the TESTNET4 tag on test-network wallets.
	// Mainnet wallets show no network label.
	scriptType, _, _ := m.walletManager.GetScriptType()
	walletMeta := styles.DimText.Render(scriptTypeDisplayName(scriptType))
	if b := renderNetworkBadge(walletNetwork(m.walletManager)); b != "" {
		walletMeta += "  " + b
	}
	isLoading := state.Status == wallet.SyncStatusConnecting || state.Status == wallet.SyncStatusSyncing

	// Build wallet info box content
	stealthLine := stealthBadge(m.stealth)
	pendingLine := pendingCountChip(m.pendingTxCount)
	walletInfoContent := walletTitle + "\n" +
		statusIndicator + "\n" + stealthLine + "\n" +
		balanceDisplay + "\n" + pendingLine + "\n\n" +
		walletMeta

	// --- Recent Activity Box ---
	var recentActivityContent string
	if isLoading {
		recentActivityContent = styles.DimText.Render("Loading...")
	} else {
		recentActivityContent = m.renderRecentTransactions(displayUnit, state.BlockHeight)
	}
	recentActivityText := styles.BoldText.Render("Recent Activity") + "\n\n" + recentActivityContent

	// --- Fee Estimates Box ---
	feeContent := m.renderFeeEstimates(state.FeeEstimates)
	feeText := styles.BoldText.Render("Network Fees") + "\n" + feeContent

	// --- Menu Box ---
	menuOptions := []struct {
		key  string
		desc string
	}{
		{"r", "Receive"},
		{"s", "Send"},
		{"h", "History"},
		{"a", "Addresses"},
		{"u", "UTXOs"},
		{"F", "Fees"},
		{"t", "Settings"},
		{"?", "Help"},
		{"q", "Quit"},
	}

	var menuList string
	for i, opt := range menuOptions {
		line := "  " + opt.key + "  " + opt.desc
		if i == m.cursor {
			menuList += styles.SelectedItemStyle.Render("▶ "+opt.key+"  "+opt.desc) + "\n"
		} else {
			menuList += styles.UnselectedItemStyle.Render(line) + "\n"
		}
	}
	menuList = strings.TrimSuffix(menuList, "\n")

	menuText := styles.BoldText.Render("Menu") + "\n" + menuList

	// Normalize card heights based on content so borders stay the same size in all states.
	uniformContentHeight := max(
		lipgloss.Height(walletInfoContent),
		lipgloss.Height(recentActivityText),
		lipgloss.Height(feeText),
		lipgloss.Height(menuText),
	)
	walletInfoBox := styles.BoxStyle.MarginBottom(0).Width(colWidth + 2).Height(uniformContentHeight + 2).Render(walletInfoContent)
	recentActivityBox := styles.InfoBoxStyle.MarginBottom(0).Width(colWidth + 2).Height(uniformContentHeight + 2).Render(recentActivityText)
	feeBox := styles.FeeBoxStyle.Width(colWidth + 2).Height(uniformContentHeight + 2).Render(feeText)
	menuBox := styles.MenuBoxStyle.Width(colWidth + 2).Height(uniformContentHeight + 2).Render(menuText)

	// --- Layout ---
	if singleColumn {
		// Narrow terminal: stack all boxes vertically
		return lipgloss.JoinVertical(lipgloss.Left,
			walletInfoBox,
			recentActivityBox,
			feeBox,
			menuBox,
		)
	}

	// Two-column layout
	leftColumn := lipgloss.JoinVertical(lipgloss.Left,
		walletInfoBox,
		feeBox,
	)

	rightColumn := lipgloss.JoinVertical(lipgloss.Left,
		recentActivityBox,
		menuBox,
	)

	return lipgloss.JoinHorizontal(lipgloss.Top,
		leftColumn,
		"  ",
		rightColumn,
	)
}

// pendingHighlightRow returns the displayed row to highlight on landing: the
// just-broadcast transaction when it is pending, otherwise the first pending
// row. It returns -1 when nothing should be highlighted.
func (m MainDashboardModel) pendingHighlightRow(maxTxs int) int {
	if m.highlightPendingTxID == "" {
		return -1
	}
	firstPending := -1
	for i := 0; i < maxTxs; i++ {
		if m.recentTxs[i].Status.Confirmed {
			continue
		}
		if m.recentTxs[i].TxID == m.highlightPendingTxID {
			return i
		}
		if firstPending == -1 {
			firstPending = i
		}
	}
	return firstPending
}

// renderRecentTransactions renders a compact list of recent transactions
func (m MainDashboardModel) renderRecentTransactions(unit wallet.DisplayUnit, blockHeight int64) string {
	if len(m.recentTxs) == 0 {
		return styles.DimText.Render("No payments yet.") + "\n" +
			dimKeyHint("Press ", "r", " to receive your first one.")
	}

	var lines []string
	maxTxs := 4
	if m.height > 0 && m.height < 30 {
		maxTxs = 3
	}
	if m.height > 0 && m.height < 22 {
		maxTxs = 2
	}
	if len(m.recentTxs) < maxTxs {
		maxTxs = len(m.recentTxs)
	}
	highlightRow := m.pendingHighlightRow(maxTxs)

	for i := 0; i < maxTxs; i++ {
		tx := m.recentTxs[i]

		// Analyze transaction
		analysis := m.analyzeTransactionSimple(tx, m.ourAddresses)

		// Format time - include year if not current year
		timeStr := "pending"
		if tx.Status.Confirmed && tx.Status.BlockTime > 0 {
			t := time.Unix(tx.Status.BlockTime, 0)
			now := time.Now()
			if t.Year() == now.Year() {
				timeStr = t.Format("Jan 2")
			} else {
				timeStr = t.Format("Jan 02 '06")
			}
		}

		// Format amount
		absAmount := analysis.NetAmount
		if absAmount < 0 {
			absAmount = -absAmount
		}
		amountStr := maskAmount(wallet.FormatAmountCompact(absAmount, unit), m.stealth)

		// Direction indicator
		directionGlyph := "↓"
		direction := styles.TxDirectionInStyle.Render("↓")
		switch analysis.Type {
		case "↑ OUT":
			directionGlyph = "↑"
			direction = styles.TxDirectionOutStyle.Render("↑")
		case "⟲ SELF":
			directionGlyph = "⟲"
			direction = styles.DimText.Render("⟲")
		}

		// Compact confirmation indicator. Glyphs are limited to ones that
		// render one cell wide in common terminal fonts; wider fallback
		// glyphs pushed the box border out of line.
		confIndicator := ""
		confPlain := ""
		if !tx.Status.Confirmed {
			confIndicator = styles.WarningText.Render(" ○ pending")
			confPlain = " ○ pending"
		} else if blockHeight > 0 && tx.Status.BlockHeight > 0 {
			confirmations := blockHeight - tx.Status.BlockHeight + 1
			if confirmations >= 1 && confirmations < 6 {
				confIndicator = styles.DimText.Render(fmt.Sprintf(" ○ %d/6", confirmations))
				confPlain = fmt.Sprintf(" ○ %d/6", confirmations)
			}
			// For 6+ confirmations, no indicator needed (fully confirmed)
		}

		var line string
		if i == highlightRow {
			line = styles.HighlightText.Render(fmt.Sprintf("%s %s %s%s",
				directionGlyph, timeStr, amountStr, confPlain))
		} else {
			line = fmt.Sprintf("%s %s %s%s",
				direction,
				styles.DimText.Render(timeStr),
				amountStr,
				confIndicator,
			)
		}
		lines = append(lines, line)
	}

	if m.recentTxTotal > maxTxs {
		lines = append(lines, styles.DimText.Render(fmt.Sprintf("  +%d more", m.recentTxTotal-maxTxs)))
	}

	return strings.Join(lines, "\n")
}

// analyzeTransactionSimple is a simplified version of transaction analysis for dashboard
func (m MainDashboardModel) analyzeTransactionSimple(tx api.Transaction, ourAddresses map[string]bool) struct {
	Type      string
	NetAmount api.Satoshi
} {
	var totalIn, totalOut api.Satoshi

	// Sum our inputs
	for _, vin := range tx.Vin {
		if vin.Prevout != nil && ourAddresses[vin.Prevout.ScriptpubkeyAddress] {
			totalIn += vin.Prevout.Value
		}
	}

	// Sum our outputs
	for _, vout := range tx.Vout {
		if ourAddresses[vout.ScriptpubkeyAddress] {
			totalOut += vout.Value
		}
	}

	netAmount := totalOut - totalIn
	txType := "↓ IN"
	if netAmount < 0 {
		txType = "↑ OUT"
	} else if totalIn > 0 && totalOut > 0 && netAmount <= 0 {
		// Self-send: we funded it and received change
		txType = "⟲ SELF"
	}

	return struct {
		Type      string
		NetAmount api.Satoshi
	}{txType, netAmount}
}

// renderFeeEstimates renders network fee estimates from the connected backend
// (Electrum blockchain.estimatefee or Core estimatesmartfee). Missing rates
// are shown as unavailable — never invented.
func (m MainDashboardModel) renderFeeEstimates(fees *api.FeeEstimates) string {
	if fees == nil {
		return styles.DimText.Render("Unavailable")
	}

	format := func(rate float64) string {
		if rate <= 0 {
			return "unavailable"
		}
		return fmt.Sprintf("%s sat/vB", formatFeeRate(rate))
	}

	lines := []string{
		fmt.Sprintf("%s %s",
			styles.DimText.Render("High:"),
			styles.HighlightText.Render(format(fees.FastestFee))),
		styles.DimText.Render("  Next block"),
		"",
		fmt.Sprintf("%s %s",
			styles.DimText.Render("Med: "),
			styles.HighlightText.Render(format(fees.HalfHourFee))),
		styles.DimText.Render("  Within 30 min"),
		"",
		fmt.Sprintf("%s %s",
			styles.DimText.Render("Low: "),
			styles.HighlightText.Render(format(fees.EconomyFee))),
		styles.DimText.Render("  Within 1 hour"),
	}

	return strings.Join(lines, "\n")
}

// scriptTypeDisplayName returns a human-readable name for a script type
func scriptTypeDisplayName(st wallet.ScriptType) string {
	switch st {
	case wallet.ScriptTypeP2PKH:
		return "Legacy"
	case wallet.ScriptTypeP2SHP2WPKH:
		return "Nested SegWit"
	case wallet.ScriptTypeP2WPKH:
		return "Native SegWit"
	case wallet.ScriptTypeP2TR:
		return "Taproot"
	case wallet.ScriptTypeP2SH:
		return "P2SH Multisig"
	case wallet.ScriptTypeP2SHP2WSH:
		return "Nested Multisig"
	case wallet.ScriptTypeP2WSH:
		return "Native Multisig"
	default:
		return "SegWit"
	}
}

// breathingDotStyle returns a lipgloss style with a pulsing brightness for status dots.
// Uses a slow sine wave (3-second cycle) to blend between a dim and bright variant.
func (m MainDashboardModel) breathingDotStyle(baseColor color.Color) lipgloss.Style {
	// 5 FPS tick with a 30-frame cycle => ~6 seconds per pulse.
	// Keep it smooth but visibly noticeable.
	phase := 2 * math.Pi * float64(m.pulseFrame%30) / 30.0
	raw := 0.5 + 0.5*math.Sin(phase)
	brightness := 0.25 + 0.75*math.Pow(raw, 0.65)
	brightColor, _ := colorful.MakeColor(baseColor)
	mutedColor, _ := colorful.MakeColor(styles.TextMuted)
	mutedBase := brightColor.BlendLab(mutedColor, 0.55)
	blended := mutedBase.BlendLab(brightColor, brightness)
	return lipgloss.NewStyle().Foreground(lipgloss.Color(blended.Hex()))
}

// getDisplayUnit returns the cached display unit (BIP-177)
func (m MainDashboardModel) getDisplayUnit() wallet.DisplayUnit {
	if m.displayUnit == "" {
		return wallet.DisplayUnitBTC
	}
	return m.displayUnit
}

// pendingCountChip renders the header pending counter. A zero count returns
// an empty string so the reserved header line stays blank.
func pendingCountChip(count int) string {
	if count <= 0 {
		return ""
	}
	return styles.WarningText.Render(fmt.Sprintf("○ %d pending", count))
}

// renderNetworkBadge returns a TESTNET4 tag for test-network wallets and ""
// for mainnet, which is the normal, unlabeled state.
func renderNetworkBadge(network string) string {
	if network == wallet.NetworkMainnet {
		return ""
	}
	return styles.NetworkBadgeStyle.Render("TESTNET4")
}

// walletNetwork returns the active wallet's network, defaulting to testnet4
// when no wallet is loaded.
func walletNetwork(w WalletService) string {
	if w == nil {
		return wallet.NetworkTestnet
	}
	if n := w.GetNetwork(); n != "" {
		return n
	}
	return wallet.NetworkTestnet
}

// syncAgeSuffix returns " · 3m ago" for the time since the last completed
// sync, or "" when the wallet has not synced yet.
func syncAgeSuffix(now, last time.Time) string {
	if last.IsZero() {
		return ""
	}
	return " · " + formatAge(now.Sub(last))
}

func formatAge(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d/time.Minute))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d/time.Hour))
	default:
		return fmt.Sprintf("%dd ago", int(d/(24*time.Hour)))
	}
}

// reconnectStatus is the status line while the server is unreachable,
// e.g. "Reconnecting in 8s (attempt 3)". It fits the 33-column status slot.
func reconnectStatus(now time.Time, state wallet.WalletStateSnapshot) string {
	msg := "Reconnecting..."
	if wait := state.NextReconnectAt.Sub(now).Round(time.Second); wait >= time.Second {
		msg = fmt.Sprintf("Reconnecting in %ds", int(wait/time.Second))
	}
	if state.ReconnectAttempt > 1 {
		msg += fmt.Sprintf(" (attempt %d)", state.ReconnectAttempt)
	}
	return msg
}
