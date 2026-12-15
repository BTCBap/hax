package models

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/config"
	"github.com/BTCBap/hax/internal/ui/styles"
)

const (
	switcherVisibleRows   = 10
	switcherViewHeight    = 20
	switcherMaxWidth      = 72
	maxSwitcherEntries    = 64
	maxSavedServerNameLen = 40
	switcherNameCharLimit = 40
	switcherHostCharLimit = 253
	switcherPortCharLimit = 5
)

type switcherMode int

const (
	modeSwitcherList switcherMode = iota
	modeSwitcherForm
	modeSwitcherConfirmRemove
	modeSwitcherConnecting
	modeSwitcherPinPrompt
)

const (
	switcherFieldName = iota
	switcherFieldHost
	switcherFieldPort
	switcherFieldSSL
	switcherFieldTor
	switcherFieldCount
)

type switcherSource int

const (
	switcherSourceSaved switcherSource = iota
	switcherSourceRecent
	switcherSourcePublic
)

func (s switcherSource) String() string {
	switch s {
	case switcherSourceSaved:
		return "saved"
	case switcherSourceRecent:
		return "recent"
	default:
		return "public"
	}
}

type switcherEntry struct {
	server     backend.SavedServer
	source     switcherSource
	savedIndex int // index into config.SavedServers, or -1
	active     bool
}

type switcherConnectResultMsg struct {
	attempt int
	cfg     *backend.BackendConfig
	name    string
	pin     *backend.PinMismatchError
	err     error
	retry   bool
}

// ServerSwitcherModel is the quick Electrum server switcher and saved-server
// manager. It only offers servers that provably belong to the open wallet's
// network and never switches automatically.
type ServerSwitcherModel struct {
	width  int
	height int

	walletManager WalletService
	configManager *config.ConfigManager
	returnTo      AppState
	network       string

	cfg     *config.AppConfig
	entries []switcherEntry
	cursor  int
	top     int

	mode   switcherMode
	err    string
	status string

	attempt         int
	pendingCfg      *backend.BackendConfig
	pendingName     string
	previousBackend *backend.BackendConfig
	pinMismatch     *backend.PinMismatchError

	pendingRemove      backend.SavedServer
	pendingRemoveIndex int

	formEditing       bool
	formOriginal      backend.SavedServer
	formOriginalIndex int
	formName          textinput.Model
	formHost          textinput.Model
	formPort          textinput.Model
	formUseSSL        bool
	formUseTor        bool
	formFocus         int

	// probe replaces the real backend connection test in tests.
	probe func(*backend.BackendConfig) error
}

// NewServerSwitcherModel builds the switcher for the current wallet network.
func NewServerSwitcherModel(walletManager WalletService, configManager *config.ConfigManager, returnTo AppState) ServerSwitcherModel {
	nameInput := newTextInput()
	nameInput.Placeholder = "name (optional)"
	nameInput.CharLimit = switcherNameCharLimit
	nameInput.SetWidth(30)

	hostInput := newTextInput()
	hostInput.Placeholder = "hostname or IP"
	hostInput.CharLimit = switcherHostCharLimit
	hostInput.SetWidth(38)

	portInput := newTextInput()
	portInput.Placeholder = "port"
	portInput.CharLimit = switcherPortCharLimit
	portInput.SetWidth(10)

	m := ServerSwitcherModel{
		width:              80,
		height:             24,
		walletManager:      walletManager,
		configManager:      configManager,
		returnTo:           returnTo,
		network:            normalizedWalletNetwork(walletManager),
		pendingRemoveIndex: -1,
		formOriginalIndex:  -1,
		formName:           nameInput,
		formHost:           hostInput,
		formPort:           portInput,
		formUseSSL:         true,
	}
	if configManager != nil {
		cfg, err := configManager.Load()
		if err != nil {
			m.err = "Could not load saved servers: " + err.Error()
		} else {
			m.cfg = cfg
		}
	}
	m.rebuildEntries()
	m.clampCursor()
	return m
}

// Init satisfies the screen model interface.
func (m ServerSwitcherModel) Init() tea.Cmd { return nil }

// CapturesTextInput reports whether the add/edit form owns the keyboard.
func (m ServerSwitcherModel) CapturesTextInput() bool {
	return m.mode == modeSwitcherForm
}

