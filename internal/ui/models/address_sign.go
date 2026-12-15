package models

import (
	"strings"

	"charm.land/bubbles/v2/textinput"

	"github.com/BTCBap/hax/internal/ui/styles"
	"github.com/BTCBap/hax/internal/wallet"
)

// addressSignState is the stage of the BIP322 message signing tray.
type addressSignState int

const (
	addressSignIdle addressSignState = iota
	addressSignInput
	addressSignResult
	addressSignError
)

const (
	addressSignMinWidth   = 24
	addressSignMaxWidth   = 80
	addressSignInnerLines = 5 // title, blank, address, content, blank
)

// addressSignView is the fixed-height panel opened by "s" on the Addresses
// screen. Input, signature and error states reserve the same rows so the
// screen never shifts while signing.
type addressSignView struct {
	state     addressSignState
	address   string
	signature string
	errMsg    string
	width     int
	input     textinput.Model
}

// Active reports whether the signing tray is visible.
func (v addressSignView) Active() bool {
	return v.state != addressSignIdle
}

// open starts a new signing input for address. The panel is recreated so no
// message or result from a previous signing session leaks through.
func (v *addressSignView) open(address string, width int) {
	*v = addressSignView{
		state:   addressSignInput,
		address: sanitizeLine(address),
		width:   width,
		input:   newAddressSignInput(),
	}
	v.setWidth(width)
	v.input.Focus()
}

// close hides the tray and clears any sensitive message or signature.
func (v *addressSignView) close() {
	v.state = addressSignIdle
	v.address = ""
	v.signature = ""
	v.errMsg = ""
	v.input.Blur()
	v.input.SetValue("")
}

// setResult switches the tray to the signature result state.
func (v *addressSignView) setResult(signature string) {
	v.signature = sanitizeLine(signature)
	v.errMsg = ""
	v.state = addressSignResult
	v.input.Blur()
	v.input.SetValue("")
}

// setError switches the tray to the error state and clears the message.
func (v *addressSignView) setError(err error) {
	v.errMsg = ""
	if err != nil {
		v.errMsg = sanitizeLine(err.Error())
	}
	v.signature = ""
	v.state = addressSignError
	v.input.Blur()
	v.input.SetValue("")
}

// setWidth resizes the input to the current terminal width.
func (v *addressSignView) setWidth(width int) {
	v.width = width
	v.input.SetWidth(max(1, v.contentWidth()-len("Message: ")))
}

func newAddressSignInput() textinput.Model {
	ti := newTextInput()
	ti.Prompt = ""
	ti.Placeholder = "Message to sign"
	ti.CharLimit = wallet.MaxBIP322MessageSize
	return ti
}

func (v addressSignView) panelWidth() int {
	width := v.width
	if width <= 0 {
		width = addressSignMaxWidth
	}
	if width > addressSignMaxWidth {
		width = addressSignMaxWidth
	}
	if width < addressSignMinWidth {
		width = addressSignMinWidth
	}
	return width
}

func (v addressSignView) contentWidth() int {
	return v.panelWidth() - 4 // rounded border and one cell of padding each side
}

// View renders the fixed-height signing tray. Idle renders nothing.
func (v addressSignView) View() string {
	if !v.Active() {
		return ""
	}

	width := v.contentWidth()
	addressWidth := max(1, width-len("Address: "))
	addressLine := styles.DimText.Render("Address: ") +
		styles.NormalText.Render(truncateRunes(v.address, addressWidth, "…"))

	contentLine := ""
	switch v.state {
	case addressSignInput:
		contentLine = styles.DimText.Render("Message: ") + v.input.View()
	case addressSignResult:
		sigWidth := max(1, width-len("Signature: "))
		contentLine = styles.DimText.Render("Signature: ") +
			styles.SuccessText.Render(truncateRunes(v.signature, sigWidth, "…"))
	case addressSignError:
		contentLine = styles.ErrorText.Render(truncateRunes(v.errMsg, width, "…"))
	}

	inner := make([]string, addressSignInnerLines)
	inner[0] = styles.SectionTitleStyle.Render("Sign Message")
	inner[1] = ""
	inner[2] = addressLine
	inner[3] = contentLine
	inner[4] = ""

	return styles.EditBoxStyle.
		Width(v.panelWidth()).
		Render(strings.Join(inner, "\n"))
}

// footerHelp returns the key hints for the tray's current state.
func (v addressSignView) footerHelp() string {
	switch v.state {
	case addressSignInput:
		return styles.RenderHelp(
			styles.HK("enter", "sign"),
			styles.HK("esc", "cancel"),
		)
	case addressSignResult:
		return styles.RenderHelp(
			styles.HK("c", "copy signature"),
			styles.HK("esc", "close"),
		)
	case addressSignError:
		return styles.RenderHelp(styles.HK("esc", "close"))
	}
	return ""
}
