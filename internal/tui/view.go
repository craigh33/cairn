package tui

import (
	"cmp"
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

const compactPickerWidth = 54

const helpText = `↑ ↓ or k j   Navigate
Enter         Open the highlighted item
Esc           Back or cancel
/             Search memories or filter a list
Space         Select an item
r             Review selected changes
b             Add picks from scan results · review them in Providers
a             Adopt existing agent configuration
g             Sync portable memories with your providers
w             Switch agent for this repository
w then a      Set up project memory for multiple agents
v             Review project preferences
Preferences   r Agents · b Export · o Portable copies · p Personal defaults
x             Compare conflicting memories
m             Review managed files by scope
i             Import existing context
c             Customise library and providers
r             Refresh memories from Overview
g             Sync memories · c Customise filters and optional commands
u             Modules · add a source, review changes and pause refresh
b             Schedule, export or back up to Git
Memories      v Suggest preference · s Share · g Group or expand identical notes
p             Choose a project
Providers     Space select · s scan · n Saved notes
              m Claude project topics
              f Markdown · r refresh
Scan results  / Filter by file or action · b Add · r Review
Private notes s Rescan
s             Settings from Overview
              o Optional Obsidian folder
              p Personal defaults
Ctrl+S        Save edits or providers
Ctrl+C        Cancel a read or quit

Use g on Overview to sync all eligible memories to providers across projects. Use s on a memory to save one copy, then e only to export instructions. The library holds portable rules, guidance, skills and selected notes. Use Providers to scan a source. Select items with Space and press r to review the destination before writing.`

const preferenceHelp = `Project preferences
o      Open portable copies
p      Personal defaults

Found in memories
Enter  Preview before saving
g      Next matching source
d      Hide this wording here

Saved preferences
Enter  Show wording and source
r      Choose receiving agents
b      Export a portable copy
x      Replace an approved rule
       Start with the rule or a
       saved suggestion
e      Edit and clear recipients
d      Remove the saved rule`

const defaultHelp = `Personal defaults
a      Add a private rule
Enter  Show wording and agents
r      Use original wording here
x      Change wording here
f      Turn off here
e      Edit and clear approvals
d      Remove from all projects`

type row struct {
	label, hint   string
	index, copies int
}

func (m *Model) rows() []row {
	switch m.page {
	case filterPicker:
		return m.filterRows()
	case customise:
		return m.selection.rows()
	case modulesPage, cataloguePage, moduleRecipients, pendingPage:
		return m.moduleRows()
	case home, advanced:
		return m.overviewRows()
	case vaultPage:
		return m.vaultRows()
	case settings:
		return m.settingsRows()
	case providers:
		return m.sourceRows()
	case providerSync:
		return m.syncRows()
	case importGroups:
		return m.importRows()
	case portablePreferences:
		return m.copyRows()
	case personalDefaults:
		return m.defaultRows()
	case recipients, defaultAgents:
		return m.recipientRows()
	case replaceRule:
		return m.replacementRows(m.sharePos)
	case conflictPage:
		return m.conflictRows()
	case preferences:
		return m.preferenceRows()
	case switchAgent:
		return m.switchRows()
	case managed:
		return m.managedRows()
	case share, guidance, targets, choose, destinations:
		return m.providerRows()
	case notes:
		return m.noteRows()
	case adopt:
		return m.adoptionRows()
	case scan:
		if m.privateScan() {
			return m.privateRows()
		}
		return m.portableRows()
	case library:
		return m.libraryRows()
	}
	return nil
}

func (m *Model) libraryRows() []row {
	var rows []row
	for i, item := range m.items {
		label := fmt.Sprintf("%s%s  %s", mark(m.selected[item.ID]), item.Kind, artifactLabel(item))
		hint := item.Source.Tool + " " + item.Activation
		if item.Kind == "note" {
			label = "Inactive " + label
		}
		if m.matches(label + " " + hint + " " + item.Scope.Project + " " + item.Scope.Directory) {
			rows = append(rows, row{label: label, hint: hint, index: i})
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
		if unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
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
	if m.page == inspect && m.prompt == currentCheckout {
		return m.switcher.setup.Project
	}
	if m.page == personalDefaults || m.page == defaultAgents {
		return cmp.Or(m.defaults.Project, "Personal")
	}
	if len(m.switcher.projects) > 0 {
		return m.switcher.projects[m.switcher.index]
	}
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
	body := strings.Join(parts, "\n")
	if m.page == confirm && m.prompt == reviewSetup && (m.width < narrow || m.bodyHeight() < 10) {
		body = m.setupWarning() + body
	}
	summaries := []string{confirmReplacement, reviewSetup, autoSync, changeSync, stopSync, localSync, connectModules}
	prose := slices.Contains(summaries, m.prompt) || strings.HasPrefix(m.prompt, filterReview)
	if m.illustrated() || (m.page == confirm && prose) {
		body = ansi.Wrap(body, m.bodyWidth(), "")
	}
	return strings.Split(ansi.Hardwrap(body, m.bodyWidth(), true), "\n")
}

func (m *Model) maxOffset() int { return max(0, len(m.detailLines())-m.bodyHeight()) }

func (m *Model) bodyHeight() int { return max(1, m.height-chromeHeight) }

func (m *Model) body(p palette) string {
	switch m.page {
	case automationScreen:
		return m.automationView()
	case unavailable:
		if m.cancel != nil {
			return ""
		}
		return ansi.Wrap("Check your local profile and settings.toml, then press Enter to retry.", m.contentWidth(), "")
	case entry:
		if m.back == guidance || m.back == managed {
			return m.repositoryEntry()
		}
		return m.field.View()
	case edit:
		return m.area.View()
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
	if m.page == notes && m.width < wideMemories {
		count /= 2
	}
	start := max(0, m.pos-count+1)
	lines := make([]string, 0, count)
	for i := start; i < min(len(rows), start+count); i++ {
		r := rows[i]
		var meta string
		if m.page == notes {
			r, meta = m.memoryRow(r)
		}
		lines = append(lines, m.listLine(r, i == m.pos, width, p))
		if meta != "" {
			lines = append(lines, p.quiet.Render(ansi.Truncate("  "+clean(meta), width, "…")))
		}
	}
	if m.page == switchAgent {
		lines = m.switchDetails(lines, p)
	}
	if m.page == providers {
		lines = m.providerDetails(lines, count)
	}
	if m.page == providerSync {
		lines = append(
			lines,
			"",
			"Open Cairn to sync. Start a new agent session to receive guidance.",
			"c  Customise filters or enable the optional Cairn command.",
		)
		if m.width >= narrow {
			lines = append(
				lines,
				"",
				"Your choices stay on this machine. No checkout required.",
				"All synced notes across projects unless you set filters.",
			)
		}
	}
	if m.page == choose && m.source == firstRun {
		lines = append(
			lines,
			"c Customise for one agent · p Import privately",
			"Claude imports topics. All receive at startup.",
		)
	}
	if m.page == home && count > len(rows) {
		lines = append(lines, "", p.quiet.Render("MEMORY SOURCES"))
		lines = append(lines, m.overview...)
		if count > len(lines)+1 {
			lines = append(lines, p.quiet.Render("LIBRARY"), clean(m.prefs.Config.Root))
		}
	}
	return strings.Join(lines, "\n")
}

func (m *Model) listLine(r row, selected bool, width int, p palette) string {
	label := m.rowLabel(r)
	if selected {
		label = "› " + label
	} else {
		label = "  " + label
	}
	if m.width < narrow &&
		(m.page == modulesPage || m.page == cataloguePage || m.page == moduleRecipients || m.page == customise || m.page == providerSync || m.page == choose && m.source == firstRun) {
		label += "  " + clean(r.hint)
	}
	if m.width < narrow && m.page == settings {
		label = strings.Split(r.hint, " · ")[0] + " " + label
	}
	if m.width >= narrow && r.hint != "" {
		hint := m.rowHint(r.hint, label, width)
		left := max(width-lipgloss.Width(hint)-3, 1)
		label = lipgloss.NewStyle().Width(left).Render(ansi.Truncate(label, left, "…")) + "  " + hint
	}
	label = ansi.Truncate(label, width, "…")
	if selected {
		return p.focus.Width(width).Render(label)
	}
	return label
}

func (m *Model) contextFooter() string {
	switch m.page {
	case filterPicker:
		return "Space Pick  Enter Done  Esc Back"
	case customise:
		if m.width < narrow {
			return "Enter Pick  e Type  Esc Back"
		}
		return "Enter Choose or toggle  e Type IDs  Esc Back"
	case automationScreen:
		return "↑↓ Move  Enter Choose  Esc Back"
	case switchAgent:
		return m.switchFooter()
	case personalDefaults:
		return "a Add  r Use here  x Override  f Off here  e Edit  d Remove  Enter View"
	case recipients, defaultAgents:
		if m.width < narrow {
			return "Space Pick  Enter Review  Esc"
		}
		return "Space Toggle  Enter Review  Esc Back"
	case replaceRule:
		return "Enter Compare  Esc Back"
	case conflictPage:
		return m.conflictFooter()
	case portablePreferences:
		return "Enter Restore  d Revoke  Esc Back"
	case managed:
		return "r Review scope  d Destinations  e Edit  Enter View  Esc Back"
	case destinations:
		return "Space Toggle  Ctrl+S Review  Esc Back"
	case adopt:
		return "Space Pick  s Skills only  r Review  n Details  Enter View  Esc Skip"
	}
	if m.page == choose && m.source == firstRun {
		if len(m.choices) == 0 {
			return "Space Toggle  Enter Continue  Esc Quit"
		}
		return "Space Pick  c Customise  Enter Review  p Import privately  Esc Quit"
	}

	if m.page == providers {
		if m.width < narrow {
			return "g Sync  s Scan  f File  n Notes"
		}
		return "g Sync memories  s Scan  n Notes  m Topics  f File  p Project  r Refresh  ?"
	}
	if m.privateScan() {
		return "Space Pick  r Review  / Filter  s Rescan  f File  Enter View  Esc"
	}

	return ""
}

func (m *Model) pageFooter() string {
	switch m.page {
	case modulesPage:
		if m.pos == 0 {
			return "Enter Notes  l Dotfiles only  g Agents  a Add repository  Esc Back"
		}
		if m.pos == 1 {
			return "Enter Add repository  Esc Back"
		}
		return "a Add  Space Enable/disable  p Pause/resume  r Rollback  d Remove  Enter Review"
	case pendingPage:
		return "Enter Use incoming  m Keep mine  c Make local copy  Esc Back"
	case moduleRecipients:
		return "Space Pick  Enter Done  Esc Back"
	case cataloguePage:
		return "Space Select  Enter Review  s Skills  t Recipients  f Follow/pin  Esc Back"
	}
	if m.page == providerSync {
		if m.width < narrow {
			return "Space Pick  c Filter  l Local  Enter Review  Esc"
		}
		return "Space Pick  c Customise  l Dotfiles only  x Clear  Enter Review  Esc"
	}
	if m.page == preferences {
		return m.preferenceFooter()
	}
	if m.page == notes && m.noteProvider != "" {
		if m.width < narrow {
			return "v Suggest  s Share  e Edit  /"
		}
		return "v Suggest  e Edit  d Del  s Share  g Group  / Filter  Enter View  i Providers"
	}
	if footer := m.importFooter(); footer != "" {
		return footer
	}
	if m.width < narrow {
		if short := m.smallFooter(); short != "" {
			return short
		}
	}
	footer := m.contextFooter()
	if m.page == scan {
		return strings.Replace(footer, "Space Pick", "Space  b Add", 1)
	}
	return footer
}

func (m *Model) confirmFooter() string {
	switch m.prompt {
	case autoSync:
		if m.privateSetup != nil {
			return "y Connect  p Private  Esc Back"
		}
		return "y Connect  Esc Cancel  ↑↓ Scroll"
	case stopSync:
		return "y Stop  Esc Cancel"
	case changeSync, localSync:
		return "y Save  Esc Cancel  ↑↓ Scroll"
	}
	if m.toggleDuplicates != nil {
		return "y Confirm  d Duplicates  Esc"
	}
	if m.width < narrow {
		return "y Confirm  Esc Cancel  ↑↓ Scroll"
	}
	return "y  Confirm    Esc  Cancel    ↑↓  Scroll"
}

func (m *Model) footer() string {
	if footer := m.pageFooter(); footer != "" {
		return footer
	}
	switch m.page {
	case share:
		return m.shareFooter()
	case unavailable:
		if m.cancel != nil {
			return ""
		}
		return "Enter  Retry    Esc  Quit"
	case entry:
		return "Enter  Continue    Esc  Cancel"
	case edit:
		return "Ctrl+S  Review    Esc  Cancel"
	case confirm:
		return m.confirmFooter()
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
		if m.expanded {
			return "a Add  e Edit  d Del  v Suggest  s Share  g Group  / Filter  Enter View"
		}
		return "a Add  e Edit  d Del  v Suggest  s Share  g Expand  / Filter  Enter View"
	case scan, library:
		return "Space Select   r Review   / Filter   Enter View   Esc Back"
	case settings:
		return "Enter Edit   p Defaults   o Obsidian   r Reset   Esc Back"
	case vaultPage:
		if m.vault.changes != nil {
			return "l Local  v Vault  b Both  m Move  u Unselect  Esc Defer"
		}
		if m.vault.reviewed && len(m.vault.plan.Files) == 0 {
			return "p Scope  r Review  Esc Back"
		}
		if len(m.vault.plan.Files) == 0 {
			return "Enter Open    Esc Back"
		}
		return "Space Pick  a All  p Project  g Agents  r Review  Enter View  Esc Back"
	case home:
		return "Enter Open  g Sync setup  / Search  i Import  r Refresh  x Review  ? Help"
	default:
		return "↑↓  Move    Enter  Select    Esc  Back"
	}
}

func (m *Model) title() string {
	if m.page == unavailable && m.cancel != nil {
		return "Opening Cairn"
	}
	switch m.page {
	case moduleRecipients:
		return moduleRecipients + " · " + m.modules.available[m.modules.pos]
	case filterPicker:
		return m.selection.groups()[m.selection.group].label + " · " + m.selection.provider
	case customise:
		return customise + " · " + m.selection.provider
	case home:
		if m.pending.Count > 0 {
			return home + " · v " + countLabel(m.pending.Count, "suggestion")
		}
	case switchAgent:
		return m.switchTitle()
	case replaceRule:
		if len(m.rules.Items[m.sharePos].Targets) > 0 {
			return "Choose a saved suggestion"
		}
	case share:
		return "Save a portable memory"
	case choose:
		if m.source == firstRun {
			return firstRun
		}
	case confirm, inspect, entry, edit:
		return m.prompt
	case scan:
		return m.scanTitle()
	case library, notes:
		return m.libraryTitle()
	}
	return m.page
}

func (m *Model) pageStatus() string {
	if status := cmp.Or(m.status, m.conflictStatus()); status != "" {
		return status
	}
	switch m.page {
	case preferences:
		if group := m.foundRule(); group != nil {
			if len(group.sources) > 1 {
				return fmt.Sprintf(
					"Unsaved · %s · Source %d/%d",
					group.selected().Proposal().Source,
					group.index+1,
					len(group.sources),
				)
			}
			return "Found in project memories · Unsaved"
		}
	case switchAgent:
		if m.switcher.levels != nil {
			return m.setupStatus()
		}
		return m.switcher.previewStatus()
	case providers:
		return m.providerStatus()
	case scan:
		return fmt.Sprintf("%d selected · %d hidden", len(m.selected), m.hiddenSelections())
	case vaultPage:
		return m.vaultStatus()
	case recipients, defaultAgents:
		return m.recipientStatus()
	case personalDefaults:
		return "Editing or removing a default affects all projects"
	case settings:
		return "Portable → settings.toml    Local → profile.toml"
	case home:
		return "Storage  ·  " + m.prefs.Config.Driver
	case choose:
		return m.choiceStatus()
	}
	return ""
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
	if (m.page == switchAgent || m.page == confirm && m.prompt == reviewSetup) && m.width < narrow {
		header = p.accent.Render("Project") + " · " + clean(m.scopeName())
		if n := len(m.switcher.projects); n > 1 {
			header = p.accent.Render(fmt.Sprintf("p %d/%d", m.switcher.index+1, n)) + " · " + clean(m.scopeName())
		}
	}
	var body []string
	progress := ""
	switch m.page {
	case inspect, review, confirm, groupPreview:
		body = m.detailLines()
		start := min(m.offset, max(0, len(body)-m.bodyHeight()))
		if m.page == confirm && len(body) > m.bodyHeight() {
			progress = fmt.Sprintf("Lines %d–%d of %d · PgUp/PgDn", start+1, start+m.bodyHeight(), len(body))
		}
		body = body[start:]
	default:
		body = strings.Split(m.body(p), "\n")
	}
	status := m.pageStatus()
	lines := []string{header, rule, p.accent.Render(clean(m.title())), p.quiet.Render(progress)}
	for i := range m.bodyHeight() {
		line := ""
		if i < len(body) {
			line = body[i]
		}
		lines = append(lines, line)
	}
	m.decorate(&screen, lines, p)
	footer := m.footer()
	if m.cancel != nil && m.weather.visible {
		status, footer = m.weatherLines(p)
	} else {
		status = p.alert.Render(clean(m.importStatus(status)))
	}
	lines = append(lines, "", status, rule, footer)
	for i, line := range lines {
		lines[i] = "  " + ansi.Truncate(line, width, "…")
	}
	screen.SetContent(strings.Join(lines, "\n"))
	return screen
}

func (m *Model) choiceStatus() string {
	switch {
	case len(m.choices) == 0:
		return "No providers · Library only"
	case m.source == firstRun:
		if m.width < compactPickerWidth {
			return "c Filters  p Private  Esc Quit"
		}
		return "All projects by default · g Sync setup on Overview"
	default:
		return "Order  ·  " + strings.Join(m.choices, ", ")
	}
}

func (m *Model) providerRows() []row {
	var rows []row
	list := m.prefs.Enabled()
	if m.page == share {
		list = nil
		if m.shareVault.CanPublish(m.shareNote) {
			list = append([]string{vaultPage}, list...)
		}
		list = append([]string{portable}, list...)
	}
	if m.page == choose || m.page == destinations {
		list = config.Providers()
	}
	for i, name := range list {
		label := name
		if m.page == choose || m.page == destinations {
			label = mark(slices.Contains(m.choices, name)) + name
		}
		hint := map[string]string{kiroName: "v3", "antigravity": "CLI", "cursor": "Project · preview only"}[name]
		if m.page == choose && m.source == firstRun {
			hint = m.sources[i].Status + " · " + syncDirection(name)
			if label := m.selectionLabel(name); label != "" && slices.Contains(m.choices, name) {
				hint = label + " · " + syncDirection(name)
			}
		}
		if m.page == share || m.page == guidance {
			hint = shareHint(name)
		}
		rows = append(rows, row{label: label, hint: hint, index: i})
	}
	return rows
}

func (m *Model) emptyList() string {
	if m.query != "" {
		return "No matches. Press / to change the filter."
	}
	if m.page == portablePreferences {
		return "No portable copies here.\nPress Esc, then b on a saved\nproject preference."
	}
	if m.page == personalDefaults {
		return "No personal defaults yet.\nPress a to add one. Choose agents\nseparately for each project."
	}
	if m.page == preferences {
		return "No preferences yet.\nPress o for portable copies or\np for personal defaults."
	}
	if m.page == notes {
		if m.noteProvider != "" {
			return "No saved notes here. Press i for Providers."
		}
		return "No notes yet. Press a to add or i to import.\n\n" + strings.Join(m.overview, "\n")
	}
	if m.page == library {
		return "Library empty. Scan a provider."
	}
	return "No items · f Choose a .md file"
}

func (m *Model) smallFooter() string {
	switch m.page {
	case personalDefaults:
		return "a Add  r Use  x Change  f Off  ?"
	case notes:
		return "a Add  e Edit  v Suggest  s Share"
	case home:
		return "g Sync  / Search  w Switch  ?"
	case adopt:
		return "s Skills only  r Review  Esc"
	case scan:
		if m.sourceNote.path != "" {
			return "Space  /  s  r Review  Esc Back"
		}
		return "Space Pick  r Review  / Filter"
	case library:
		return "Space Pick  r Review  / Filter"
	case choose:
		if m.source == firstRun {
			if len(m.choices) == 0 {
				return "Space Pick  Enter Start  Esc Quit"
			}
			if m.width < compactPickerWidth {
				return "Space  c Filter  Enter Review"
			}
			return "Space Pick  c Customise  Enter Review  p Private  Esc"
		}
		return "Space Toggle  Ctrl+S Review"
	case settings:
		return "p Defaults  o Obsidian  Enter"
	case vaultPage:
		if m.vault.changes != nil {
			return "l Local  v Vault  b Both  m Move  u Unselect  Esc Defer"
		}
		if m.vault.reviewed {
			return "Space Pick  p Scope  g Agents  r Review"
		}
		return "Enter Open  Esc Back"
	}
	return ""
}

func (m *Model) rowLabel(r row) string {
	if m.width < narrow {
		if m.page == home && r.label == providerSync && len(m.receivers) > 0 {
			return "g  Sync → " + strings.Join(m.receivers, ", ")
		}
		if m.page == home && r.label == providerSync {
			return "g  " + providerSync
		}
		if m.page == home && r.label == advanced && m.reviewHint != "" {
			return "Review · " + m.reviewHint
		}
		if m.page == share || m.page == guidance {
			return clean(r.label + " · " + r.hint)
		}
	}
	return clean(r.label)
}

func (m *Model) rowHint(value, label string, width int) string {
	hint := clean(value)
	if m.page == notes && m.width >= wideMemories {
		return ansi.Truncate(hint, width*2/3, "…")
	}
	if m.page == notes || m.page == scan || m.page == filterPicker || m.page == customise || m.page == cataloguePage {
		return ansi.Truncate(hint, width/2, "…")
	}
	if m.hasRoom() || m.page == providerSync || m.page == choose {
		return ansi.Truncate(hint, max(1, width-lipgloss.Width(label)-3), "…")
	}
	return hint
}

func (m *Model) settingsRows() []row {
	var rows []row
	for i, f := range m.prefs.Fields() {
		value := cmp.Or(f.Value, "Default")
		rows = append(rows, row{label: f.Key + "   " + value, hint: f.Scope + " · " + f.Source, index: i})
	}
	return rows
}

func (m *Model) preferenceFooter() string {
	if group := m.foundRule(); group != nil {
		if m.width < narrow {
			if len(group.sources) > 1 {
				return "Enter View g Source d Hide o p ?"
			}
			return "Enter View d Hide o Open p Def ?"
		}
		if len(group.sources) > 1 {
			return "Enter Preview  g Source  d Hide  o Portable  p Defaults"
		}
		return "Enter Preview  d Hide  o Portable  p Defaults  Esc Back"
	}
	if len(m.rules.Items) == 0 {
		return "o Portable  p Defaults  Esc Back"
	}
	if m.width < narrow {
		return "r Agents  x Replace  b Export  ?"
	}
	return "r Agents  b Export  o Portable  p Defaults  x Replace  e Edit  d Del  ?"
}

func (m *Model) overviewRows() []row {
	if m.page == advanced {
		return []row{
			{label: "Project", hint: "p  Set a scope for new notes"},
			{label: settings, hint: "s  Import sources and storage"},
			{label: adopt, hint: "a  Review skills and files"},
			{label: managed, hint: "m  Update agent files"},
			{label: switchAgent, hint: "w  Project access and handoffs"},
			{label: preferences, hint: "v  Find rules in memories"},
		}
	}
	review := cmp.Or(m.reviewHint, "Settings, projects and skills")
	if m.project != "" && m.reviewHint == "" {
		review = "v  Find rules in memories"
	}
	return []row{
		{label: notes, hint: "/  Search all memories"},
		{label: library, hint: "Browse portable files"},
		{label: providers, hint: "i  Import notes, rules and skills"},
		{label: providerSync, hint: m.syncHint()},
		{label: modulesPage, hint: "u  Manage shared collections"},
		{label: automationScreen, hint: "b  Export, Git and scheduling"},
		{label: advanced, hint: review},
	}
}