// Update handles keys and connection results for the switcher.
func (m ServerSwitcherModel) Update(msg tea.Msg) (screenModel, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil
	case ThemeChangedMsg:
		return m, nil
	case switcherConnectResultMsg:
		return m.handleConnectResult(msg)
	case tea.PasteMsg:
		if m.mode == modeSwitcherForm {
			return m.updateFormText(msg)
		}
		return m, nil
	case tea.KeyPressMsg:
		switch m.mode {
		case modeSwitcherForm:
			return m.handleFormKey(msg)
		case modeSwitcherConfirmRemove:
			return m.handleConfirmRemoveKey(msg)
		case modeSwitcherConnecting:
			return m.handleConnectingKey(msg)
		case modeSwitcherPinPrompt:
			return m.handlePinPromptKey(msg)
		default:
			return m.handleListKey(msg)
		}
	}
	return m, nil
}

func normalizedWalletNetwork(w WalletService) string {
	switch backend.NormalizeNetwork(walletNetwork(w)) {
	case "mainnet":
		return "mainnet"
	case "testnet":
		return "testnet"
	default:
		return "testnet"
	}
}

func containsSwitcherEndpoint(entries []switcherEntry, server backend.SavedServer) bool {
	for _, e := range entries {
		if sameServerEndpoint(e.server, server) {
			return true
		}
	}
	return false
}

func (m *ServerSwitcherModel) rebuildEntries() {
	entries := make([]switcherEntry, 0, 16)
	if m.cfg != nil {
		for i, s := range m.cfg.SavedServers {
			if len(entries) >= maxSwitcherEntries {
				break
			}
			if !s.MatchesNetwork(m.network) {
				continue
			}
			entries = append(entries, switcherEntry{
				server:     s,
				source:     switcherSourceSaved,
				savedIndex: i,
			})
		}
		for _, rs := range recentServersForNetwork(m.cfg.RecentServers, m.network) {
			if len(entries) >= maxSwitcherEntries {
				break
			}
			if containsSwitcherEndpoint(entries, rs) {
				continue
			}
			entries = append(entries, switcherEntry{
				server:     rs,
				source:     switcherSourceRecent,
				savedIndex: -1,
			})
		}
	}
	for _, pub := range backend.PublicElectrumServers[m.network] {
		if len(entries) >= maxSwitcherEntries {
			break
		}
		server := backend.SavedServer{
			Name:    pub.Name,
			Host:    pub.Host,
			Port:    pub.Port,
			UseSSL:  pub.UseSSL,
			Network: m.network,
		}
		if containsSwitcherEndpoint(entries, server) {
			continue
		}
		entries = append(entries, switcherEntry{
			server:     server,
			source:     switcherSourcePublic,
			savedIndex: -1,
		})
	}

	active := m.currentBackend()
	if active != nil {
		if activeNet := backend.NormalizeNetwork(active.Network); activeNet != "" && activeNet != m.network {
			active = nil
		}
	}
	for i := range entries {
		if isActiveElectrum(active, entries[i].server) {
			entries[i].active = true
		}
	}
	m.entries = entries
}

func isActiveElectrum(bc *backend.BackendConfig, server backend.SavedServer) bool {
	if bc == nil || bc.Type != backend.BackendTypeElectrum || bc.Electrum == nil {
		return false
	}
	ec := bc.Electrum
	return strings.EqualFold(ec.Host, server.Host) &&
		ec.Port == server.Port &&
		ec.UseSSL == server.UseSSL &&
		ec.UseTor == server.UseTor
}

func (m ServerSwitcherModel) currentBackend() *backend.BackendConfig {
	if m.cfg == nil {
		return nil
	}
	return m.cfg.Backend
}

