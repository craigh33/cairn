package tui

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/config"
)

const helpText = `↑ ↓ or k j   Navigate
Enter         Open the highlighted item
Esc           Back or cancel
/             Filter the current list
Space         Select an item
r             Review selected changes
i             Import existing context from Overview
p             Switch project from Overview or Providers
Providers     Space select · s scan · m Claude topics
              f reviewed Markdown · r refresh detection
s             Settings from Overview
Ctrl+S        Save an editor or provider selection
Ctrl+C        Cancel a read or quit

Memories are private, inactive notes. The library holds portable rules, guidance, skills and selected notes. Use Providers to scan a source. Select items with Space and press r to review the destination before writing.`

type row struct {
	label, hint string
	index       int
}

func (m *Model) rows() []row {
	var rows []row
	switch m.page {
	case home:
		return []row{
			{label: notes, hint: "Search, add and edit private notes"},
			{label: library, hint: "Browse skills and rules · stage for an agent"},
			{label: providers, hint: "i  Import existing context"},
			{label: "Project", hint: "Switch between personal and project scope"},
			{label: settings, hint: "Preferences and local storage"},
		}
	case settings:
		for i, f := range m.prefs.Fields() {
			value := f.Value
			if value == "" {
				value = "Default"
			}
			rows = append(rows, row{f.Key + "   " + value, f.Scope + " · " + f.Source, i})
		}
	case providers:
		return m.sourceRows()
	case targets, choose:
		return m.providerRows()
	case notes:
		for i, n := range m.memories {
			if m.matches(n.Content) {
				rows = append(rows, row{clean(n.Content), fmt.Sprintf("revision %d", n.Revision), i})
			}
		}
	case library, scan:
		for i, item := range m.items {
			label := fmt.Sprintf("%s%s  %s", mark(m.selected[item.ID]), item.Kind, artifactLabel(item))
			hint := item.Source.Tool + " " + item.Activation
			if item.Kind == "note" {
				label = "Inactive " + label
			}
			if m.matches(label + " " + hint + " " + item.Scope.Project + " " + item.Scope.Directory) {
				rows = append(rows, row{label, hint, i})
			}
		}
	}
	return rows
}

func mark(selected bool) string {
	if selected {
		return "[✓] "
	}
	return "[ ] "
}

func (m *Model) matches(value string) bool {
	return strings.Contains(strings.ToLower(value), strings.ToLower(m.query))
}

func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
}

type palette struct {
	accent, quiet, focus, alert lipgloss.Style
}

func colours(theme string) palette {
	if theme == config.Plain || os.Getenv("NO_COLOR") != "" {
		return palette{}
	}
	accent := "#63D9B4"
	switch theme {
	case "heather":
		accent = "#C9A2FF"
	case "ocean":
		accent = "#72C5FF"
	}
	return palette{
		accent: lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(accent)),
		quiet:  lipgloss.NewStyle().Foreground(lipgloss.Color("#96A4B6")),
		focus:  lipgloss.NewStyle().Bold(true).Background(lipgloss.Color(accent)).Foreground(lipgloss.Color("#10232A")),
		alert:  lipgloss.NewStyle().Foreground(lipgloss.Color("#F2BB78")),
	}
}

func (m *Model) scopeName() string {
	if m.project == "" {
		return "Personal"
	}
	return m.project
}

func (m *Model) contentWidth() int { return max(1, m.width-horizontalPadding) }

func (m *Model) detailLines() []string {
	parts := strings.Split(m.detail, "\n")
	for i, line := range parts {
		parts[i] = clean(line)
	}
	return strings.Split(ansi.Hardwrap(strings.Join(parts, "\n"), m.bodyWidth(), true), "\n")
}

func (m *Model) maxOffset() int { return max(0, len(m.detailLines())-m.bodyHeight()) }

func (m *Model) bodyHeight() int { return max(1, m.height-chromeHeight) }

