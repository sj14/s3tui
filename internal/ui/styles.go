package ui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// theme holds every style of the UI. Which colors are readable depends on the
// background of the terminal, which is only known once the terminal answered
// tea.RequestBackgroundColor: until then the dark variant is used, that is
// what most terminals have.
type theme struct {
	dark bool

	accentColor color.Color

	app       lipgloss.Style
	dim       lipgloss.Style
	err       lipgloss.Style
	ok        lipgloss.Style
	crumb     lipgloss.Style
	selected  lipgloss.Style
	accent    lipgloss.Style
	warn      lipgloss.Style
	prefixRow lipgloss.Style
	header    lipgloss.Style
	footer    lipgloss.Style
	popup     lipgloss.Style // the error box
	form      lipgloss.Style // the box of the random upload
}

func newTheme(dark bool) theme {
	lightDark := lipgloss.LightDark(dark)

	accent := lightDark(lipgloss.Color("#7D56F4"), lipgloss.Color("#B197FC"))
	dim := lightDark(lipgloss.Color("#6C6C6C"), lipgloss.Color("#8A8A8A"))
	errColor := lightDark(lipgloss.Color("#B00020"), lipgloss.Color("#FF6B6B"))
	ok := lightDark(lipgloss.Color("#207D3A"), lipgloss.Color("#77DD77"))
	warn := lightDark(lipgloss.Color("#A15C00"), lipgloss.Color("#FFC46B"))
	prefix := lightDark(lipgloss.Color("#1C6FD0"), lipgloss.Color("#79B8FF"))

	box := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)

	return theme{
		dark:        dark,
		accentColor: accent,
		app:         lipgloss.NewStyle().Bold(true).Foreground(accent),
		dim:         lipgloss.NewStyle().Foreground(dim),
		err:         lipgloss.NewStyle().Foreground(errColor),
		ok:          lipgloss.NewStyle().Foreground(ok),
		crumb:       lipgloss.NewStyle().Bold(true),
		selected:    lipgloss.NewStyle().Foreground(accent).Bold(true),
		accent:      lipgloss.NewStyle().Foreground(accent).Bold(true),
		warn:        lipgloss.NewStyle().Foreground(warn),
		prefixRow:   lipgloss.NewStyle().Foreground(prefix),
		header:      lipgloss.NewStyle().Padding(0, 1),
		footer:      lipgloss.NewStyle().Padding(0, 1),
		popup:       box.BorderForeground(errColor),
		form:        box.BorderForeground(accent),
	}
}