func (m *ServerSwitcherModel) clampCursor() {
	n := len(m.entries)
	if n == 0 {
		m.cursor, m.top = 0, 0
		return
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= n {
		m.cursor = n - 1
	}
	if m.top < 0 {
		m.top = 0
	}
	if m.cursor < m.top {
		m.top = m.cursor
	}
	if m.cursor >= m.top+switcherVisibleRows {
		m.top = m.cursor - switcherVisibleRows + 1
	}
	maxTop := n - switcherVisibleRows
	if maxTop < 0 {
		maxTop = 0
	}
	if m.top > maxTop {
		m.top = maxTop
	}
}

func (m ServerSwitcherModel) selectedEntry() (switcherEntry, bool) {
	if m.cursor < 0 || m.cursor >= len(m.entries) {
		return switcherEntry{}, false
	}
	return m.entries[m.cursor], true
}

func (m ServerSwitcherModel) selectedSaved() (switcherEntry, bool) {
	e, ok := m.selectedEntry()
	if !ok || e.source != switcherSourceSaved || e.savedIndex < 0 {
		return switcherEntry{}, false
	}
	return e, true
}

func (m ServerSwitcherModel) handleListKey(msg tea.KeyPressMsg) (screenModel, tea.Cmd) {
	switch msg.String() {
	case "esc", "q":
		target := m.returnTo
		switch target {
		case StateSplash, StateWalletSetup, StateUnlock, StateConnectionSetup, StateServerSwitcher:
			target = StateMainDashboard
		}
		return m, Navigate(target)
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
		m.clampCursor()
	case "down", "j":
		if m.cursor < len(m.entries)-1 {
			m.cursor++
		}
		m.clampCursor()
	case "pgup":
		m.cursor -= switcherVisibleRows
		m.clampCursor()
	case "pgdown":
		m.cursor += switcherVisibleRows
		m.clampCursor()
	case "enter":
		e, ok := m.selectedEntry()
		if !ok {
			return m, nil
		}
		m.previousBackend = m.currentBackend()
		cfg := m.backendConfigFor(e.server)
		cmd := m.beginConnect(cfg, switcherServerName(e.server), false)
		return m, cmd
	case "a":
		m.err = ""
		m.status = ""
		return m, m.openForm(false)
	case "e":
		if _, ok := m.selectedSaved(); !ok {
			m.err = "Only saved servers can be edited; press a to add one"
			m.status = ""
			return m, nil
		}
		m.err = ""
		m.status = ""
		return m, m.openForm(true)
	case "x":
		e, ok := m.selectedSaved()
		if !ok {
			m.err = "Only saved servers can be removed"
			m.status = ""
			return m, nil
		}
		m.pendingRemove = e.server
		m.pendingRemoveIndex = e.savedIndex
		m.mode = modeSwitcherConfirmRemove
		m.err = ""
		m.status = ""
	}
	return m, nil
}

func (m ServerSwitcherModel) handleConnectingKey(msg tea.KeyPressMsg) (screenModel, tea.Cmd) {
	if msg.String() == "esc" {
		m.attempt++
		m.mode = modeSwitcherList
		m.err = ""
		m.status = "Switch cancelled"
		m.pendingCfg = nil
		m.pendingName = ""
	}
	return m, nil
}

func (m ServerSwitcherModel) handlePinPromptKey(msg tea.KeyPressMsg) (screenModel, tea.Cmd) {
	if msg.String() != "y" {
		m.mode = modeSwitcherList
		m.pinMismatch = nil
		m.pendingCfg = nil
		m.pendingName = ""
		m.err = ""
		m.status = "Switch cancelled"
		return m, nil
	}
	pe := m.pinMismatch
	cfg := m.pendingCfg
	name := m.pendingName
	m.pinMismatch = nil
	if pe == nil || cfg == nil {
		m.mode = modeSwitcherList
		m.pendingCfg = nil
		m.pendingName = ""
		return m, nil
	}
	if err := trustPresentedKey(pe); err != nil {
		m.mode = modeSwitcherList
		m.pendingCfg = nil
		m.pendingName = ""
		m.err = "Could not update trusted key: " + err.Error()
		m.status = ""
		return m, nil
	}
	cmd := m.beginConnect(cfg, name, true)
	return m, cmd
}

func (m ServerSwitcherModel) handleConfirmRemoveKey(msg tea.KeyPressMsg) (screenModel, tea.Cmd) {
	if msg.String() == "y" {
		m.removePendingServer()
		return m, nil
	}
	m.mode = modeSwitcherList
	m.pendingRemove = backend.SavedServer{}
	m.pendingRemoveIndex = -1
	m.err = ""
	m.status = "Removal cancelled"
	return m, nil
}

func (m *ServerSwitcherModel) beginConnect(cfg *backend.BackendConfig, name string, retry bool) tea.Cmd {
	m.attempt++
	m.mode = modeSwitcherConnecting
	m.err = ""
	m.status = "Connecting to " + name + "…"
	m.pendingCfg = cfg
	m.pendingName = name
	attempt := m.attempt
	probe := m.probe
	return func() tea.Msg {
		pin, err := probeSwitcherBackend(cfg, probe)
		return switcherConnectResultMsg{
			attempt: attempt,
			cfg:     cfg,
			name:    name,
			pin:     pin,
			err:     err,
			retry:   retry,
		}
	}
}

func probeSwitcherBackend(cfg *backend.BackendConfig, probe func(*backend.BackendConfig) error) (*backend.PinMismatchError, error) {
	var err error
	if probe != nil {
		err = probe(cfg)
	} else {
		b, newErr := backend.NewBackend(cfg)
		if newErr != nil {
			return nil, newErr
		}
		err = b.TestConnection()
		_ = b.Disconnect()
	}
	if err == nil {
		return nil, nil
	}
	var pe *backend.PinMismatchError
	if errors.As(err, &pe) {
		return pe, nil
	}
	return nil, err
}

func (m ServerSwitcherModel) handleConnectResult(msg switcherConnectResultMsg) (screenModel, tea.Cmd) {
	if msg.attempt != m.attempt || m.mode != modeSwitcherConnecting {
		return m, nil
	}
	if msg.pin != nil {
		if msg.retry {
			m.mode = modeSwitcherList
			m.err = "Server key changed again: " + msg.pin.Server
			m.status = ""
			m.pendingCfg = nil
			m.pendingName = ""
			return m, nil
		}
		m.mode = modeSwitcherPinPrompt
		m.pinMismatch = msg.pin
		m.pendingCfg = msg.cfg
		m.pendingName = msg.name
		m.err = ""
		m.status = ""
		return m, nil
	}
	if msg.err != nil {
		m.mode = modeSwitcherList
		m.err = "Server not changed: " + msg.err.Error()
		m.status = ""
		m.pendingCfg = nil
		m.pendingName = ""
		return m, nil
	}
	if err := saveBackendConfig(m.configManager, msg.cfg, msg.name); err != nil {
		m.mode = modeSwitcherList
		m.err = "Could not save server: " + err.Error()
		m.status = ""
		m.pendingCfg = nil
		m.pendingName = ""
		return m, nil
	}
	m.attempt++
	m.mode = modeSwitcherConnecting
	m.err = ""
	m.status = "Switching to " + msg.name + "…"
	m.pendingCfg = nil
	m.pendingName = ""
	fallback := m.previousBackend
	then := m.returnTo
	return m, func() tea.Msg {
		return BackendChosenMsg{Then: then, FallbackBackend: fallback}
	}
}

func (m *ServerSwitcherModel) backendConfigFor(server backend.SavedServer) *backend.BackendConfig {
	ec := &backend.ElectrumConfig{
		Host:   server.Host,
		Port:   server.Port,
		UseSSL: server.UseSSL,
		UseTor: server.UseTor,
	}
	if ec.UseTor {
		ec.TorSOCKS5Port = m.existingTorPort()
	}
	return &backend.BackendConfig{
		Type:     backend.BackendTypeElectrum,
		Network:  m.network,
		Electrum: ec,
	}
}

func (m ServerSwitcherModel) existingTorPort() string {
	if m.cfg != nil && m.cfg.Backend != nil && m.cfg.Backend.Electrum != nil {
		port := strings.TrimSpace(m.cfg.Backend.Electrum.TorSOCKS5Port)
		if p, err := strconv.Atoi(port); err == nil && p > 0 && p <= 65535 {
			return port
		}
	}
	return "9050"
}

func switcherServerName(server backend.SavedServer) string {
	name := strings.TrimSpace(sanitizeLine(server.Name))
	if name == "" {
		name = strings.TrimSpace(sanitizeLine(server.Host))
	}
	if name == "" {
		name = "Electrum server"
	}
	return truncateRunes(name, maxSavedServerNameLen, "…")
}

func defaultElectrumPort(network string) int {
	if network == "mainnet" {
		return 50002
	}
	return 40002
}

func (m *ServerSwitcherModel) openForm(edit bool) tea.Cmd {
	m.mode = modeSwitcherForm
	m.err = ""
	m.status = ""
	m.formEditing = edit
	m.formFocus = 0
	if edit {
		if e, ok := m.selectedSaved(); ok {
			s := e.server
			m.formOriginal = s
			m.formOriginalIndex = e.savedIndex
			m.formName.SetValue(truncateRunes(sanitizeLine(s.Name), maxSavedServerNameLen, "…"))
			m.formHost.SetValue(sanitizeLine(s.Host))
			m.formPort.SetValue(strconv.Itoa(s.Port))
			m.formUseSSL = s.UseSSL
			m.formUseTor = s.UseTor
		}
	} else {
		m.formOriginal = backend.SavedServer{}
		m.formOriginalIndex = -1
		m.formName.SetValue("")
		m.formHost.SetValue("")
		m.formPort.SetValue(strconv.Itoa(defaultElectrumPort(m.network)))
		m.formUseSSL = true
		m.formUseTor = false
	}
	return m.setFormFocus(m.formFocus)
}

func (m *ServerSwitcherModel) setFormFocus(field int) tea.Cmd {
	if field < 0 {
		field = 0
	}
	if field >= switcherFieldCount {
		field = switcherFieldCount - 1
	}
	m.formFocus = field
	m.formName.Blur()
	m.formHost.Blur()
	m.formPort.Blur()
	switch field {
	case switcherFieldName:
		return m.formName.Focus()
	case switcherFieldHost:
		return m.formHost.Focus()
	case switcherFieldPort:
		return m.formPort.Focus()
	}
	return nil
}

func (m ServerSwitcherModel) handleFormKey(msg tea.KeyPressMsg) (screenModel, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		m.mode = modeSwitcherList
		m.err = ""
		m.status = ""
		return m, nil
	case "up", "shift+tab":
		return m, m.setFormFocus((m.formFocus - 1 + switcherFieldCount) % switcherFieldCount)
	case "down", "tab":
		return m, m.setFormFocus((m.formFocus + 1) % switcherFieldCount)
	case "enter":
		m.submitForm()
		return m, nil
	}
	if m.formFocus == switcherFieldSSL || m.formFocus == switcherFieldTor {
		if key == " " || key == "space" || key == "left" || key == "right" {
			if m.formFocus == switcherFieldSSL {
				m.formUseSSL = !m.formUseSSL
			} else {
				m.formUseTor = !m.formUseTor
			}
			m.err = ""
		}
		return m, nil
	}
	return m.updateFormText(msg)
}

