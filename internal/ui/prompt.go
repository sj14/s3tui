package ui

import (
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type promptKind int

const (
	promptDownload promptKind = iota
	promptCopy
	promptMove
	promptSearch
	promptDeletePrefix
)

func (k promptKind) String() string {
	switch k {
	case promptDownload:
		return "download"
	case promptMove:
		return "move"
	case promptSearch:
		return "search"
	case promptDeletePrefix:
		return "delete prefix"
	default:
		return "copy"
	}
}

// promptState is the path input shown above the help line.
type promptState struct {
	kind  promptKind
	title string
	input textinput.Model

	// source of a download, copy or move
	bucket    string
	key       string
	versionID string
	recursive bool
	size      int64
}

func (m Model) newPrompt(kind promptKind, title, value string) *promptState {
	input := newInput(m.theme, value, max(10, m.width-len(title)-6))
	input.Focus()

	return &promptState{kind: kind, title: title, input: input}
}

func (p *promptState) view(t theme) string {
	return t.accent.Render(p.label()) + p.input.View()
}

// cursor is where the terminal cursor goes, relative to the start of view.
func (p *promptState) cursor() *tea.Cursor {
	cursor := p.input.Cursor()
	if cursor != nil {
		cursor.X += lipgloss.Width(p.label())
	}

	return cursor
}

func (p *promptState) label() string { return p.title + ": " }

// newInput is a text field drawn with the real cursor of the terminal rather
// than an imitation which blinks through the update loop. Whoever renders it
// puts the cursor on screen, see Model.View.
func newInput(t theme, value string, width int) textinput.Model {
	input := textinput.New()
	input.Prompt = ""
	input.SetVirtualCursor(false)

	styles := textinput.DefaultStyles(t.dark)
	styles.Cursor.Color = nil // keep the cursor color the terminal is set up with
	input.SetStyles(styles)

	input.SetValue(value)
	input.CursorEnd()
	input.SetWidth(width)

	return input
}
