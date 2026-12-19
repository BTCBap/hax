package models

import (
	"fmt"

	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/BTCBap/hax/internal/api"
	"github.com/BTCBap/hax/internal/backend"
	"github.com/BTCBap/hax/internal/wallet"
)

// hwiDevicesForLayout mixes every device status, including an error long
// enough to need truncation, so the 80-column checks exercise the widest rows.
func hwiDevicesForLayout() []wallet.HardwareDevice {
	return []wallet.HardwareDevice{
		{Type: "trezor", Model: "Trezor One", Fingerprint: "abcd1234", NeedsPin: true},
		{Type: "ledger", Model: "Ledger Nano X", Fingerprint: "deadbeef1234", NeedsPass: true},
		{
			Type:        "coldcard",
			Model:       "Coldcard Mk4",
			Fingerprint: "cafebabe",
			Error: "Could not connect to device: the user did not confirm the request " +
				"on the device screen before the transport closed unexpectedly",
		},
		{Type: "bitbox", Model: "BitBox02", Fingerprint: "12345678"},
	}
}

// TestViews_FitIn80Columns renders each top-level view, with empty and with
// awkward data, in an 80×24 terminal and fails if any line is wider than 80.
func TestViews_FitIn80Columns(t *testing.T) {
	builders := map[string]func(*MockWalletManager) screenModel{
		"splash": func(*MockWalletManager) screenModel { return NewSplashModel() },
		"unlock": func(w *MockWalletManager) screenModel { return NewUnlockModel(w) },
		"unlock_switch_selection": func(w *MockWalletManager) screenModel {
			m := NewUnlockModel(w)
			m.forceSelection = true
			m.notice = "Wallet locked. Choose a wallet."
			updated, _ := m.Update(WalletListMsg{Wallets: []string{"wallet-a", "wallet-b"}})
			return updated
		},
		"dashboard": func(w *MockWalletManager) screenModel { return NewMainDashboardModel(w, nil) },
		"dashboard_pending": func(w *MockWalletManager) screenModel {
			return dashboardWithTransactions(w, 80, 24, pendingDashboardTxs())
		},
		"receive": func(w *MockWalletManager) screenModel { return NewReceiveModel(w) },
		"receive_used": func(w *MockWalletManager) screenModel {
			w.GetAccountsFn = func() []wallet.AccountData {
				return []wallet.AccountData{{Addresses: []wallet.AddressData{{
					Address: verifyTestAddress,
					Used:    true,
				}}}}
			}
			r := NewReceiveModel(w)
			model, _ := r.Update(AddressGeneratedMsg{
				Address: verifyTestAddress,
				Path:    verifyTestPath,
				Index:   0,
			})
			return model.(ReceiveModel)
		},
		"send": func(w *MockWalletManager) screenModel { return NewSendModel(w, 0, nil) },
		"send_complete": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 1_500_000, nil)
			m.step = SendStepComplete
			m.txID = sentTestTxID
			m.recipients = []Recipient{{Address: "tb1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l", Amount: 100_000}}
			m.estimatedFee = 141
			return m
		},
		"send_complete_explorer_off": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 1_500_000, nil)
			m.step = SendStepComplete
			m.txID = sentTestTxID
			m.explorerURL = "off"
			m.recipients = []Recipient{{Address: "tb1q9vza2e8x573nczrlzms0wvx3gsqjx7vavgkx0l", Amount: 100_000}}
			m.estimatedFee = 141
			return m
		},
		"send_hwi_devices": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 0, nil)
			m.showPSBTExport = true
			m.showHWIDevices = true
			m.hwiDevices = hwiDevicesForLayout()
			return m
		},
		"send_ur_input": func(w *MockWalletManager) screenModel {
			return urInputIdleForLayout(w)
		},
		"send_ur_input_partial": func(w *MockWalletManager) screenModel {
			return urInputPartialForLayout(w)
		},
		"send_psbt_multisig": func(w *MockWalletManager) screenModel {
			w.IsMultisigFn = func() bool { return true }
			w.CanSignMultisigLocallyFn = func() bool { return true }
			w.GetCosignerSigningStatFn = func(*wallet.PSBTResult) []wallet.CosignerSigningStatus {
				return []wallet.CosignerSigningStatus{
					{Name: "Alice", Fingerprint: "c6f69ea5", HasSigned: true},
					{Name: "A very long cosigner name that would run past the right edge if not truncated properly", Fingerprint: "1234abcd"},
					{Name: "Carol", Fingerprint: "deadbeef"},
				}
			}
			m := NewSendModel(w, 50000, testUTXOs())
			advanceToPSBTExport(&m)
			m.psbtSigsAdded = 1
			m.psbtSigsTotal = 2
			return m
		},
		"send_fee": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 100_000, testUTXOs())
			m.step = SendStepFee
			m.feeEstimates = testFeeEstimates()
			m.feeServerName = "electrum.example.com"
			m.feeUpdatedAt = time.Now().Add(-12 * time.Second)
			m.estimatedSize = 141
			m.estimatedFee = 141
			return m
		},
		"send_fee_loading": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 100_000, testUTXOs())
			m.step = SendStepFee
			m.feeServerName = "electrum.example.com"
			return m
		},
		"send_fee_error": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 100_000, testUTXOs())
			m.step = SendStepFee
			m.feeServerName = "electrum.example.com"
			m.err = fmt.Errorf("fee estimates unavailable: a long backend error that must stay within the terminal width")
			return m
		},
		"send_fee_custom": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 100_000, testUTXOs())
			m.step = SendStepFee
			m.feeEstimates = testFeeEstimates()
			m.feeServerName = "electrum.example.com"
			m.feeUpdatedAt = time.Now().Add(-12 * time.Second)
			m.feeLevel = FeeLevelCustom
			m.cursor = cursorFromFeeLevel(FeeLevelCustom)
			m.customFeeRate = 5
			return m
		},
		"send_fee_editing_custom": func(w *MockWalletManager) screenModel {
			m := NewSendModel(w, 100_000, testUTXOs())
			m.step = SendStepFee
			m.feeServerName = strings.Repeat("long-server-name-", 8) + "example.com"
			m.editingCustom = true
			m.customFeeInput.Focus()
			m.customFeeInput.SetValue("5")
			return m
		},
		"feebump": func(w *MockWalletManager) screenModel { return NewFeeBumpModel(w, "ab12", 0, nil) },
		"history": func(w *MockWalletManager) screenModel { return NewTransactionHistoryModel(w) },
		"history_empty": func(w *MockWalletManager) screenModel {
			m := NewTransactionHistoryModel(w)
			m.loading = false
			return m
		},
		"history_no_match": func(w *MockWalletManager) screenModel {
			m := NewTransactionHistoryModel(w)
			m.loading = false
			m.transactions = []api.Transaction{{
				TxID:   "aabbccdd1234567890",
				Vout:   []api.Vout{{ScriptpubkeyAddress: "tb1q_our_addr", Value: 45_000}},
				Status: api.Status{Confirmed: true, BlockHeight: 100, BlockTime: 1_700_000_000},
			}}
			m.searchQuery = "no-such-transaction"
			m.updateTableData()
			return m
		},
		"history_explorer_off": func(w *MockWalletManager) screenModel {
			m := NewTransactionHistoryModel(w)
			m.explorerURL = "off"
			m.statusMsg = explorerLinksOffStatus
			m.statusTime = time.Now()
			return m
		},
		"history_speedup": func(w *MockWalletManager) screenModel {
			return newSpeedUpHistoryLayout(w, false)
		},
		"history_speedup_confirm": func(w *MockWalletManager) screenModel {
			return newSpeedUpHistoryLayout(w, true)
		},
		"addresses": func(w *MockWalletManager) screenModel { return NewAddressesModel(w, nil) },
		"receive_hwi": func(w *MockWalletManager) screenModel {
			w.IsHardwareWalletFn = func() bool { return true }
			w.IsMultisigFn = func() bool { return false }
			r := NewReceiveModel(w)
			r.selectedAddress = verifyTestAddress
			r.derivationPath = verifyTestPath
			r.revealProgress = 1.0
			r.verify.Reset(verifyTestAddress, verifyTestPath)
			r.verify.State = AddressVerifyMismatch
			r.verify.DeviceAddress = verifyTestDevice
			return r
		},
		"addresses_hwi": func(w *MockWalletManager) screenModel {
			w.IsHardwareWalletFn = func() bool { return true }
			w.IsMultisigFn = func() bool { return false }
			a := NewAddressesModel(w, nil)
			a.receiveAddresses = []AddrDisplayInfo{{
				Address: verifyTestAddress,
				Path:    verifyTestPath,
				Index:   0,
			}}
			a.updateTable()
			a.verify.Reset(verifyTestAddress, verifyTestPath)
			a.verify.State = AddressVerifyMismatch
			a.verify.DeviceAddress = verifyTestDevice
			return a
		},
		"addresses_sign_input": func(w *MockWalletManager) screenModel {
			a := signAddressesModel(w, 80, 24)
			a.table.SetCursor(1)
			model, _ := a.Update(keyRunes("s"))
			a = model.(AddressesModel)
			a.sign.input.SetValue(strings.Repeat("message ", 20))
			return a
		},
		"addresses_sign_result": func(w *MockWalletManager) screenModel {
			w.SignMessageFn = func(string, string) (string, error) {
				return strings.Repeat("QUJD", 80), nil
			}
			a := signAddressesModel(w, 80, 24)
			a.table.SetCursor(1)
			model, _ := a.Update(keyRunes("s"))
			a = model.(AddressesModel)
			a.sign.input.SetValue("Hello World")
			model, _ = a.Update(keyCode(tea.KeyEnter))
			return model.(AddressesModel)
		},
		"addresses_sign_error": func(w *MockWalletManager) screenModel {
			w.SignMessageFn = func(string, string) (string, error) {
				return "", errors.New(strings.Repeat("Message signing needs a seed wallet and an unlocked key; ", 4))
			}
			a := signAddressesModel(w, 80, 24)
			model, _ := a.Update(keyRunes("s"))
			a = model.(AddressesModel)
			model, _ = a.Update(keyCode(tea.KeyEnter))
			return model.(AddressesModel)
		},
		"addresses_sign_notice": func(w *MockWalletManager) screenModel {
			w.IsHardwareWalletFn = func() bool { return true }
			w.IsWatchOnlyFn = func() bool { return true }
			w.IsMultisigFn = func() bool { return false }
			a := signAddressesModel(w, 80, 24)
			model, _ := a.Update(keyRunes("s"))
			return model.(AddressesModel)
		},
		"utxos": func(w *MockWalletManager) screenModel { return NewUTXOsModel(w, nil) },
		"utxos_filter": func(w *MockWalletManager) screenModel {
			m := NewUTXOsModel(w, nil)
			m.filterMode = true
			m.filterInput.Focus()
			return m
		},
		"utxos_filtered": func(w *MockWalletManager) screenModel {
			m := NewUTXOsModel(w, nil)
			m.filterText = "abc"
			m.sortAndUpdateTable()
			return m
		},
		"utxos_no_match": func(w *MockWalletManager) screenModel {
			m := NewUTXOsModel(w, nil)
			m.utxos = []api.UTXO{{
				TxID: strings.Repeat("ab", 32), Vout: 0, Value: 1_000,
				Status: api.Status{Confirmed: true},
			}}
			m.filterText = "no-such-coin"
			m.sortAndUpdateTable()
			return m
		},
		"fees": func(w *MockWalletManager) screenModel { return NewFeesModel(w, nil) },
		"fees_empty": func(w *MockWalletManager) screenModel {
			m := NewFeesModel(w, nil)
			m.refreshing = false
			return m
		},
		"fees_histogram": func(w *MockWalletManager) screenModel {
			m := NewFeesModel(w, nil)
			m.histogramLoaded = true
			m.histogram = []backend.FeeHistogramBin{{FeeRate: 60, VSize: 2_000_000}}
			return m
		},
		"utxos_stealth": func(*MockWalletManager) screenModel {
			m := stealthUTXOs()
			m.stealth = true
			m.sortAndUpdateTable()
			return m
		},
		"addresses_stealth": func(*MockWalletManager) screenModel {
			m := stealthAddresses()
			m.stealth = true
			m.updateTable()
			return m
		},
		"receive_stealth": func(*MockWalletManager) screenModel {
			m := stealthReceive()
			m.stealth = true
			return m
		},
		"history_stealth": func(*MockWalletManager) screenModel {
			m := stealthHistory()
			m.stealth = true
			m.updateTableData()
			return m
		},
		"dashboard_stealth": func(*MockWalletManager) screenModel {
			m := stealthDashboard()
			m.stealth = true
			return m
		},
		"settings": func(w *MockWalletManager) screenModel { return NewSettingsModel(w, nil) },
		"settings_labels_import": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.openLabelImport()
			m.labelImportPath.SetValue("")
			return m
		},
		"settings_labels_import_preview": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showLabelImport = true
			m.labelImportStage = labelImportStagePreview
			m.labelImportPreview = bip329Preview{Tx: 2, Addr: 1, Output: 2, Input: 1, Frozen: 1}
			m.labelImportPath.SetValue("~/.hax/test-wallet_labels_bip329.jsonl")
			return m
		},
		"settings_labels_import_result": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showLabelImport = true
			m.labelImportStage = labelImportStageResult
			m.labelImportResult = "✓ Imported 42 labels"
			m.labelImportPath.SetValue("~/.hax/test-wallet_labels_bip329.jsonl")
			return m
		},
		"settings_labels_import_preview_empty": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showLabelImport = true
			m.labelImportStage = labelImportStagePreview
			m.labelImportPath.SetValue("~/.hax/test-wallet_labels_bip329.jsonl")
			return m
		},
		"settings_labels_import_empty": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showLabelImport = true
			m.labelImportStage = labelImportStageResult
			m.labelImportResult = "No labels found in the file"
			m.labelImportPath.SetValue("~/.hax/test-wallet_labels_bip329.jsonl")
			return m
		},
		"settings_backup_export": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.openBackupExport()
			return m
		},
		"settings_backup_export_confirm": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.openBackupExport()
			m.backupTray, _ = m.backupTray.Update(keyCode(tea.KeyEnter))
			m.backupExportStage = backupExportStageConfirm
			return m
		},
		"settings_backup_export_result": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.openBackupExport()
			m.backupExportStage = backupExportStageResult
			m.backupExportResult = "✓ Backup saved"
			m.backupExportPath = "~/.hax/test-wallet_backup.json"
			return m
		},
		"settings_connection_diagnostics": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showConnectionDiagnostics = true
			m.diagnosticsLoading = false
			m.connectionDiagnostics = loadedDiagnostics()
			return m
		},
		"settings_connection_diagnostics_loading": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showConnectionDiagnostics = true
			m.diagnosticsLoading = true
			return m
		},
		"settings_connection_diagnostics_error": func(w *MockWalletManager) screenModel {
			m := NewSettingsModel(w, nil)
			m.showConnectionDiagnostics = true
			m.diagnosticsLoading = false
			m.connectionDiagnostics = ConnectionDiagnostics{
				BackendType: "rpc",
				Host:        "127.0.0.1",
				Port:        8332,
				Err:         "connection refused",
			}
			return m
		},
		"settings_descriptor_multi": func(w *MockWalletManager) screenModel {
			w.GetAccountsFn = func() []wallet.AccountData {
				return []wallet.AccountData{
					{Index: 0, Name: "Main", AddressType: "segwit_native"},
					{Index: 1, Name: "A very long account name that should be clipped at the edge", AddressType: "legacy"},
				}
			}
			m := NewSettingsModel(w, nil)
			m.showDescriptorMenu = true
			m.descriptorText = "wpkh([0f056943/84h/1h/0h]" + testXpub + "/<0;1>/*)#8f3a2b1c"
			m.descriptorUR = "ur:crypto-output/taadmutaadmutaadm"
			return m
		},
		"help":  func(w *MockWalletManager) screenModel { return NewHelpModel(w) },
		"setup": func(w *MockWalletManager) screenModel { return NewWalletSetupModel(w, nil) },
		"setup_restore_method": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.step = StepRestoreChooseMethod
			m.cursor = 2
			return m
		},
		"setup_descriptor_import": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.step = StepMultisigImportDescriptor
			m.descriptorInput.SetValue("wpkh([73c5da0a/84h/0h/0h]xpub6CUGRUonZSQ4TWtTMmzXdrXDtypWKiKrhko4egpiMZbpiaQL2jkwSB1icqYh2cfDfVxdx4df189oLKnC5fSwqPfgyP3hooxujYzAu3fDVmz1g/0/*)")
			return m
		},
		"setup_descriptor_import_error": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.step = StepMultisigImportDescriptor
			m.descriptorInput.SetValue("wpkh([73c5da0a/84h/0h/0h]xpub6CUGRUonZSQ4TWtTMmzXdrXDtypWKiKrhko4egpiMZbpiaQL2jkwSB1icqYh2cfDfVxdx4df189oLKnC5fSwqPfgyP3hooxujYzAu3fDVmz1g/0/*)")
			m.err = fmt.Errorf("This descriptor is for mainnet, but you chose Testnet4. Go back to change the network, or paste a testnet4 descriptor.")
			return m
		},
		"setup_descriptor_review_single": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.step = StepMultisigImportReview
			m.network = wallet.NetworkMainnet
			m.parsedSingleSig = &wallet.SingleSigDescriptorConfig{
				Fingerprint: "73c5da0a",
				KeyOrigin:   "73c5da0a/84h/0h/0h",
				Xpub:        "xpub6CUGRUonZSQ4TWtTMmzXdrXDtypWKiKrhko4egpiMZbpiaQL2jkwSB1icqYh2cfDfVxdx4df189oLKnC5fSwqPfgyP3hooxujYzAu3fDVmz1g",
				AddressType: wallet.AddressTypeSegWitNative,
			}
			m.descriptorFirstAddress = "bc1qcr8te4kr609gcawutmrza0j4xv80jy8z306fyu"
			m.descriptorWarnings = []string{"a very long warning that must be truncated to fit inside the terminal width without wrapping or overflowing"}
			return m
		},
		"setup_descriptor_review_multisig": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.step = StepMultisigImportReview
			m.network = wallet.NetworkTestnet
			m.descriptorIsMultisig = true
			m.parsedDescriptor = &wallet.MultisigWalletConfig{
				M: 2, N: 4, ScriptType: int(wallet.MultisigNativeSegwit),
				Cosigners: []wallet.MultisigCosignerConfig{
					{Fingerprint: "73c5da0a", Xpub: "tpubDC8msFGeGuwnKG9Upg7DM2b4DaRqg3CUZa5g8v2SRQ6K4NSkxUgd7HsL2XVbWm39yBA4LAxysQAm397zwQSQoQgewGiYZqrA9DsP4zbQ1M"},
					{Fingerprint: "a1b2c3d4", Xpub: "tpubDC8msFGeGuwnKG9Upg7DM2b4DaRqg3CUZa5g8v2SRQ6K4NSkxUgd7HsL2XVbWm39yBA4LAxysQAm397zwQSQoQgewGiYZqrA9DsP4zbQ1N"},
					{Fingerprint: "cafebabe", Xpub: "tpubDC8msFGeGuwnKG9Upg7DM2b4DaRqg3CUZa5g8v2SRQ6K4NSkxUgd7HsL2XVbWm39yBA4LAxysQAm397zwQSQoQgewGiYZqrA9DsP4zbQ1P"},
					{Fingerprint: "deadbeef", Xpub: "tpubDC8msFGeGuwnKG9Upg7DM2b4DaRqg3CUZa5g8v2SRQ6K4NSkxUgd7HsL2XVbWm39yBA4LAxysQAm397zwQSQoQgewGiYZqrA9DsP4zbQ1Q"},
				},
			}
			return m
		},
		"setup_hwi_devices": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.step = StepHardwareWalletConnect
			m.hwiDevices = hwiDevicesForLayout()
			return m
		},
		"setup_multisig_hwi_devices": func(w *MockWalletManager) screenModel {
			m := NewWalletSetupModel(w, nil)
			m.isMultisig = true
			m.step = StepMultisigEnterCosigners
			m.showHWIDevices = true
			m.hwiDevices = hwiDevicesForLayout()
			return m
		},
		"connection": func(*MockWalletManager) screenModel { return NewConnectionSetupModel(nil, false) },
		"connection_key_changed": func(*MockWalletManager) screenModel {
			m := NewConnectionSetupModel(nil, false)
			m.step = StepTestConnection
			m.buttonState = ButtonSuccess
			m.pinMismatch = &backend.PinMismatchError{
				Server:    "electrum.example:50002",
				Pinned:    strings.Repeat("a", 64),
				Presented: strings.Repeat("b", 64),
			}
			return m
		},
		"connection_confirm_remove": func(*MockWalletManager) screenModel {
			m := NewConnectionSetupModel(nil, false)
			m.step = StepConfigureElectrum
			m.recentServers = []backend.SavedServer{{Name: "My Node", Host: "node.example", Port: 50002}}
			m.pendingRemove = &m.recentServers[0]
			return m
		},
		"connection_rpc": func(*MockWalletManager) screenModel {
			m := NewConnectionSetupModel(nil, false)
			m.step = StepConfigureRPC
			m.hostInput.SetValue("node.example.com")
			m.userInput.SetValue("user")
			m.cookieInput.SetValue("~/Library/Application Support/Bitcoin/.cookie")
			return m
		},
	}
	mocks := map[string]func() *MockWalletManager{"empty": NewMockWalletManager, "hostile": hostileMock}
	for name, build := range builders {
		for mname, mk := range mocks {
			t.Run(name+"/"+mname, func(t *testing.T) {
				m := build(mk())
				m, _ = m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
				assertFits(t, m.View(), 80)
			})
		}
	}
}

