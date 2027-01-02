package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type shortcutHelp struct {
	lines     []string
	filter    string
	searching bool
	offset    int
}

const (
	escBack     = "Esc Back"
	openActions = "↑↓ Move  Enter Open  Esc Back"
)

func splitActions(footer string) []string {
	var actions []string
	for action := range strings.SplitSeq(footer, "  ") {
		if action = strings.TrimSpace(action); action != "" && action != "?" && action != "? Help" {
			actions = append(actions, action)
		}
	}
	return actions
}

// The first actions have priority in the footer. Every action is searchable,
// even if it doesn't fit. Keep the order independent of the terminal size.
func (m *Model) commands() []string {
	if m.statusReview != nil {
		return []string{"↑↓ Scroll", "PgUp/PgDn Page", "Home First", "End Last", "Enter Close", "F2 Close", escBack}
	}
	actions := splitActions(m.footer())
	switch m.page {
	case home, advanced:
		actions = append(actions, "v Preferences", "w Switch agent", "x Conflicts", "p Project", "r Refresh",
			"c Library location", "a Discover", "m Managed files", "u Local")
		if m.page == home {
			actions = append(actions, "b Backup")
		} else {
			actions = append(actions, "/ Search", "g Sharing")
		}
	case automationScreen:
		if m.automationState.git == nil && m.automationState.choices == nil {
			for _, a := range m.automationState.actions() {
				actions = append(actions, a.key+" "+a.title)
			}
		}
		actions = append(actions, "Home First", "End Last")
	case confirm:
		if m.privateSetup != nil {
			actions = append(actions, "p Private")
		}
		if m.prompt != discardDraft {
			actions = append(actions, "y "+m.confirmChoices()[1])
		}
	case notes, inspect, settings:
		actions = append(actions, "Home First", "End Last")
	case groupPreview:
		if m.groupPreview.Duplicates > 0 {
			actions = append(actions, "d Duplicates")
		}
	case review:
		if m.plan.HasDuplicates() {
			actions = append(actions, "d Duplicates")
		}
	case choose, destinations, adopt:
		actions = append(actions, "Ctrl+S Review")
	}
	return actions
}

func footerLabel(action string, compact bool) string {
	switch action {
	case "a Set up multiple agents":
		if compact {
			return "a Agents"
		}
		return "a Multiple agents"
	case "i Inspect current setup":
		return "i Status"
	case "Space Cycle through levels":
		return "Space Cycle"
	case "m Memory and Cairn skill":
		return "m Memory"
	case "s Memory + startup refresh":
		return "s Startup"
	case "c Startup + prompt checks":
		return "c Capture"
	case "o Open portable copies":
		return "o Portable"
	case "p Personal defaults":
		return "p Defaults"
	}
	if !compact {
		return action
	}
	switch action {
	case "Enter Review Obsidian changes":
		return "Enter Review Obsidian"
	case "Enter Inspect":
		return "Enter View"
	case "c Clear filter":
		return "c Clear"
	case "g Sync to providers":
		return "g Sync"
	case "e Export as instructions":
		return "e Instructions"
	case "Space Select":
		return "Space Pick"
	case "s Skills only":
		return "s Skills"
	case "Enter Select":
		return "Enter Go"
	case "←→ Choose":
		return "←→ Pick"
	}
	return action
}

func (h *shortcutHelp) footer() string {
	switch {
	case h.searching:
		return "Enter Done  Esc Clear"
	case h.filter != "":
		return "/ Find  ↑↓ Scroll  Esc Clear  ?"
	default:
		return "/ Find  ↑↓ Scroll  Esc Close  ?"
	}
}