func (m *Model) body(p palette) string {
	switch m.page {
	case unavailable:
		return ansi.Wrap("Check your local profile and settings.toml, then press Enter to retry.", m.contentWidth(), "")
	case setup:
		return m.welcome(p)
	case entry:
		return m.field.View()
	case edit:
		return m.area.View()
	case inspect, review, confirm:
		lines := m.detailLines()
		start := min(m.offset, max(0, len(lines)-m.bodyHeight()))
		return strings.Join(lines[start:min(len(lines), start+m.bodyHeight())], "\n")
	}
	return m.listView(p)
}

func (m *Model) listView(p palette) string {
	rows := m.rows()
	if len(rows) == 0 {
		return m.emptyList()
	}
	width := m.bodyWidth()
	count := m.bodyHeight()
	start := max(0, m.pos-count+1)
	lines := make([]string, 0, count)
	for i := start; i < min(len(rows), start+count); i++ {
		r := rows[i]
		label := "  " + clean(r.label)
		if i == m.pos {
			label = "› " + clean(r.label)
		}
		if m.width < narrow && m.page == settings {
			label = strings.Split(r.hint, " · ")[0] + " " + label
		}
		if m.width >= narrow && r.hint != "" {
			hint := clean(r.hint)
			if m.hasRoom() {
				hint = ansi.Truncate(hint, max(1, width-lipgloss.Width(label)-3), "…")
			}
			left := max(width-lipgloss.Width(hint)-3, 1)
			label = lipgloss.NewStyle().Width(left).Render(ansi.Truncate(label, left, "…")) + "  " + hint
		}
		label = ansi.Truncate(label, width, "…")
		if i == m.pos {
			label = p.focus.Width(width).Render(label)
		}
		lines = append(lines, label)
	}
	if m.page == providers {
		lines = m.providerDetails(lines, count)
	}
	if m.page == home && count >= 10 {
		lines = append(
			lines,
			"",
			p.quiet.Render("LIBRARY"),
			clean(m.prefs.Config.Root),
			p.quiet.Render("PROVIDERS"),
			strings.Join(m.prefs.Enabled(), "  ·  "),
		)
	}
	return strings.Join(lines, "\n")
}

func (m *Model) footer() string {
	if m.page == providers {
		if m.width < narrow {
			return "Enter Open  s Scan  f File  ?"
		}
		return "Enter Open  s Scan  m Topics  f File  p Project  r Refresh  ? Help"
	}
	if m.page == scan && m.sourceNote.path != "" {
		return "Space Pick  r Review  f File  / Filter  Enter View  Esc Back"
	}

	if m.width < narrow {
		if short := m.smallFooter(); short != "" {
			return short
		}
	}
	switch m.page {
	case unavailable:
		return "Enter  Retry    Esc  Quit"
	case setup:
		return "Enter Start  c Customise  Esc Quit"
	case entry:
		return "Enter  Continue    Esc  Cancel"
	case edit:
		return "Ctrl+S  Review    Esc  Cancel"
	case confirm:
		return "y  Confirm    Esc  Cancel    ↑↓  Scroll"
	case choose:
		return "Space Toggle  Ctrl+S Review  Esc Back"
	case review:
		if m.plan.PreviewOnly {
			return "Preview only    Esc  Back    ↑↓  Scroll"
		}
		if m.fileCount == 0 {
			return "Esc  Back"
		}
		return "Enter  Review write    Esc  Back    ↑↓  Scroll"
	case inspect:
		return "↑↓  Scroll    Esc  Back"
	case notes:
		return "a Add   e Edit   d Delete   / Filter   Enter View   Esc Back"
	case scan, library:
		return "Space Select   r Review   / Filter   Enter View   Esc Back"
	case settings:
		return "Enter  Edit    r  Reset    Esc  Back"
	case home:
		return "Enter Open   i Import   p Project   s Settings   ? Help   q Quit"
	default:
		return "↑↓  Move    Enter  Select    Esc  Back"
	}
}

