package models

import "testing"

func TestHandleScrollKey(t *testing.T) {
	cases := []struct {
		name       string
		key        string
		offset     int
		pageHeight int
		wantOffset int
		wantOK     bool
	}{
		{"up_step", "up", 10, 20, 7, true},
		{"k_step", "k", 10, 20, 7, true},
		{"up_clamps", "up", 2, 20, 0, true},
		{"k_clamps", "k", 2, 20, 0, true},
		{"down_step", "down", 10, 20, 13, true},
		{"j_step", "j", 10, 20, 13, true},
		{"down_unclamped", "down", 95, 20, 98, true},
		{"pgup_half", "pgup", 25, 20, 15, true},
		{"pgup_clamps", "pgup", 4, 20, 0, true},
		{"pgdown_half", "pgdown", 10, 20, 20, true},
		{"pgdown_odd_height", "pgdown", 10, 21, 20, true},
		{"pgdown_unclamped", "pgdown", 95, 20, 105, true},
		{"other_key", "x", 10, 20, 10, false},
		{"empty_key", "", 10, 20, 10, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			offset := tc.offset
			ok := handleScrollKey(tc.key, &offset, tc.pageHeight)
			if ok != tc.wantOK {
				t.Errorf("ok = %v, want %v", ok, tc.wantOK)
			}
			if offset != tc.wantOffset {
				t.Errorf("offset = %d, want %d", offset, tc.wantOffset)
			}
		})
	}
}

func TestMoveCursor(t *testing.T) {
	cases := []struct {
		name   string
		cursor int
		delta  int
		count  int
		want   int
	}{
		{"down", 0, 1, 3, 1},
		{"down_clamps", 2, 1, 3, 2},
		{"up", 2, -1, 3, 1},
		{"up_clamps", 0, -1, 3, 0},
		{"zero_delta", 1, 0, 3, 1},
		{"empty_down", 0, 1, 0, 0},
		{"empty_up", 0, -1, 0, 0},
		{"out_of_range_up", 5, -1, 3, 4},
		{"multi_step_clamp", 0, 10, 3, 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := moveCursor(tc.cursor, tc.delta, tc.count); got != tc.want {
				t.Errorf("moveCursor(%d, %d, %d) = %d, want %d",
					tc.cursor, tc.delta, tc.count, got, tc.want)
			}
		})
	}
}
