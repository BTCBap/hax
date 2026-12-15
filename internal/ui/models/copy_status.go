package models

import "time"

// copyFeedbackDuration is how long copy/status confirmations stay visible.
const copyFeedbackDuration = 2 * time.Second

// copyStatus holds the short-lived feedback state shared by screens that show
// a copy or status badge.
type copyStatus struct {
	showCopied bool
	copiedTime time.Time
}

// trigger shows the badge starting at now.
func (c *copyStatus) trigger(now time.Time) {
	c.showCopied = true
	c.copiedTime = now
}

// expired reports whether an active badge has outlived copyFeedbackDuration.
func (c copyStatus) expired(now time.Time) bool {
	return c.showCopied && now.Sub(c.copiedTime) > copyFeedbackDuration
}

// visible reports whether the badge should render at now.
func (c copyStatus) visible(now time.Time) bool {
	return c.showCopied && now.Sub(c.copiedTime) <= copyFeedbackDuration
}
