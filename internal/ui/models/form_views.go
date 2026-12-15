package models

import (
	"charm.land/bubbles/v2/textinput"
	"charm.land/lipgloss/v2"

	"github.com/BTCBap/hax/internal/ui/styles"
)

// renderFormField renders a labeled setup text input at the standard field width.
func renderFormField(instruction string, input textinput.Model) string {
	return styles.FixedWidth(43).Render(instruction + "\n" + input.View())
}

// renderCustomPathSection renders the optional custom derivation path input
// section shown below a script-type menu.
func renderCustomPathSection(show bool, input textinput.Model, err error, menuWidth int) string {
	if !show {
		return ""
	}
	section := "\n" + styles.BoldText.Render("Custom derivation path:") + "\n" +
		styles.FixedWidth(33).Render(input.View()) + "\n"
	errorLine := ""
	if err != nil {
		errorLine = lipgloss.NewStyle().MaxWidth(menuWidth).
			Render(styles.ErrorText.Render(err.Error()))
	}
	section += errorLine + "\n"
	section += styles.DimText.Render("enter: confirm • esc: cancel") + "\n"
	return section
}