func (m ServerSwitcherModel) updateFormText(msg tea.Msg) (screenModel, tea.Cmd) {
	var cmd tea.Cmd
	switch m.formFocus {
	case switcherFieldName:
		m.formName, cmd = m.formName.Update(msg)
	case switcherFieldHost:
		m.formHost, cmd = m.formHost.Update(msg)
	case switcherFieldPort:
		m.formPort, cmd = m.formPort.Update(msg)
	}
	return m, cmd
}

func findEditableSavedServer(servers []backend.SavedServer, network string, original backend.SavedServer, index int) (int, bool) {
	if index >= 0 && index < len(servers) {
		s := servers[index]
		if s.MatchesNetwork(network) && sameServerEndpoint(s, original) && s.Name == original.Name {
			return index, true
		}
	}
	for i, s := range servers {
		if s.MatchesNetwork(network) && sameServerEndpoint(s, original) && s.Name == original.Name {
			return i, true
		}
	}
	return -1, false
}

func (m *ServerSwitcherModel) submitForm() {
	name := strings.TrimSpace(sanitizeLine(m.formName.Value()))
	host := strings.TrimSpace(sanitizeLine(m.formHost.Value()))
	portText := strings.TrimSpace(m.formPort.Value())
	if len([]rune(name)) > maxSavedServerNameLen {
		m.err = fmt.Sprintf("Name is too long (max %d characters)", maxSavedServerNameLen)
		return
	}
	if err := backend.ValidateHost(host); err != nil {
		m.err = "Invalid host: " + err.Error()
		return
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		m.err = "Invalid port number"
		return
	}
	if name == "" {
		name = host
	}
	if m.configManager == nil {
		m.err = "Config unavailable"
		return
	}
	existing, err := m.configManager.Load()
	if err != nil {
		m.err = "Could not load config: " + err.Error()
		return
	}
	if existing == nil {
		existing = &config.AppConfig{Version: 1}
	}
	if existing.Version < 1 {
		existing.Version = 1
	}
	saved := backend.SavedServer{
		Name:    name,
		Host:    host,
		Port:    port,
		UseSSL:  m.formUseSSL,
		UseTor:  m.formUseTor,
		Network: m.network,
	}
	if m.formEditing {
		idx, ok := findEditableSavedServer(existing.SavedServers, m.network, m.formOriginal, m.formOriginalIndex)
		if !ok {
			m.err = "Server no longer exists"
			return
		}
		for i, s := range existing.SavedServers {
			if i == idx {
				continue
			}
			if s.MatchesNetwork(m.network) && sameServerEndpoint(s, saved) {
				m.err = "That server is already saved for this network"
				return
			}
		}
		existing.SavedServers[idx] = saved
	} else {
		count := 0
		for _, s := range existing.SavedServers {
			if !s.MatchesNetwork(m.network) {
				continue
			}
			count++
			if sameServerEndpoint(s, saved) {
				m.err = "That server is already saved for this network"
				return
			}
		}
		if count >= backend.MaxSavedServersPerNetwork {
			m.err = fmt.Sprintf("Limit of %d saved servers for this network reached", backend.MaxSavedServersPerNetwork)
			return
		}
		if len(existing.SavedServers) >= config.MaxSavedServersTotal {
			m.err = fmt.Sprintf("Limit of %d saved servers reached", config.MaxSavedServersTotal)
			return
		}
		existing.SavedServers = append(existing.SavedServers, saved)
	}
	if err := m.configManager.Save(existing); err != nil {
		m.err = "Could not save server: " + err.Error()
		return
	}
	m.cfg = existing
	m.rebuildEntries()
	m.selectEndpoint(saved)
	m.mode = modeSwitcherList
	m.err = ""
	if m.formEditing {
		m.status = "Updated " + name
	} else {
		m.status = "Added " + name
	}
}