func (m *Model) title() string {
	switch m.page {
	case confirm, inspect, entry, edit:
		return m.prompt
	case scan:
		return m.workspace.Tool + " · " + scan + fmt.Sprintf(" (%d)", len(m.items))
	case library, notes:
		if m.query != "" {
			return m.page + " / " + m.query
		}
	}
	return m.page
}

// View renders a size-bounded alternate screen with contextual shortcuts.
func (m *Model) View() tea.View {
	screen := tea.NewView("")
	screen.AltScreen = true
	if m.tooSmall() {
		screen.SetContent("Enlarge the terminal or press Ctrl+C.")
		return screen
	}
	p := colours(m.prefs.Portable.Theme)
	width := m.contentWidth()
	rule := p.quiet.Render(strings.Repeat("─", width))
	header := p.accent.Render("◆ CAIRN") + "  " + p.quiet.Render(m.version) + "   /   " + clean(m.scopeName())
	status := m.status
	if status == "" && m.page == providers {
		status = m.providerStatus()
	}
	if status == "" && m.page == settings {
		status = "Portable → settings.toml    Local → profile.toml"
	}
	if status == "" && m.page == home {
		status = "Storage  ·  " + m.prefs.Config.Driver
	}
	if status == "" && m.page == choose {
		status = "Order  ·  " + strings.Join(m.choices, ", ")
	}
	lines := []string{header, rule, p.accent.Render(clean(m.title())), ""}
	body := strings.Split(m.body(p), "\n")
	for i := range m.bodyHeight() {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		lines = append(lines, line)
	}
	m.decorate(&screen, lines, p)
	lines = append(lines, "", p.alert.Render(clean(status)), rule, m.footer())
	for i, line := range lines {
		lines[i] = "  " + ansi.Truncate(line, width, "…")
	}
	screen.SetContent(strings.Join(lines, "\n"))
	return screen
}

func (m *Model) providerRows() []row {
	var rows []row
	list := m.prefs.Enabled()
	if m.page == choose {
		list = config.Providers()
	}
	for i, name := range list {
		label := name
		if m.page == choose {
			label = mark(slices.Contains(m.choices, name)) + name
		}
		hint := map[string]string{"kiro": "v3", "antigravity": "CLI", "cursor": "Project · preview only"}[name]
		rows = append(rows, row{label, hint, i})
	}
	return rows
}

func (m *Model) welcome(p palette) string {
	intro := "Start a local library with SQLite."
	if m.prefs.Config.Driver != config.SQLite {
		intro = "Start with your configured database (" + clean(m.prefs.Config.Driver) + ")."
	}
	const welcomeRows = 8
	if m.bodyHeight() < welcomeRows {
		return ansi.Wrap(intro+"\n"+clean(m.prefs.Config.Root), m.contentWidth(), "")
	}
	location := p.accent.Render("Library") + "  " + clean(m.prefs.Config.Root)
	message := intro + "\n\n" + location + "\n\nYou can change providers in Settings. Cairn only scans when you ask."
	return ansi.Wrap(message, m.bodyWidth(), "")
}

func (m *Model) emptyList() string {
	if m.query != "" {
		return "No matches. Press / to change the filter."
	}
	if m.page == notes {
		return "No notes yet. Press a to add."
	}
	if m.page == library {
		return "Library empty. Scan a provider."
	}
	return "No items · f Choose a .md file"
}

func (m *Model) smallFooter() string {
	switch m.page {
	case setup:
		return "Enter Start  c Customise  q Quit"
	case notes:
		return "a Add  e Edit  d Del  / Filter"
	case home:
		return "i Import  p Project  ? Help"
	case library, scan:
		return "Space Pick  r Review  / Filter"
	case choose:
		return "Space Toggle  Ctrl+S Review"
	case settings:
		return "Enter Edit  r Reset  Esc Back"
	}
	return ""
}
