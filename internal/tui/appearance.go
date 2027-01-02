package tui

import (
	"image"
	"os"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/craigh33/cairn/internal/config"
)

type appearance struct {
	logo       image.Image
	profile    colorprofile.Profile
	background string
}

type palette struct {
	accent, quiet, focus, alert, failed, saved lipgloss.Style
}

func (m *Model) updateColours(msg tea.Msg) tea.Cmd {
	switch v := msg.(type) {
	case tea.ColorProfileMsg:
		m.profile = v.Profile
		m.styleInputs()
		// Cache the background even in plain mode for later theme changes.
		if m.terminalColours() && m.profile != colorprofile.ANSI {
			return tea.RequestBackgroundColor
		}
	case tea.BackgroundColorMsg:
		if v.Color != nil {
			m.background = config.Light
			if v.IsDark() {
				m.background = config.Dark
			}
			m.styleInputs()
		}
	}
	return nil
}

func (m *Model) plain() bool {
	return m.prefs.Portable.Theme == config.Plain || !m.terminalColours()
}

func (m *Model) terminalColours() bool {
	return os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb" &&
		m.profile != colorprofile.ASCII && m.profile != colorprofile.NoTTY
}

func (m *Model) colours() palette {
	if m.plain() {
		return palette{}
	}
	theme := m.prefs.Portable.Theme
	background := m.background
	if theme == config.Light || theme == config.Dark {
		background = theme
	}
	// Without a background reply or with a user-defined 16-colour palette,
	// preserve the terminal's own foreground/background contrast.
	if background == "" || m.profile == colorprofile.ANSI {
		return palette{
			accent: lipgloss.NewStyle().Bold(true),
			focus:  lipgloss.NewStyle().Reverse(true),
			failed: lipgloss.NewStyle().Bold(true),
		}
	}
	chooseColour := lipgloss.LightDark(background == config.Dark)
	mint := chooseColour(lipgloss.Color("#005B46"), lipgloss.Color("#63D9B4"))
	accent := mint
	switch theme {
	case "heather":
		accent = chooseColour(lipgloss.Color("#603193"), lipgloss.Color("#C9A2FF"))
	case "ocean":
		accent = chooseColour(lipgloss.Color("#005582"), lipgloss.Color("#72C5FF"))
	}
	ink := chooseColour(lipgloss.Color("#FFFFFF"), lipgloss.Color("#10232A"))
	quiet := chooseColour(lipgloss.Color("#465667"), lipgloss.Color("#A7B5C6"))
	amber := chooseColour(lipgloss.Color("#814400"), lipgloss.Color("#F2BB78"))
	red := chooseColour(lipgloss.Color("#9B203B"), lipgloss.Color("#FF929B"))
	return palette{
		accent: lipgloss.NewStyle().Bold(true).Foreground(accent),
		quiet:  lipgloss.NewStyle().Foreground(quiet),
		focus:  lipgloss.NewStyle().Bold(true).Background(accent).Foreground(ink),
		alert:  lipgloss.NewStyle().Foreground(amber),
		failed: lipgloss.NewStyle().Foreground(red),
		saved:  lipgloss.NewStyle().Foreground(mint),
	}
}

// Keep typed text on the terminal's own background, including the cursor line.
func (m *Model) styleInputs() {
	p := m.colours()
	field := textinput.StyleState{Prompt: p.accent, Placeholder: p.quiet, Suggestion: p.quiet}
	m.field.SetStyles(textinput.Styles{
		Focused: field, Blurred: field, Cursor: textinput.CursorStyle{Blink: true},
	})
	area := textarea.StyleState{
		Prompt: p.quiet, Placeholder: p.quiet, LineNumber: p.quiet, CursorLineNumber: p.accent,
		Selection: lipgloss.NewStyle().Reverse(true),
	}
	m.area.SetStyles(textarea.Styles{
		Focused: area, Blurred: area, Cursor: textarea.CursorStyle{Blink: true},
	})
}