func (m *ServerSwitcherModel) selectEndpoint(server backend.SavedServer) {
	for i, e := range m.entries {
		if e.source == switcherSourceSaved && sameServerEndpoint(e.server, server) {
			m.cursor = i
			break
		}
	}
	m.clampCursor()
}

func (m *ServerSwitcherModel) removePendingServer() {
	pending := m.pendingRemove
	index := m.pendingRemoveIndex
	m.pendingRemove = backend.SavedServer{}
	m.pendingRemoveIndex = -1
	if m.configManager == nil {
		m.mode = modeSwitcherList
		m.err = "Config unavailable"
		m.status = ""
		return
	}
	cfg, err := m.configManager.Load()
	if err != nil {
		m.mode = modeSwitcherList
		m.err = "Could not load config: " + err.Error()
		m.status = ""
		return
	}
	if cfg == nil {
		m.mode = modeSwitcherList
		m.err = "Server no longer exists"
		m.status = ""
		return
	}
	idx, ok := findEditableSavedServer(cfg.SavedServers, m.network, pending, index)
	if !ok {
		m.mode = modeSwitcherList
		m.err = "Server no longer exists"
		m.status = ""
		return
	}
	kept := make([]backend.SavedServer, 0, len(cfg.SavedServers)-1)
	kept = append(kept, cfg.SavedServers[:idx]...)
	kept = append(kept, cfg.SavedServers[idx+1:]...)
	cfg.SavedServers = kept
	if err := m.configManager.Save(cfg); err != nil {
		m.mode = modeSwitcherList
		m.err = "Could not save config: " + err.Error()
		m.status = ""
		return
	}
	m.cfg = cfg
	m.rebuildEntries()
	m.clampCursor()
	m.mode = modeSwitcherList
	m.err = ""
	m.status = "Removed " + switcherServerName(pending)
}

