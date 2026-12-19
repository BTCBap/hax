package models

import (
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/logsafe"
	"github.com/BTCBap/hax/internal/ui/alert"
	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

var debugEnabled = len(os.Getenv("DEBUG")) > 0

func debugLog(format string, args ...interface{}) {
	if debugEnabled {
		// Redact addresses, txids, and derivation paths from the log.
		log.Print(logsafe.Redact(fmt.Sprintf(format, args...)))
	}
}

// AppState represents the current screen/state of the application
type AppState int

const (
	StateSplash AppState = iota
	StateConnectionSetup
	StateWalletSetup
	StateUnlock
	StateMainDashboard
	StateReceive
	StateSend
	StateTransactionHistory
	StateAddresses
	StateUTXOs
	StateFees
	StateSettings
	StateHelp
)

const (
	AlertTypeNewTx    = "new_tx"
	AlertTypeNewBlock = "new_block"
	AlertTypeError    = "error"
)

type NewTransactionNotification struct {
	Address string
	Gen     int // listener generation that produced it
}

type NewBlockNotification struct {
	Height int64
	Gen    int // listener generation that produced it
}

// StateChangedMsg broadcasts wallet state updates to screen models.
type StateChangedMsg struct {
	State wallet.WalletStateSnapshot
	// Session is the wallet session that produced the update.
	Session int
}

// SwitchWalletMsg asks root to lock the current wallet and return to the
// wallet selection list.
type SwitchWalletMsg struct{}

// StealthToggledMsg tells screen models whether balances and amounts are hidden.
type StealthToggledMsg struct {
	On bool
}

// ThemeChangedMsg tells screens that the palette changed, so models that cache
// styles at construction can rebuild them.
type ThemeChangedMsg struct{}

// screenModel is the interface each child screen implements. Its View still
// returns a plain string; RootModel wraps that content in a tea.View.
type screenModel interface {
	Init() tea.Cmd
	Update(tea.Msg) (screenModel, tea.Cmd)
	View() string
}

// textInputCapturer reports whether a screen is reading raw text input. Root
// global single-letter shortcuts must not intercept keys on those screens.
type textInputCapturer interface {
	CapturesTextInput() bool
}

// RootModel is the top-level model that manages all screens
type RootModel struct {
	state  AppState
	width  int
	height int

	splashModel             screenModel
	connectionSetupModel    screenModel
	walletSetupModel        screenModel
	unlockModel             screenModel
	mainDashboardModel      screenModel
	receiveModel            screenModel
	sendModel               screenModel
	transactionHistoryModel screenModel
	addressesModel          screenModel
	utxosModel              screenModel
	feesModel               screenModel
	settingsModel           screenModel
	helpModel               screenModel

	alertModel alert.AlertModel

	walletManager WalletService
	configManager *config.ConfigManager
	walletLoaded  bool
	err           error

	// stealth hides balances and amounts on balance screens.
	stealth bool

	contentViewport viewport.Model

	// Prevent inertial wheel carryover across screen transitions.
	suppressWheelActive   bool
	suppressWheelMaxUntil time.Time
	suppressWheelToken    int

	// Auto-lock: time of the last key or mouse input while unlocked.
	lastActivity     time.Time
	autoLockOverride time.Duration // tests only; <0 disables
	listenerStarted  bool
	// listenGen and listenStop tie the notification listener to one
	// backend. A backend change bumps the generation and closes the stop
	// channel so the old listener exits and a new one subscribes.
	listenGen  int
	listenStop chan struct{}
	// setupNetwork, when set, preselects the network offered by the next
	// connection setup screen.
	setupNetwork string
}

const (
	wheelSuppressAfterKey    = 220 * time.Millisecond
	wheelSuppressAfterNav    = 260 * time.Millisecond
	wheelSuppressQuietWindow = 180 * time.Millisecond
	wheelSuppressMaxWindow   = 3 * time.Second
)

// usesRootViewport reports whether the active screen should use root-level overflow scrolling.
func (m RootModel) usesRootViewport() bool {
	switch m.state {
	case StateAddresses, StateSend, StateSettings, StateWalletSetup, StateHelp, StateUTXOs, StateFees, StateTransactionHistory:
		return false
	default:
		return true
	}
}

// NavigateMsg is used to switch between screens
type NavigateMsg struct {
	Target  AppState
	Refresh bool // If true, trigger a balance refresh on dashboard
	// FeeBumpTxID opens the send screen to speed up this transaction.
	FeeBumpTxID string
	// FeeBumpRate pre-fills the speed-up fee step when non-zero.
	FeeBumpRate float64
	// PendingTxID marks a just-broadcast transaction to highlight on the dashboard.
	PendingTxID string
}

// Navigate returns a Cmd that navigates to a new screen
func Navigate(target AppState) tea.Cmd {
	return func() tea.Msg {
		return NavigateMsg{Target: target, Refresh: false}
	}
}

// ErrorMsg represents an error that occurred
type ErrorMsg struct {
	Err error
}

// ScreenActiveMsg is sent when a screen becomes visible again.
type ScreenActiveMsg struct{}

type SuppressWheelMsg struct {
	Duration time.Duration
}

type wheelSuppressReleaseMsg struct {
	Token int
}

// SuppressWheelFor returns a command that asks root to suppress wheel events globally.
func SuppressWheelFor(d time.Duration) tea.Cmd {
	return func() tea.Msg {
		return SuppressWheelMsg{Duration: d}
	}
}

func scheduleWheelSuppressRelease(token int, after time.Duration) tea.Cmd {
	return tea.Tick(after, func(time.Time) tea.Msg {
		return wheelSuppressReleaseMsg{Token: token}
	})
}

// NewRootModel creates a new root model
func NewRootModel(walletManager WalletService, configManager *config.ConfigManager) RootModel {
	alertModel := alert.NewAlertModel(80, 3)

	stealth := false
	if configManager != nil {
		if cfg, err := configManager.Load(); err == nil && cfg != nil {
			stealth = cfg.StealthMode
		}
	}

	registerAlertTypes(alertModel)

	vp := viewport.New()
	vp.MouseWheelEnabled = true
	vp.MouseWheelDelta = 1
	vp.KeyMap.PageDown = key.NewBinding(key.WithKeys("pgdown"))
	vp.KeyMap.PageUp = key.NewBinding(key.WithKeys("pgup"))
	vp.KeyMap.HalfPageUp.SetEnabled(false)
	vp.KeyMap.HalfPageDown.SetEnabled(false)
	vp.KeyMap.Up.SetEnabled(false)
	vp.KeyMap.Down.SetEnabled(false)

	return RootModel{
		state:           StateSplash,
		walletLoaded:    false,
		walletManager:   walletManager,
		configManager:   configManager,
		splashModel:     NewSplashModel(),
		alertModel:      *alertModel,
		contentViewport: vp,
		listenStop:      make(chan struct{}),
		stealth:         stealth,
	}
}

// registerAlertTypes points root's notification types at the current palette.
// It runs again when the terminal background changes.
func registerAlertTypes(alertModel *alert.AlertModel) {
	alertModel.RegisterNewAlertType(alert.AlertDefinition{
		Key:       AlertTypeNewTx,
		ForeColor: styles.Hex(styles.AlertNewTx),
		Prefix:    "⚡",
	})
	alertModel.RegisterNewAlertType(alert.AlertDefinition{
		Key:       AlertTypeNewBlock,
		ForeColor: styles.Hex(styles.AlertNewBlock),
		Prefix:    "🧱",
	})
	alertModel.RegisterNewAlertType(alert.AlertDefinition{
		Key:       AlertTypeError,
		ForeColor: styles.Hex(styles.AlertTxError),
		Prefix:    "⚠",
	})
}

// Init initializes the root model
func (m RootModel) Init() tea.Cmd {
	var cmds []tea.Cmd

	cmds = append(cmds, m.alertModel.Init())

	if m.splashModel != nil {
		cmds = append(cmds, m.splashModel.Init())
	}
	cmds = append(cmds, scheduleIdleCheck())
	// Keep the dark palette when the terminal does not answer.
	cmds = append(cmds, tea.RequestBackgroundColor)

	return tea.Batch(cmds...)
}

// walletDataMsgSession returns the wallet session stamped on messages that
// carry wallet-scoped async results.
func walletDataMsgSession(msg tea.Msg) (int, bool) {
	switch msg := msg.(type) {
	case BalanceMsg:
		return msg.Session, true
	case StateChangedMsg:
		return msg.Session, true
	case TransactionsMsg:
		return msg.Session, true
	case PostBroadcastRefreshDoneMsg:
		return msg.Session, true
	case BalanceChangeMsg:
		return msg.Session, true
	case FeeEstimatesMsg:
		return msg.Session, true
	case UTXOsMsg:
		return msg.Session, true
	case FeesMsg:
		return msg.Session, true
	case FeeHistogramMsg:
		return msg.Session, true
	case ConnectionDiagnosticsMsg:
		return msg.Session, true
	case AddressGeneratedMsg:
		return msg.Session, true
	case HWIVerifyMsg:
		return msg.Session, true
	case SpeedUpFeeEstimatesMsg:
		return msg.Session, true
	case QRFrameTickMsg:
		return msg.Session, true
	case TxPreviewMsg:
		return msg.Session, true
	case BroadcastMsg:
		return msg.Session, true
	case PSBTExportMsg:
		return msg.Session, true
	case RawHexExportMsg:
		return msg.Session, true
	case PSBTFileMsg:
		return msg.Session, true
	case HWIEnumerateMsg:
		return msg.Session, true
	case HWISignMsg:
		return msg.Session, true
	case FeeBumpInfoMsg:
		return msg.Session, true
	case WalletListMsg:
		return msg.Session, true
	case UnlockResultMsg:
		return msg.Session, true
	case SyncResultMsg:
		return msg.Session, true
	}
	return 0, false
}

func isUnlockScreenMsg(msg tea.Msg) bool {
	switch msg.(type) {
	case WalletListMsg, UnlockResultMsg, SyncResultMsg:
		return true
	}
	return false
}

// dropWalletSessionMsg reports whether a wallet-scoped async result belongs to
// an earlier wallet session or arrived while no wallet screen is active.
func (m RootModel) dropWalletSessionMsg(msg tea.Msg) bool {
	session, ok := walletDataMsgSession(msg)
	if !ok {
		return false
	}
	if session != 0 && session != walletSessionOf(m.walletManager) {
		return true
	}
	if isUnlockScreenMsg(msg) {
		return m.state != StateUnlock
	}
	switch m.state {
	case StateWalletSetup, StateUnlock:
		return true
	}
	return m.walletManager == nil || !m.walletManager.IsUnlocked()
}

// Update handles messages and updates the model
func (m RootModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmd tea.Cmd
	var cmds []tea.Cmd

	switch msg.(type) {
	case tea.KeyPressMsg, tea.PasteMsg, tea.MouseMsg:
		m.lastActivity = time.Now()
	}

	if m.dropWalletSessionMsg(msg) {
		return m, nil
	}

	switch msg := msg.(type) {
	case idleCheckMsg:
		if m.shouldAutoLock(time.Time(msg)) {
			locked, cmd := m.autoLock()
			return locked, tea.Batch(cmd, scheduleIdleCheck())
		}
		return m, scheduleIdleCheck()

	case tea.KeyPressMsg:
		m.suppressWheelActive = true
		m.suppressWheelMaxUntil = time.Now().Add(wheelSuppressMaxWindow)
		m.suppressWheelToken++
		cmds = append(cmds, scheduleWheelSuppressRelease(m.suppressWheelToken, wheelSuppressAfterKey))

		if msg.String() == "ctrl+c" {
			clearClipboard()
			return m, tea.Quit
		}
		if msg.String() == "ctrl+t" {
			cmds = append(cmds, m.alertModel.NewAlertCmd(AlertTypeNewTx, "Test alert - notifications working!"))
		}
		if msg.String() == "z" && !modelCapturesTextInput(m.getActiveModel()) {
			m.stealth = !m.stealth
			cmds = append(cmds, m.broadcastStealth())
			if cmd := persistStealth(m.configManager, m.stealth); cmd != nil {
				cmds = append(cmds, cmd)
			}
			return m, tea.Batch(cmds...)
		}
		if msg.String() == "L" && !modelCapturesTextInput(m.getActiveModel()) && m.canSwitchWallet() {
			switched, switchCmd := m.switchWallet()
			cmds = append(cmds, switchCmd)
			return switched, tea.Batch(cmds...)
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.contentViewport.SetWidth(msg.Width)
		m.contentViewport.SetHeight(msg.Height)
	case tea.BackgroundColorMsg:
		styles.SetDarkBackground(msg.IsDark())
		cmds = append(cmds, m.refreshTheme())
	case BackendChosenMsg:
		return m, m.applySavedBackend(msg.Then, msg.FallbackBackend)
	case ChooseServerMsg:
		m.setupNetwork = msg.Network
		return m.Update(NavigateMsg{Target: StateConnectionSetup})
	case BackendChangedMsg:
		if msg.Err != nil {
			return m, tea.Batch(
				m.alertModel.NewAlertCmd(AlertTypeError, "Server not changed: "+msg.Err.Error()),
				Navigate(msg.Then))
		}
		var restart tea.Cmd
		m, restart = m.restartListener()
		m.clearPerServerCaches()
		navModel, navCmd := m.Update(NavigateMsg{
			Target:  msg.Then,
			Refresh: msg.Then == StateMainDashboard,
		})
		return navModel, tea.Batch(restart, navCmd)
	case NavigateMsg:
		prevState := m.state

		// Screens that hold passwords, seeds, or RPC credentials are
		// dropped when we leave them so they do not stay resident.
		if msg.Target != StateUnlock {
			m.unlockModel = nil
		}
		if msg.Target != StateWalletSetup {
			m.walletSetupModel = nil
		}
		if msg.Target != StateConnectionSetup {
			m.connectionSetupModel = nil
		}

		m.state = msg.Target
		m.contentViewport.GotoTop()
		m.suppressWheelActive = true
		m.suppressWheelMaxUntil = time.Now().Add(wheelSuppressMaxWindow)
		m.suppressWheelToken++
		cmds = append(cmds, scheduleWheelSuppressRelease(m.suppressWheelToken, wheelSuppressAfterNav))

		var isNewModel bool
		switch msg.Target {
		case StateConnectionSetup:
			returnToSettings := prevState == StateSettings
			cs := NewConnectionSetupModel(m.configManager, returnToSettings)
			cs.returnToUnlock = prevState == StateUnlock
			if returnToSettings && m.walletManager != nil && m.walletManager.IsUnlocked() {
				cs.setNetwork(m.walletManager.GetNetwork())
			}
			if m.setupNetwork != "" {
				cs.setNetwork(m.setupNetwork)
				m.setupNetwork = ""
			}
			m.connectionSetupModel = cs
			isNewModel = true
		case StateWalletSetup:
			if m.walletSetupModel == nil {
				m.walletSetupModel = NewWalletSetupModel(m.walletManager, m.configManager)
				isNewModel = true
			}
		case StateUnlock:
			m.unlockModel = NewUnlockModel(m.walletManager)
			isNewModel = true
		case StateMainDashboard:
			if m.mainDashboardModel == nil {
				m.mainDashboardModel = NewMainDashboardModel(m.walletManager, m.configManager)
				isNewModel = true
				m.lastActivity = time.Now()
				// One listener per process; it keeps re-arming itself, so
				// re-creating the dashboard after an auto-lock must not
				// start a second one.
				if !m.listenerStarted {
					m.listenerStarted = true
					debugLog("[ROOT] Starting notification listener for dashboard")
					cmds = append(cmds, StartListeningWithSubscriptions(m.walletManager, m.listenGen, m.listenStop))
				}
			}
		case StateReceive:
			m.receiveModel = NewReceiveModel(m.walletManager)
			isNewModel = true
		case StateSend:
			state := m.walletManager.GetState()
			var sendModel SendModel
			if msg.FeeBumpTxID != "" {
				if msg.FeeBumpRate > 0 {
					sendModel = NewFeeBumpModelWithRate(m.walletManager, msg.FeeBumpTxID, msg.FeeBumpRate, state.Balance, state.UTXOs)
				} else {
					sendModel = NewFeeBumpModel(m.walletManager, msg.FeeBumpTxID, state.Balance, state.UTXOs)
				}
			} else {
				sendModel = NewSendModel(m.walletManager, state.Balance, state.UTXOs)
			}
			sendModel.configManager = m.configManager
			sendModel.resolveFeeSource()
			m.sendModel = sendModel
			m.sendModel = applyExplorerURL(m.sendModel, m.explorerURLSetting())
			isNewModel = true
		case StateTransactionHistory:
			if m.transactionHistoryModel == nil {
				m.transactionHistoryModel = NewTransactionHistoryModel(m.walletManager)
				isNewModel = true
			}
			m.transactionHistoryModel = applyExplorerURL(m.transactionHistoryModel, m.explorerURLSetting())
		case StateAddresses:
			m.addressesModel = NewAddressesModel(m.walletManager, m.configManager)
			isNewModel = true
		case StateUTXOs:
			m.utxosModel = NewUTXOsModel(m.walletManager, m.configManager)
			isNewModel = true
		case StateFees:
			m.feesModel = NewFeesModel(m.walletManager, m.configManager)
			isNewModel = true
		case StateSettings:
			if m.settingsModel == nil {
				m.settingsModel = NewSettingsModel(m.walletManager, m.configManager)
				isNewModel = true
			}
		case StateHelp:
			if m.helpModel == nil {
				m.helpModel = NewHelpModel(m.walletManager)
				isNewModel = true
			}
		}

		updateAlertAndReturn := func(otherCmd tea.Cmd) (RootModel, tea.Cmd) {
			var alertCmd tea.Cmd
			var outAlert tea.Model
			outAlert, alertCmd = m.alertModel.Update(msg)
			m.alertModel = outAlert.(alert.AlertModel)
			allCmds := append(cmds, alertCmd)
			if otherCmd != nil {
				allCmds = append(allCmds, otherCmd)
			}
			return m, tea.Batch(allCmds...)
		}

		if isNewModel {
			if m.width > 0 {
				sized, _ := m.getActiveModel().Update(tea.WindowSizeMsg{
					Width: m.width, Height: m.height,
				})
				m.setActiveModel(msg.Target, sized)
			}
			m.setActiveModel(msg.Target, applyStealth(m.getActiveModel(), m.stealth))
			if msg.Target == StateMainDashboard {
				m.highlightDashboardPendingTx(msg.PendingTxID)
			}
			if initializer, ok := m.getActiveModel().(interface{ Init() tea.Cmd }); ok {
				return updateAlertAndReturn(initializer.Init())
			}
		} else {
			activeModel := m.getActiveModel()
			if activeModel != nil {
				var activeCmd tea.Cmd
				var updated screenModel
				updated, activeCmd = activeModel.Update(ScreenActiveMsg{})
				m.setActiveModel(msg.Target, updated)
				if msg.Target == StateMainDashboard {
					m.highlightDashboardPendingTx(msg.PendingTxID)
				}
				if activeCmd != nil {
					return updateAlertAndReturn(activeCmd)
				}
			}
		}

		if msg.Refresh && msg.Target == StateMainDashboard {
			if m.mainDashboardModel != nil {
				var refreshCmd tea.Cmd
				m.mainDashboardModel, refreshCmd = m.mainDashboardModel.Update(RefreshBalanceMsg{})
				return updateAlertAndReturn(refreshCmd)
			}
		}

		return updateAlertAndReturn(nil)

	case SuppressWheelMsg:
		dur := msg.Duration
		if dur <= 0 {
			dur = wheelSuppressAfterNav
		}
		m.suppressWheelActive = true
		m.suppressWheelMaxUntil = time.Now().Add(wheelSuppressMaxWindow)
		m.suppressWheelToken++
		cmds = append(cmds, scheduleWheelSuppressRelease(m.suppressWheelToken, dur))

	case wheelSuppressReleaseMsg:
		if msg.Token != m.suppressWheelToken {
			break
		}
		if !m.suppressWheelMaxUntil.IsZero() && time.Now().After(m.suppressWheelMaxUntil) {
			m.suppressWheelActive = false
			break
		}
		m.suppressWheelActive = false

	case SwitchWalletMsg:
		if !m.canSwitchWallet() {
			return m, nil
		}
		switched, switchCmd := m.switchWallet()
		cmds = append(cmds, switchCmd)
		return switched, tea.Batch(cmds...)

	case ErrorMsg:
		m.err = msg.Err

	case BalanceMsg:
		if m.mainDashboardModel != nil {
			m.mainDashboardModel, cmd = m.mainDashboardModel.Update(msg)
			cmds = append(cmds, cmd)
		}
		var outAlert tea.Model
		outAlert, cmd = m.alertModel.Update(msg)
		m.alertModel = outAlert.(alert.AlertModel)
		cmds = append(cmds, cmd)
		return m, tea.Batch(cmds...)

	case UTXOsMsg:
	case StateChangedMsg:
		if m.mainDashboardModel != nil {
			m.mainDashboardModel, cmd = m.mainDashboardModel.Update(msg)
			cmds = append(cmds, cmd)
		}
		if m.sendModel != nil {
			m.sendModel, cmd = m.sendModel.Update(msg)
			cmds = append(cmds, cmd)
		}
		if m.receiveModel != nil {
			m.receiveModel, cmd = m.receiveModel.Update(msg)
			cmds = append(cmds, cmd)
		}
		if m.transactionHistoryModel != nil {
			m.transactionHistoryModel, cmd = m.transactionHistoryModel.Update(msg)
			cmds = append(cmds, cmd)
		}
		var outAlert tea.Model
		outAlert, cmd = m.alertModel.Update(msg)
		m.alertModel = outAlert.(alert.AlertModel)
		cmds = append(cmds, cmd)
		return m, tea.Batch(cmds...)

	case TransactionsMsg:
		if m.transactionHistoryModel != nil {
			m.transactionHistoryModel, cmd = m.transactionHistoryModel.Update(msg)
			cmds = append(cmds, cmd)
		}
		var outAlert tea.Model
		outAlert, cmd = m.alertModel.Update(msg)
		m.alertModel = outAlert.(alert.AlertModel)
		cmds = append(cmds, cmd)
		return m, tea.Batch(cmds...)

	case NewTransactionNotification:
		debugLog("[ROOT] NewTransactionNotification received: %s", msg.Address)
		if msg.Gen != m.listenGen {
			return m, nil // from a backend we no longer use
		}

		cmds = append(cmds, calculateAndShowBalanceChange(m.walletManager, &m.alertModel, msg.Gen))

	case PostBroadcastRefreshDoneMsg:
		debugLog("[ROOT] PostBroadcastRefreshDoneMsg received: change=%d", msg.BalanceChange)
		if msg.BalanceChange != 0 {
			var alertMsg string
			if msg.BalanceChange > 0 {
				btc := float64(msg.BalanceChange) / 100000000.0
				alertMsg = fmt.Sprintf("+%.8f BTC", btc)
			} else {
				btc := float64(-msg.BalanceChange) / 100000000.0
				alertMsg = fmt.Sprintf("-%.8f BTC", btc)
			}
			cmds = append(cmds, m.alertModel.NewAlertCmd(AlertTypeNewTx, alertMsg))
		}
		stateMsg := StateChangedMsg{State: msg.State}
		if m.mainDashboardModel != nil {
			m.mainDashboardModel, cmd = m.mainDashboardModel.Update(stateMsg)
			cmds = append(cmds, cmd)
		}
		if m.sendModel != nil {
			m.sendModel, cmd = m.sendModel.Update(stateMsg)
			cmds = append(cmds, cmd)
		}
		if m.transactionHistoryModel != nil {
			m.transactionHistoryModel, cmd = m.transactionHistoryModel.Update(stateMsg)
			cmds = append(cmds, cmd)
		}

	case BalanceChangeMsg:
		debugLog("[ROOT] BalanceChangeMsg received: change=%d", msg.Change)
		if msg.Gen != m.listenGen {
			return m, nil // from a listener or block check we no longer use
		}
		if msg.Change != 0 {
			var alertMsg string
			if msg.Change > 0 {
				btc := float64(msg.Change) / 100000000.0
				alertMsg = fmt.Sprintf("+%.8f BTC", btc)
			} else {
				btc := float64(-msg.Change) / 100000000.0
				alertMsg = fmt.Sprintf("-%.8f BTC", btc)
			}
			debugLog("[ROOT] Showing alert: %s", alertMsg)
			cmds = append(cmds, m.alertModel.NewAlertCmd(AlertTypeNewTx, alertMsg))
		} else {
			debugLog("[ROOT] Skipping notification - no balance change")
		}
		if msg.Gen == m.listenGen && !msg.FromBlock {
			cmds = append(cmds, ContinueListening(m.walletManager, m.listenGen, m.listenStop))
		}
		if m.mainDashboardModel != nil {
			m.mainDashboardModel, cmd = m.mainDashboardModel.Update(StateChangedMsg{State: msg.State})
			cmds = append(cmds, cmd)
		}
		if m.sendModel != nil {
			m.sendModel, cmd = m.sendModel.Update(StateChangedMsg{State: msg.State})
			cmds = append(cmds, cmd)
		}
		if m.transactionHistoryModel != nil {
			m.transactionHistoryModel, cmd = m.transactionHistoryModel.Update(StateChangedMsg{State: msg.State})
			cmds = append(cmds, cmd)
		}
		if msg.Change != 0 {
			cmds = append(cmds, asyncRefreshAndEmitState(m.walletManager))
		}

	case NewBlockNotification:
		debugLog("[ROOT] NewBlockNotification received: block %d", msg.Height)
		if msg.Gen != m.listenGen {
			return m, nil // from a backend we no longer use
		}
		cmds = append(cmds, m.alertModel.NewAlertCmd(AlertTypeNewBlock, fmt.Sprintf("New Block: #%d", msg.Height)))
		cmds = append(cmds, ContinueListening(m.walletManager, m.listenGen, m.listenStop))
		if b := m.walletManager.GetBackend(); b != nil && b.Type() == backend.BackendTypeRPC {
			// Core has no address subscriptions; a new block is when
			// confirmed payments show up, so check the balance now.
			cmds = append(cmds, balanceCheckAfterBlock(m.walletManager, m.listenGen))
		}

		m.walletManager.GetStatePtr().UpdateBlockHeight(msg.Height)
		stateMsg := StateChangedMsg{State: m.walletManager.GetState()}
		if m.mainDashboardModel != nil {
			m.mainDashboardModel, cmd = m.mainDashboardModel.Update(stateMsg)
			cmds = append(cmds, cmd)
		}
		if m.transactionHistoryModel != nil {
			m.transactionHistoryModel, cmd = m.transactionHistoryModel.Update(stateMsg)
			cmds = append(cmds, cmd)
		}
	}

	var alertCmd tea.Cmd
	var outAlert tea.Model
	outAlert, alertCmd = m.alertModel.Update(msg)
	m.alertModel = outAlert.(alert.AlertModel)
	if alertCmd != nil {
		cmds = append(cmds, alertCmd)
	}

	if mouseMsg, ok := msg.(tea.MouseMsg); ok {
		if m.suppressWheelActive {
			if !m.suppressWheelMaxUntil.IsZero() && time.Now().After(m.suppressWheelMaxUntil) {
				m.suppressWheelActive = false
			} else {
				_ = mouseMsg
				m.suppressWheelToken++
				cmds = append(cmds, scheduleWheelSuppressRelease(m.suppressWheelToken, wheelSuppressQuietWindow))
				return m, tea.Batch(cmds...)
			}
		}
		if m.suppressWheelActive {
			return m, tea.Batch(cmds...)
		}
	}

	// Route messages to active sub-model
	if activeModel := m.getActiveModel(); activeModel != nil {
		var updated screenModel
		updated, cmd = activeModel.Update(msg)
		m.setActiveModel(m.state, updated)
		cmds = append(cmds, cmd)
	}

	// Update viewport with current screen content for scroll support
	if activeModel := m.getActiveModel(); activeModel != nil && m.usesRootViewport() {
		m.contentViewport.SetContent(activeModel.View())
	}

	// Forward mouse events to viewport for scroll wheel
	if _, ok := msg.(tea.MouseMsg); ok && m.usesRootViewport() {
		m.contentViewport, cmd = m.contentViewport.Update(msg)
		cmds = append(cmds, cmd)
	}

	// Forward PgUp/PgDn to viewport for keyboard scrolling
	if keyMsg, ok := msg.(tea.KeyPressMsg); ok {
		if (keyMsg.String() == "pgup" || keyMsg.String() == "pgdown") && m.usesRootViewport() {
			if m.contentViewport.TotalLineCount() > m.height {
				m.contentViewport, cmd = m.contentViewport.Update(msg)
				cmds = append(cmds, cmd)
			}
		}
	}

	return m, tea.Batch(cmds...)
}

// modelCapturesTextInput reports whether the given screen is currently
// reading text input.
func modelCapturesTextInput(model screenModel) bool {
	if c, ok := model.(textInputCapturer); ok {
		return c.CapturesTextInput()
	}
	return false
}

// applyStealth forwards the current stealth state to a newly created screen.
func applyStealth(model screenModel, on bool) screenModel {
	if model == nil {
		return nil
	}
	updated, _ := model.Update(StealthToggledMsg{On: on})
	return updated
}

// broadcastStealth forwards a stealth change to every screen that may still
// be alive in the background.
func (m *RootModel) broadcastStealth() tea.Cmd {
	msg := StealthToggledMsg{On: m.stealth}
	var cmds []tea.Cmd
	update := func(model *screenModel) {
		if *model == nil {
			return
		}
		updated, cmd := (*model).Update(msg)
		*model = updated
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	update(&m.mainDashboardModel)
	update(&m.receiveModel)
	update(&m.sendModel)
	update(&m.transactionHistoryModel)
	update(&m.addressesModel)
	update(&m.utxosModel)
	return tea.Batch(cmds...)
}

// refreshTheme rebuilds styles cached at construction time in every live
// screen. Screens that read styles in View need no other work.
func (m *RootModel) refreshTheme() tea.Cmd {
	registerAlertTypes(&m.alertModel)
	msg := ThemeChangedMsg{}
	var cmds []tea.Cmd
	update := func(model *screenModel) {
		if *model == nil {
			return
		}
		updated, cmd := (*model).Update(msg)
		*model = updated
		if cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	update(&m.splashModel)
	update(&m.connectionSetupModel)
	update(&m.walletSetupModel)
	update(&m.unlockModel)
	update(&m.mainDashboardModel)
	update(&m.receiveModel)
	update(&m.sendModel)
	update(&m.transactionHistoryModel)
	update(&m.addressesModel)
	update(&m.utxosModel)
	update(&m.feesModel)
	update(&m.settingsModel)
	update(&m.helpModel)
	return tea.Batch(cmds...)
}

// applyExplorerURL sets the configured explorer template on a screen model.
func applyExplorerURL(model screenModel, explorerURL string) screenModel {
	switch m := model.(type) {
	case SendModel:
		m.explorerURL = explorerURL
		return m
	case *SendModel:
		m.explorerURL = explorerURL
		return m
	case TransactionHistoryModel:
		m.explorerURL = explorerURL
		return m
	case *TransactionHistoryModel:
		m.explorerURL = explorerURL
		return m
	}
	return model
}

// explorerURLSetting reads the configured block explorer template. Missing or
// unreadable config falls back to the default.
func (m RootModel) explorerURLSetting() string {
	if m.configManager == nil {
		return ""
	}
	cfg, err := m.configManager.Load()
	if err != nil || cfg == nil {
		return ""
	}
	return cfg.ExplorerURL
}

// persistStealth writes the preference to the config file when one exists.
func persistStealth(configManager *config.ConfigManager, on bool) tea.Cmd {
	if configManager == nil {
		return nil
	}
	return func() tea.Msg {
		cfg, err := configManager.Load()
		if err != nil || cfg == nil {
			return nil
		}
		cfg.StealthMode = on
		_ = configManager.Save(cfg)
		return nil
	}
}

// getActiveModel returns the currently active model
func (m RootModel) getActiveModel() screenModel {
	switch m.state {
	case StateSplash:
		return m.splashModel
	case StateConnectionSetup:
		return m.connectionSetupModel
	case StateWalletSetup:
		return m.walletSetupModel
	case StateUnlock:
		return m.unlockModel
	case StateMainDashboard:
		return m.mainDashboardModel
	case StateReceive:
		return m.receiveModel
	case StateSend:
		return m.sendModel
	case StateTransactionHistory:
		return m.transactionHistoryModel
	case StateAddresses:
		return m.addressesModel
	case StateUTXOs:
		return m.utxosModel
	case StateFees:
		return m.feesModel
	case StateSettings:
		return m.settingsModel
	case StateHelp:
		return m.helpModel
	default:
		return nil
	}
}

// highlightDashboardPendingTx marks txID on the dashboard for a one-time landing highlight.
func (m *RootModel) highlightDashboardPendingTx(txID string) {
	if txID == "" || m.mainDashboardModel == nil {
		return
	}
	switch dash := m.mainDashboardModel.(type) {
	case MainDashboardModel:
		m.mainDashboardModel = dash.highlightPendingTx(txID)
	case *MainDashboardModel:
		*dash = dash.highlightPendingTx(txID)
	}
}

// setActiveModel assigns a model back to the correct field for the given state.
// This is the write counterpart to getActiveModel, needed because BubbleTea
// uses value semantics (Update returns a new model that must be stored).
func (m *RootModel) setActiveModel(state AppState, model screenModel) {
	switch state {
	case StateSplash:
		m.splashModel = model
	case StateConnectionSetup:
		m.connectionSetupModel = model
	case StateWalletSetup:
		m.walletSetupModel = model
	case StateUnlock:
		m.unlockModel = model
	case StateMainDashboard:
		m.mainDashboardModel = model
	case StateReceive:
		m.receiveModel = model
	case StateSend:
		m.sendModel = model
	case StateTransactionHistory:
		m.transactionHistoryModel = model
	case StateAddresses:
		m.addressesModel = model
	case StateUTXOs:
		m.utxosModel = model
	case StateFees:
		m.feesModel = model
	case StateSettings:
		m.settingsModel = model
	case StateHelp:
		m.helpModel = model
	}
}

// terminalProgress returns the native terminal progress bar for the active
// screen. It is nil when the screen has no step-accurate percentage, and it
// uses the error state when the setup flow reports a failure.
func (m RootModel) terminalProgress() *tea.ProgressBar {
	if m.state != StateWalletSetup {
		return nil
	}
	var setup *WalletSetupModel
	switch model := m.walletSetupModel.(type) {
	case WalletSetupModel:
		setup = &model
	case *WalletSetupModel:
		setup = model
	default:
		return nil
	}
	if setup == nil || !setup.showProgressBar() {
		return nil
	}
	state := tea.ProgressBarDefault
	if setup.err != nil {
		state = tea.ProgressBarError
	}
	percent := int(setup.getStepProgress()*100 + 0.5)
	return tea.NewProgressBar(state, percent)
}

// View renders the active screen
func (m RootModel) View() tea.View {
	content := m.renderContent()
	v := tea.NewView(content)
	v.AltScreen = true
	v.MouseMode = tea.MouseModeCellMotion
	v.ProgressBar = m.terminalProgress()
	return v
}

// renderContent builds the active screen's text.
func (m RootModel) renderContent() string {
	stateNames := map[AppState]string{
		StateSplash:             "Splash",
		StateConnectionSetup:    "ConnectionSetup",
		StateWalletSetup:        "WalletSetup",
		StateUnlock:             "Unlock",
		StateMainDashboard:      "Dashboard",
		StateReceive:            "Receive",
		StateSend:               "Send",
		StateTransactionHistory: "History",
		StateAddresses:          "Addresses",
		StateUTXOs:              "UTXOs",
		StateFees:               "Fees",
		StateSettings:           "Settings",
		StateHelp:               "Help",
	}

	model := m.getActiveModel()
	if model == nil {
		return fmt.Sprintf("State: %s\nError: No active model\nWidth: %d Height: %d",
			stateNames[m.state], m.width, m.height)
	}

	if m.width == 0 {
		view := model.View()
		return fmt.Sprintf("[DEBUG] State: %s | Width: %d | Height: %d\n\n%s",
			stateNames[m.state], m.width, m.height, view)
	}

	// Screens with internal scrolling manage their own layout and clipping.
	if !m.usesRootViewport() {
		return m.alertModel.Render(model.View())
	}

	view := m.contentViewport.View()

	if m.contentViewport.TotalLineCount() > m.height {
		lines := strings.Split(view, "\n")
		if len(lines) > 0 {
			if m.contentViewport.ScrollPercent() < 1.0 {
				scrollHint := styles.DimText.Render("  ↓ PgDn/scroll for more")
				lines[len(lines)-1] = scrollHint
			}
			if m.contentViewport.YOffset() > 0 {
				scrollHint := styles.DimText.Render("  ↑ PgUp to scroll up")
				lines[0] = scrollHint
			}
			view = strings.Join(lines, "\n")
		}
	}

	return m.alertModel.Render(view)
}

// renderScrollableView renders content with a fixed header and footer, clipping
// the middle content area to fit the terminal height. When content overflows, it
// uses scrollOffset to determine which slice is visible and shows a scroll indicator.
func renderScrollableView(height, scrollOffset int, header, content, footer string) string {
	headerHeight := lipgloss.Height(header)
	footerHeight := lipgloss.Height(footer)
	availableHeight := height - headerHeight - footerHeight - 2 // -2 for newline separators

	contentLines := strings.Split(content, "\n")
	totalContent := len(contentLines)

	if availableHeight < 1 || totalContent <= availableHeight {
		return header + "\n" + content + "\n" + footer
	}

	maxOffset := totalContent - availableHeight
	offset := scrollOffset
	if offset > maxOffset {
		offset = maxOffset
	}
	if offset < 0 {
		offset = 0
	}

	end := offset + availableHeight
	if end > totalContent {
		end = totalContent
	}
	visible := strings.Join(contentLines[offset:end], "\n")

	scrollPct := 0
	if maxOffset > 0 {
		scrollPct = (offset * 100) / maxOffset
	}
	var indicator string
	if offset > 0 && end < totalContent {
		indicator = styles.ScrollIndicatorStyle.Render(fmt.Sprintf(" ↑↓ %d%%", scrollPct))
	} else if end < totalContent {
		indicator = styles.ScrollIndicatorStyle.Render(" ↓ scroll")
	} else {
		indicator = styles.ScrollIndicatorStyle.Render(fmt.Sprintf(" ↑ %d%%", scrollPct))
	}

	return header + indicator + "\n" + visible + "\n" + footer
}

// applySavedBackend switches the wallet manager to the backend saved in
// config, then returns to the unlock screen. Errors are left for the next
// unlock attempt to report.
func (m RootModel) applySavedBackend(then AppState, fallback *backend.BackendConfig) tea.Cmd {
	wm, cm := m.walletManager, m.configManager
	return func() tea.Msg {
		if wm == nil || cm == nil {
			return BackendChangedMsg{Then: then}
		}
		cfg, err := cm.Load()
		if err == nil && (cfg == nil || cfg.Backend == nil) {
			err = fmt.Errorf("no server saved")
		}
		var b backend.BitcoinBackend
		if err == nil {
			b, err = backend.NewBackend(cfg.Backend)
		}
		if err == nil {
			err = wm.SetBackend(b)
		}
		if err == nil && then == StateSettings && wm.IsUnlocked() && pinMismatch(wm.GetState()) != nil {
			// A changed server key needs the dashboard re-trust prompt.
			then = StateMainDashboard
		}
		if err != nil {
			debugLog("[ROOT] apply backend: %v", err)
			if fallback != nil {
				if current, loadErr := cm.Load(); loadErr == nil && current != nil {
					current.Backend = fallback
					if saveErr := cm.Save(current); saveErr != nil {
						debugLog("[ROOT] restore previous backend config: %v", saveErr)
					}
				}
			}
		}
		return BackendChangedMsg{Then: then, Err: err}
	}
}

// clearPerServerCaches drops UI state derived from the previous server so the
// next screen activation reads it from the newly connected backend.
func (m *RootModel) clearPerServerCaches() {
	m.transactionHistoryModel = nil
	m.addressesModel = nil
	m.utxosModel = nil
	m.feesModel = nil
	m.settingsModel = nil
	m.connectionSetupModel = nil
	m.receiveModel = nil
	m.sendModel = nil
	switch dm := m.mainDashboardModel.(type) {
	case MainDashboardModel:
		m.mainDashboardModel = dm.resetForBackendSwitch()
	case *MainDashboardModel:
		if dm != nil {
			reset := dm.resetForBackendSwitch()
			m.mainDashboardModel = &reset
		}
	}
}

// restartListener stops the notification listener bound to the previous
// backend and, if a wallet is open, starts one on the current backend.
func (m RootModel) restartListener() (RootModel, tea.Cmd) {
	if m.listenStop != nil {
		close(m.listenStop)
	}
	m.listenStop = make(chan struct{})
	m.listenGen++
	m.listenerStarted = false
	if m.walletManager != nil && m.walletManager.IsUnlocked() && m.mainDashboardModel != nil {
		m.listenerStarted = true
		return m, StartListeningWithSubscriptions(m.walletManager, m.listenGen, m.listenStop)
	}
	return m, nil
}