// TestTxFlowEntryViewsFit renders the visualizer as opened from the send
// review step, the PSBT inspector, and history at both supported sizes.
func TestTxFlowEntryViewsFit(t *testing.T) {
	tests := []struct {
		name  string
		build func(t *testing.T, width, height int) screenModel
	}{
		{"send-review", func(t *testing.T, width, height int) screenModel {
			return txFlowTestUpdate(t, newSendReviewFlowModel(t, width, height), txFlowTestKey("v"))
		}},
		{"psbt-inspector", func(t *testing.T, width, height int) screenModel {
			return txFlowTestUpdate(t, newPSBTInspectorFlowModel(t, width, height), txFlowTestKey("v"))
		}},
		{"history", func(t *testing.T, width, height int) screenModel {
			return txFlowTestUpdate(t, newHistoryFlowModel(t, width, height), txFlowTestKey("v"))
		}},
	}
	sizes := []struct {
		name string
		w, h int
	}{
		{"80x24", 80, 24},
		{"120x40", 120, 40},
	}
	for _, test := range tests {
		for _, size := range sizes {
			t.Run(test.name+"/"+size.name, func(t *testing.T) {
				m := test.build(t, size.w, size.h)
				view := m.View()
				if !strings.Contains(ansi.Strip(view), "Inputs") {
					t.Fatalf("visualizer did not open:\n%s", ansi.Strip(view))
				}
				assertFits(t, view, size.w)
			})
		}
	}
}