func switcherContentWidth(width int) int {
	if width <= 0 {
		width = 80
	}
	w := width - 4
	if w > switcherMaxWidth {
		w = switcherMaxWidth
	}
	if w < 20 {
		w = 20
	}
	if w > width {
		w = width
	}
	return w
}

// View renders the switcher with fixed row counts for every mode.
func (m ServerSwitcherModel) View() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	contentWidth := switcherContentWidth(width)
	var lines []string
	switch m.mode {
	case modeSwitcherForm:
		lines = m.formViewLines(contentWidth)
	case modeSwitcherPinPrompt:
		lines = m.pinViewLines(contentWidth)
	default:
		lines = m.listViewLines(contentWidth)
	}
	for len(lines) < switcherViewHeight {
		lines = append(lines, "")
	}
	if len(lines) > switcherViewHeight {
		lines = lines[:switcherViewHeight]
	}
	for i, line := range lines {
		lines[i] = padCell(line, contentWidth)
	}
	return styles.CenterHorizontal(strings.Join(lines, "\n"), width)
}

func (m ServerSwitcherModel) listViewLines(contentWidth int) []string {
	title := styles.ScreenHeaderStyle.Render("Server Switcher")
	subtitle := styles.SubtitleStyle.Render("Choose an Electrum server for this wallet")
	if badge := renderNetworkBadge(m.network); badge != "" {
		subtitle += " " + badge
	}
	lines := []string{
		title,
		subtitle,
		styles.DimText.Render(m.currentLine()),
		"",
	}
	for row := 0; row < switcherVisibleRows; row++ {
		idx := m.top + row
		if idx < len(m.entries) {
			lines = append(lines, m.renderEntryRow(m.entries[idx], idx == m.cursor, contentWidth))
		} else {
			lines = append(lines, "")
		}
	}
	lines = append(lines, "", m.detailLine(), m.listPromptLine(), "", "", m.listHelpLine())
	return lines
}

