package models

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

// Characterization tests for scroll key handling shared by the settings,
// mnemonic, and multisig review screens.

type scrollSite struct {
	name   string
	update func(height, offset int, key tea.KeyPressMsg) int
}

func scrollKey(name string) tea.KeyPressMsg {
	switch name {
	case "up":
		return keyCode(tea.KeyUp)
	case "down":
		return keyCode(tea.KeyDown)
	case "pgup":
		return keyCode(tea.KeyPgUp)
	case "pgdown":
		return keyCode(tea.KeyPgDown)
	default:
		return keyRune(rune(name[0]))
	}
}

func scrollSites() []scrollSite {
	return []scrollSite{
		{
			name: "settings",
			update: func(height, offset int, key tea.KeyPressMsg) int {
				m := NewSettingsModel(nil, nil)
				m.height = height
				m.scrollOffset = offset
				model, _ := m.Update(key)
				return model.(SettingsModel).scrollOffset
			},
		},
		{
			name: "settings_cosigner_list",
			update: func(height, offset int, key tea.KeyPressMsg) int {
				m := NewSettingsModel(nil, nil)
				m.height = height
				m.scrollOffset = offset
				m.showCosignerList = true
				model, _ := m.Update(key)
				return model.(SettingsModel).scrollOffset
			},
		},
		{
			name: "wallet_setup_mnemonic",
			update: func(height, offset int, key tea.KeyPressMsg) int {
				m := NewWalletSetupModel(NewMockWalletManager(), nil)
				m.height = height
				m.scrollOffset = offset
				m.step = StepShowMnemonic
				model, _ := m.Update(key)
				return model.(WalletSetupModel).scrollOffset
			},
		},
		{
			name: "wallet_setup_multisig_review",
			update: func(height, offset int, key tea.KeyPressMsg) int {
				m := NewWalletSetupModel(NewMockWalletManager(), nil)
				m.height = height
				m.scrollOffset = offset
				m.step = StepMultisigReview
				model, _ := m.Update(key)
				return model.(WalletSetupModel).scrollOffset
			},
		},
	}
}

func TestScrollKeyCharacterization(t *testing.T) {
	cases := []struct {
		name   string
		key    string
		height int
		offset int
		want   int
	}{
		{"down_step", "down", 20, 10, 13},
		{"j_step", "j", 20, 10, 13},
		{"up_step", "up", 20, 10, 7},
		{"k_step", "k", 20, 10, 7},
		{"up_clamps_at_zero", "up", 20, 2, 0},
		{"k_clamps_at_zero", "k", 20, 2, 0},
		{"pgup_half_page", "pgup", 20, 25, 15},
		{"pgup_clamps_at_zero", "pgup", 20, 4, 0},
		{"pgdown_half_page", "pgdown", 20, 10, 20},
		{"pgdown_odd_height_floor", "pgdown", 21, 10, 20},
		{"pgdown_no_upper_clamp", "pgdown", 20, 95, 105},
		{"down_no_upper_clamp", "down", 20, 95, 98},
		{"unrelated_key_noop", "x", 20, 10, 10},
	}

	for _, site := range scrollSites() {
		t.Run(site.name, func(t *testing.T) {
			for _, tc := range cases {
				got := site.update(tc.height, tc.offset, scrollKey(tc.key))
				if got != tc.want {
					t.Errorf("%s: offset = %d, want %d (key %q, height %d, start %d)",
						tc.name, got, tc.want, tc.key, tc.height, tc.offset)
				}
			}
		})
	}
}

func TestSendCursorKeyCharacterization(t *testing.T) {
	t.Run("recipient_list", func(t *testing.T) {
		m := newTestSend(t)
		advanceToRecipientList(&m)
		m.recipients = append(m.recipients, Recipient{
			Address: "tb1qrp33g0q5b5698ahp5jnf0y5ems8u2h3qlw5kgs",
			Amount:  20000,
		})

		steps := []struct {
			key  tea.KeyPressMsg
			want int
		}{
			{keyCode(tea.KeyUp), 0},
			{keyRune('k'), 0},
			{keyRune('j'), 1},
			{keyCode(tea.KeyDown), 1},
			{keyRune('k'), 0},
			{keyCode(tea.KeyDown), 1},
		}
		for _, step := range steps {
			model, _ := m.Update(step.key)
			m = asSendModel(t, model)
			if m.cursor != step.want {
				t.Errorf("after %q: cursor = %d, want %d", step.key.String(), m.cursor, step.want)
			}
		}
	})

	t.Run("utxo_selection", func(t *testing.T) {
		m := newTestSend(t)
		advanceToUTXOSelection(&m)
		m.cursor = 1

		steps := []struct {
			key  tea.KeyPressMsg
			want int
		}{
			{keyRune('k'), 0},
			{keyCode(tea.KeyUp), 0},
			{keyRune('j'), 1},
			{keyCode(tea.KeyDown), 2},
			{keyCode(tea.KeyDown), 2},
			{keyRune('j'), 2},
			{keyRune('k'), 1},
		}
		for _, step := range steps {
			model, _ := m.Update(step.key)
			m = asSendModel(t, model)
			if m.cursor != step.want {
				t.Errorf("after %q: cursor = %d, want %d", step.key.String(), m.cursor, step.want)
			}
		}
	})
}