func assertFits(t *testing.T, view string, width int) {
	t.Helper()
	for i, line := range strings.Split(view, "\n") {
		if w := ansi.StringWidth(line); w > width {
			t.Errorf("line %d is %d cells wide (max %d): %q", i, w, width, ansi.Strip(line))
		}
	}
}

func TestHistory_ColumnsFitTerminal(t *testing.T) {
	m := NewTransactionHistoryModel(NewMockWalletManager())
	m.width = 80
	w := m.effectiveColumnWidths()
	if w[4] != 0 {
		t.Fatal("TxID column should be hidden at 80 columns")
	}
	total := 4 + 2*len(w)
	for _, c := range w {
		total += c
	}
	if total > 80 {
		t.Fatalf("table is %d cells wide at 80 columns", total)
	}
	m.width = 120
	if m.effectiveColumnWidths() != m.columnWidths {
		t.Fatal("wide terminals should keep the configured widths")
	}
}

func TestSendMultisigSigningProgressLayoutStable(t *testing.T) {
	var wantLines, wantContentLines int
	for signed := 0; signed <= 2; signed++ {
		m := newMultisigProgressSend(t, signed)
		updated, _ := m.Update(tea.WindowSizeMsg{Width: 80, Height: 24})
		view := updated.View()
		assertFits(t, view, 80)
		lines := requireLineCount(t, view)
		send := updated.(SendModel)
		_, content, _ := send.buildPSBTExportScrollable()
		contentLines := strings.Count(content, "\n") + 1
		if signed == 0 {
			wantLines = lines
			wantContentLines = contentLines
		} else if lines != wantLines || contentLines != wantContentLines {
			t.Fatalf("%d signatures: view %d lines (want %d), content %d lines (want %d)",
				signed, lines, wantLines, contentLines, wantContentLines)
		}
	}
}