func (m ServerSwitcherModel) listPromptLine() string {
	if m.mode == modeSwitcherConfirmRemove && m.pendingRemove.Host != "" {
		name := switcherServerName(m.pendingRemove)
		host := sanitizeLine(m.pendingRemove.Host)
		return styles.WarningText.Render(fmt.Sprintf("Remove saved server %q (%s:%d)? Press y to remove.", name, host, m.pendingRemove.Port))
	}
	if m.err != "" {
		return styles.ErrorText.Render(sanitizeLine(m.err))
	}
	if m.status != "" {
		return styles.NormalText.Render(sanitizeLine(m.status))
	}
	return ""
}

func (m ServerSwitcherModel) listHelpLine() string {
	if m.mode == modeSwitcherConfirmRemove && m.pendingRemove.Host != "" {
		return styles.RenderHelp(styles.HK("y", "remove"), styles.HK("any other key", "cancel"))
	}
	return styles.RenderHelp(
		styles.HK("↑/↓", "navigate"),
		styles.HK("enter", "switch"),
		styles.HK("a", "add"),
		styles.HK("e", "edit"),
		styles.HK("x", "remove"),
		styles.HK("esc", "close"),
	)
}

func (m ServerSwitcherModel) currentLine() string {
	if m.cfg == nil || m.cfg.Backend == nil {
		return "Current: not configured"
	}
	bc := m.cfg.Backend
	switch bc.Type {
	case backend.BackendTypeElectrum:
		if ec := bc.Electrum; ec != nil {
			suffix := ""
			if ec.UseSSL {
				suffix += " · TLS"
			}
			if ec.UseTor {
				suffix += " · Tor"
			}
			host := sanitizeServerLabel(ec.Host)
			if host == "" {
				host = "Electrum"
			}
			return fmt.Sprintf("Current: %s:%d%s", host, ec.Port, suffix)
		}
		return "Current: Electrum"
	case backend.BackendTypeRPC:
		if rc := bc.RPC; rc != nil {
			return fmt.Sprintf("Current: %s:%d (Bitcoin Core)", sanitizeServerLabel(rc.Host), rc.Port)
		}
		return "Current: Bitcoin Core RPC"
	}
	return "Current: not configured"
}