func (m *Model) visibleFooter() string {
	if m.help != nil {
		return m.help.footer()
	}
	if m.cancel != nil {
		if m.writing {
			return "Please wait"
		}
		return "Esc Cancel"
	}
	help, back := "?", escBack
	if m.statusReview == nil && (m.page == entry || m.page == edit) {
		help = "F1"
	}
	commands := m.commands()
	actions := commands[:0]
	for _, action := range commands {
		if strings.HasPrefix(action, "Esc") {
			back = action
		} else {
			actions = append(actions, action)
		}
	}
	separator := "  "
	if m.width >= narrow {
		help += " Help"
	}
	if m.width < 50 && back == escBack {
		back = "Esc"
	}
	if m.statusReview == nil && m.width < 40 && (m.page == switchAgent || m.page == confirm) {
		separator = " "
	}
	if m.statusReview == nil && m.page == home {
		back = "q Quit" + separator + back
	}
	return fitActions(actions, m.contentWidth(), separator, back+separator+help)
}

func fitActions(actions []string, width int, separator, tail string) string {
	var line strings.Builder
	space := width - ansi.StringWidth(tail)
	for _, action := range actions {
		action = footerLabel(action, width < narrow-horizontalPadding)
		size := ansi.StringWidth(action) + len(separator)
		if size <= space {
			line.WriteString(action)
			line.WriteString(separator)
			space -= size
		}
	}
	return line.String() + tail
}

func (m *Model) helpLines() []string {
	lines := m.commands()
	if m.statusReview != nil {
		return append(lines, "j/k Down/up", "? Help", "Ctrl+C Quit")
	}
	if m.importStatus(m.pageStatus()) != "" {
		lines = append(lines, "F2 Status details")
	}
	if m.page == entry || m.page == edit {
		return append(lines, "F1 Help", "Ctrl+C Quit")
	}
	if body := m.helpText(); body != "" {
		lines = append(lines, "")
		lines = append(lines, strings.Split(body, "\n")...)
		lines = append(lines, "")
	}
	if m.page != unavailable {
		movement := "↑↓ or j/k Move"
		for _, line := range lines {
			if strings.HasPrefix(line, "↑↓ ") {
				movement = "j/k Down/up"
				break
			}
		}
		lines = append(lines, movement, "PgUp/PgDn Page")
	}
	return append(lines, "q Quit", "? Help", "Ctrl+C Quit")
}

// Render on a copy. Help can cover a confirmation, editor or reader without
// replacing its return page, scroll position or pending action.
func (m *Model) helpPage() Model {
	h := m.help
	page := *m
	page.help, page.statusReview = nil, nil
	page.status = ""
	lines := h.lines
	if h.searching || h.filter != "" {
		page.status = "Find  " + h.filter
		if !h.searching {
			page.status = "Matches for " + h.filter
		}
		query := strings.ToLower(h.filter)
		lines = nil
		for _, line := range h.lines {
			if strings.Contains(strings.ToLower(line), query) {
				lines = append(lines, line)
			}
		}
		if len(lines) == 0 {
			lines = []string{"No matches · Esc clears search"}
		}
	}
	page.show(shortcuts, strings.Join(lines, "\n"))
	page.offset = h.offset
	return page
}

func (m *Model) helpKey(v tea.KeyPressMsg) tea.Cmd {
	key, h := v.String(), m.help
	switch {
	case key == keyEsc && (h.searching || h.filter != ""):
		h.searching, h.filter, h.offset = false, "", 0
	case key == keyEsc || key == "f1":
		m.help = nil
	case h.searching:
		switch key {
		case keyEnter:
			h.searching = false
		case "backspace":
			if r := []rune(h.filter); len(r) > 0 {
				h.filter = string(r[:len(r)-1])
			}
		default:
			h.filter += v.Text
		}
	case key == "?":
		m.help = nil
	case key == "/":
		h.searching, h.offset = true, 0
	default:
		page := m.helpPage()
		end := page.maxOffset()
		offset := min(end, h.offset)
		switch key {
		case keyDown, "j":
			offset++
		case keyUp, "k":
			offset--
		case keyPgDown:
			offset += page.bodyHeight() - 1
		case keyPgUp:
			offset -= page.bodyHeight() - 1
		case keyHome:
			offset = 0
		case keyEnd:
			offset = end
		}
		h.offset = min(end, max(0, offset))
	}
	if m.help == nil && m.statusReview == nil {
		return m.resumeInput()
	}
	return nil
}