// After a wallet switch the unlock screen shows the wallet list with no wallet
// preselected and keeps the notice, title and footer steady at 80x24.
func TestUnlockSwitchSelectionLayoutStable(t *testing.T) {
	mock := NewMockWalletManager()
	m := NewUnlockModel(mock)
	m.width, m.height = 80, 24
	m.forceSelection = true
	m.notice = "Wallet locked. Choose a wallet."
	updated, _ := m.Update(WalletListMsg{Wallets: []string{"wallet-a", "wallet-b"}})
	m = asUnlockModel(updated)
	if m.passwordInput.Focused() || m.walletName != "" || m.selectedWallet != 0 {
		t.Fatalf("wallet should not be preselected: name=%q selected=%d focused=%v",
			m.walletName, m.selectedWallet, m.passwordInput.Focused())
	}

	base := m.View()
	assertFits(t, base, 80)
	wantTitle := requireTextPosition(t, base, "Unlock Wallet")
	wantNotice := requireTextPosition(t, base, "Wallet locked. Choose a wallet.")
	wantSelect := requireTextPosition(t, base, "Select a wallet:")
	wantLines := requireLineCount(t, base)

	updated, _ = m.Update(keyCode(tea.KeyDown))
	m = asUnlockModel(updated)
	view := m.View()
	assertFits(t, view, 80)
	if got := requireLineCount(t, view); got != wantLines {
		t.Fatalf("cursor move changed line count from %d to %d", wantLines, got)
	}
	if got := requireTextPosition(t, view, "Unlock Wallet"); got != wantTitle {
		t.Fatalf("title moved from %+v to %+v", wantTitle, got)
	}
	if got := requireTextPosition(t, view, "Wallet locked. Choose a wallet."); got != wantNotice {
		t.Fatalf("notice moved from %+v to %+v", wantNotice, got)
	}
	if got := requireTextPosition(t, view, "Select a wallet:"); got != wantSelect {
		t.Fatalf("wallet title moved from %+v to %+v", wantSelect, got)
	}

	// A single-wallet list still shows the selection after a switch.
	single, _ := m.Update(WalletListMsg{Wallets: []string{"only-wallet"}})
	sm := asUnlockModel(single)
	if !sm.showsWalletSelection() || sm.walletName != "" {
		t.Fatalf("single wallet after switch: selection=%v name=%q",
			sm.showsWalletSelection(), sm.walletName)
	}
	assertFits(t, sm.View(), 80)
}

func asUnlockModel(model screenModel) UnlockModel {
	switch m := model.(type) {
	case UnlockModel:
		return m
	case *UnlockModel:
		return *m
	default:
		panic("not an UnlockModel")
	}
}