func (m ServerSwitcherModel) detailLine() string {
	if len(m.entries) == 0 {
		return styles.DimText.Render("No servers available for this wallet's network")
	}
	e, ok := m.selectedEntry()
	if !ok {
		return ""
	}
	name := switcherServerName(e.server)
	host := sanitizeLine(e.server.Host)
	detail := fmt.Sprintf("Selected: %s · %s · %s:%d", name, e.source, host, e.server.Port)
	return styles.DimText.Render(detail)
}

func (m ServerSwitcherModel) renderEntryRow(e switcherEntry, selected bool, contentWidth int) string {
	nameWidth := 22
	if contentWidth < 44 {
		nameWidth = max(8, contentWidth/3)
	}
	descWidth := contentWidth - 2 - nameWidth - 2
	if descWidth < 0 {
		descWidth = 0
	}
	marker := "  "
	style := styles.UnselectedItemStyle
	if selected {
		marker = "▶ "
		style = styles.SelectedItemStyle
	}
	active := "  "
	if e.active {
		active = "● "
	}
	name := sanitizeLine(e.server.Name)
	if strings.TrimSpace(name) == "" {
		name = sanitizeLine(e.server.Host)
	}
	nameCell := padCell(active+name, nameWidth)
	desc := sanitizeLine(e.server.Host) + ":" + strconv.Itoa(e.server.Port)
	if e.server.UseSSL {
		desc += " · TLS"
	}
	if e.server.UseTor {
		desc += " · Tor"
	}
	descCell := padCell(desc, descWidth)
	return style.Render(marker+nameCell) + "  " + styles.DimText.Render(descCell)
}

func (m ServerSwitcherModel) formViewLines(contentWidth int) []string {
	title := "Add Saved Server"
	if m.formEditing {
		title = "Edit Saved Server"
	}
	lines := []string{
		styles.ScreenHeaderStyle.Render(title),
		styles.SubtitleStyle.Render("Saved servers stay on this wallet's network"),
		"",
		m.formTextField("Name", m.formName.View(), switcherFieldName, 30),
		m.formTextField("Host", m.formHost.View(), switcherFieldHost, 38),
		m.formTextField("Port", m.formPort.View(), switcherFieldPort, 10),
		m.formToggleField("Use SSL/TLS", m.formUseSSL, switcherFieldSSL),
		m.formToggleField("Use Tor (SOCKS5 proxy)", m.formUseTor, switcherFieldTor),
		"",
		styles.DimText.Render("Editing saved servers does not change the active connection."),
		"",
		m.formStatusLine(),
		"",
		styles.RenderHelp(
			styles.HK("↑/↓", "field"),
			styles.HK("space", "toggle"),
			styles.HK("enter", "save"),
			styles.HK("esc", "cancel"),
		),
	}
	return lines
}

func (m ServerSwitcherModel) formTextField(label, value string, field, width int) string {
	marker := "  "
	if m.formFocus == field {
		marker = "▶ "
	}
	labelCell := styles.InputLabelStyle.Render(padCell(label+":", 6))
	return marker + labelCell + padCell(value, width)
}

func (m ServerSwitcherModel) formToggleField(label string, on bool, field int) string {
	marker := "  "
	if m.formFocus == field {
		marker = "▶ "
	}
	box := "[ ]"
	if on {
		box = "[x]"
	}
	return marker + styles.InputLabelStyle.Render(padCell("", 6)) + box + " " + label
}

func (m ServerSwitcherModel) formStatusLine() string {
	if m.err != "" {
		return styles.ErrorText.Render(sanitizeLine(m.err))
	}
	if m.status != "" {
		return styles.NormalText.Render(sanitizeLine(m.status))
	}
	return ""
}

func (m ServerSwitcherModel) pinViewLines(contentWidth int) []string {
	lines := []string{
		styles.ScreenHeaderStyle.Render("Server Key Changed"),
		"",
	}
	if m.pinMismatch != nil {
		lines = append(lines, strings.Split(renderRetrustPrompt(m.pinMismatch, contentWidth), "\n")...)
	}
	status := ""
	if m.err != "" {
		status = styles.ErrorText.Render(sanitizeLine(m.err))
	}
	lines = append(lines, "", status, "")
	return lines
}
