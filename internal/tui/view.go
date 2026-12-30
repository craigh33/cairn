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

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

const helpText = `↑ ↓ or j k   Move
Enter        Open the selected row
Space        Check or uncheck
Esc          Back or cancel
/            Search or filter
?            Help for this page
q            Quit

Modules
Local holds your own memories, skills and configuration. Only memories marked as copied are in your dotfiles. An external source can supply several modules.

Across modules
Search all sources includes personal and project notes. Agents shows access, exclusions and origin. Sync now refreshes approved sources. Import files scans configuration separately.

Optional shortcuts on Overview
/ Search memories   i Import files
g Manage sharing    r Sync now
x Resolve conflicts b Backup and automation

When editing, use Ctrl+S to review. Select Apply on the confirmation screen to save.`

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
	label, hint, section string
	open                 func() tea.Cmd
	index, copies        int
}

func (m *Model) rows() []row {
	switch m.page {
	case filterPicker:
		return m.filterRows()
	case customise:
		return m.selection.rows()
	case agentsPage, agentPage, agentItems, comparePage, comparePick, compareItems:
		return m.agentRows()
	case modulesPage,
		threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat,
		cataloguePage, pinnedSourcesPage,
		moduleRecipients,
		pendingPage, excludedPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		moduleOptions:
		return m.moduleRows()
	case welcome, home,
		advanced,
		projectConnections,
		projectRecognition,
		handoffPage,
		handoffDraft,
		healthPage,
		healthItems,
		healthReview,
		teamPage,
		teamItems,
		teamReview:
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
	case notes, memoryActions, memoryHistory, revisionOptions, expiryPage:
		return m.memoryRows()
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
		hint := agentName(item.Source.Tool) + " " + item.Activation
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
	page := m.page
	switch m.page {
	case confirm:
		page = m.askFrom
	case inspect, entry:
		page = m.back
	case edit:
		if m.back == threadContinue {
			page = m.back
		}
	}
	switch page {
	case projectRecognition:
		return currentCheckout
	case threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat:
		return m.discussions.project
	case compareItems, healthReview:
		return allProjects
	case projectConnections:
		return m.repair.Project
	case handoffPage, handoffDraft:
		return m.handoff.Project
	}
	if m.page == inspect && m.prompt == currentCheckout {
		return m.switcher.setup.Project
	}
	if m.page == personalDefaults || m.page == defaultAgents {
		return cmp.Or(m.defaults.Project, "Personal")
	}
	if len(m.switcher.projects) > 0 {
		return m.switcher.projects[m.switcher.index]
	}
	return cmp.Or(m.project, "Personal")
}

func (m *Model) contentWidth() int { return max(1, m.width-horizontalPadding) }

func (m *Model) detailLines() []string {
	if m.readingMemory() {
		return m.readMemoryLines()
	}
	parts := strings.Split(m.detail, "\n")
	for i, line := range parts {
		parts[i] = clean(line)
	}
	body := strings.Join(parts, "\n")
	if m.page == confirm && m.prompt == reviewSetup && (m.width < narrow || m.bodyHeight() < 10) {
		body = m.setupWarning() + body
	}
	summaries := []string{
		privateReview,
		confirmReplacement,
		reviewSetup,
		autoSync,
		changeSync,
		stopSync,
		localSync,
		connectModules,
	}
	prose := slices.Contains(summaries, m.prompt) || strings.HasPrefix(m.prompt, filterReview)
	if m.illustrated() || (m.page == confirm && prose) {
		body = ansi.Wrap(body, m.bodyWidth(), "")
	}
	return strings.Split(ansi.Hardwrap(body, m.bodyWidth(), true), "\n")
}

func (m *Model) maxOffset() int { return max(0, len(m.detailLines())-m.bodyHeight()) }

func (m *Model) bodyHeight() int { return max(1, m.height-chromeHeight) }

func (m *Model) rowsPerPage() int {
	if m.page == notes && !m.compactNotes || m.page == threadMessages && m.width < narrow {
		return max(1, m.bodyHeight()/2)
	}
	return m.bodyHeight()
}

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
	count := m.rowsPerPage()
	lines := m.listLines(rows, count, width, p)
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
			"Start a new session to receive current and future notes.",
			"To stop sharing, clear all agents and review with Enter.",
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
			"All projects · Current and future notes",
			"p Review private import · No agent receives notes",
		)
	}
	return strings.Join(lines, "\n")
}

func sectionSpacing(rows []row, count int) (bool, bool) {
	if len(rows) >= count {
		return false, false
	}
	headers, gaps := 0, 0
	for i, r := range rows {
		if r.section != "" {
			headers++
			if i > 0 {
				gaps++
			}
		}
	}
	return count >= len(rows)+headers, count >= len(rows)+headers+gaps
}

func (m *Model) listLines(rows []row, count, width int, p palette) []string {
	grouped, spaced := sectionSpacing(rows, count)
	start := max(0, m.pos-count+1)
	if m.page == notes && m.outside.ID != "" && m.pos >= m.filteredMemories().matches {
		// Keep View note and Clear filter together on the last page.
		start = max(0, len(rows)-count)
	}
	lines := make([]string, 0, count)
	for i := start; i < min(len(rows), start+count); i++ {
		r := rows[i]
		if grouped && r.section != "" {
			if spaced && i > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, p.accent.Render(strings.ToUpper(r.section)))
		}
		var meta string
		switch {
		case m.page == notes && r.open == nil:
			r, meta = m.memoryRow(r)
		case m.page == threadMessages:
			meta, r.hint = r.hint, ""
		}
		lines = append(lines, m.listLine(r, i == m.pos, width, p))
		if meta != "" || m.page == notes && !m.compactNotes {
			lines = append(lines, p.quiet.Render(ansi.Truncate("  "+clean(meta), width, "…")))
		}
	}

	return lines
}

func (m *Model) listLine(r row, selected bool, width int, p palette) string {
	label := m.rowLabel(r)
	if selected {
		label = "› " + label
	} else {
		label = "  " + label
	}
	if m.width < narrow && r.hint != "" {
		switch m.page {
		case home,
			advanced,
			agentsPage,
			agentPage,
			agentItems,
			comparePage,
			comparePick,
			compareItems,
			healthPage, healthItems, healthReview,
			teamPage, teamItems, teamReview,
			threadsPage, threadImportPage, threadContinue, threadAgent, threadFormat,
			modulesPage,
			cataloguePage, pinnedSourcesPage,
			moduleRecipients,
			pendingPage, excludedPage,
			moduleUpdates,
			moduleSharing,
			moduleSkills,
			moduleRules,
			moduleOptions,
			projectRecognition,
			handoffPage, handoffDraft,
			customise,
			providerSync,
			choose:
			label += "  " + clean(r.hint)
		}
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
	case inspect:
		if m.prompt == memoryDetails && m.back == notes || m.prompt == turnDetails && m.back == threadMessages {
			return "Enter Actions  ↑↓ Scroll  Esc"
		}
		return "↑↓  Scroll    Esc  Back"
	case notes:
		return m.memoryFooter()
	case filterPicker:
		return "Space Pick  Enter Done  Esc Back"
	case customise:
		return "Enter Choose or toggle  e Type IDs  Esc Back"
	case automationScreen:
		return "↑↓ Move  Enter Choose  Esc Back"
	case projectConnections:
		return "↑↓ Move  Enter Open  Esc Later"
	case projectRecognition, handoffPage, handoffDraft:
		return "↑↓ Move  Enter Review  Esc Back"
	case switchAgent:
		return m.switchFooter()
	case personalDefaults:
		return "a Add  r Use here  x Override  f Off here  e Edit  d Remove  Enter View"
	case recipients, defaultAgents:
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
		return "Space Pick  Enter Review  Esc Back"
	case adopt:
		return "Space Pick  s Skills only  r Review  n Details  Enter View  Esc Skip"
	}
	if m.page == choose && m.source == firstRun {
		footer := "Enter Review  Space Pick"
		if m.pos < len(config.Providers()) {
			footer += "  c Customise"
		}
		return footer + "  p Import privately  Esc Back"
	}

	if m.page == providers {
		return m.providerFooter()
	}
	return ""
}

func (m *Model) pageFooter() string {
	switch m.page {
	case inspect:
		if m.back == compareItems && m.prompt == compareDetail {
			action := map[string]string{
				cli.ActionAccess: "Review access", cli.ActionFilters: "Review filters",
				cli.ActionManaged: managed, cli.ActionModule: "Open module",
			}[m.agents.difference.Action]
			if action != "" {
				return "Enter " + action + "  ↑↓ Scroll  Esc"
			}
		}
	case comparePage,
		comparePick,
		compareItems,
		healthPage,
		healthItems,
		healthReview,
		expiryPage,
		threadActions,
		threadImportPage, threadContinue, threadAgent, threadFormat,
		teamPage,
		teamItems,
		teamReview:
		return "↑↓ Move  Enter Open  Esc Back"
	case agentsPage, agentPage, agentItems:
		return m.agentFooter()
	case modulesPage,
		threadsPage, threadMessages,
		cataloguePage, pinnedSourcesPage,
		moduleRecipients,
		pendingPage, excludedPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		moduleOptions:
		return m.moduleFooter()
	}
	if m.page == providerSync {
		if m.width < narrow {
			return "Space Pick  Enter Review  x Clear  c Filter  l Local  Esc"
		}
		return "Space Pick  c Customise  l Dotfiles only  x Clear  Enter Review  Esc"
	}
	if m.page == preferences {
		return m.preferenceFooter()
	}
	if footer := m.importFooter(); footer != "" {
		return footer
	}
	if m.width < narrow {
		if short := m.smallFooter(); short != "" {
			return short
		}
	}
	return m.contextFooter()
}

func (m *Model) confirmFooter() string {
	if m.width < narrow {
		return "←→ Pick  Enter   Esc   ↑↓ Scroll"
	}
	footer := "←→ Choose   Enter Select   Esc Back   ↑↓ Scroll"
	if m.toggleDuplicates != nil {
		footer += "   d Duplicates"
	}
	return footer
}

func (m *Model) footer() string {
	if m.page == automationScreen && m.automationState.publish {
		return "Space Pick  Enter Next  Esc Back  x Clear"
	}
	if m.page == teamItems && len(m.team.folders) == 0 && m.pos < len(m.team.items) {
		return "Space Pick  Enter Toggle  Esc"
	}
	if footer := m.pageFooter(); footer != "" {
		return footer
	}
	switch m.page {
	case welcome:
		return "Enter Choose  p Import privately  g Review sharing  Esc Quit"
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
		return "Space Pick  Enter Review  Esc Back"
	case review:
		if m.plan.PreviewOnly {
			return "Preview only    Esc  Back    ↑↓  Scroll"
		}
		if m.fileCount == 0 {
			return "Esc  Back"
		}
		return "Enter  Review write    Esc  Back    ↑↓  Scroll"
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
		return "↑↓ Move  Enter Open  / Search  g Sharing  ? Help  q Quit"
	default:
		return "↑↓  Move    Enter  Select    Esc  Back"
	}
}

func (m *Model) title() string {
	if m.page == unavailable && m.cancel != nil {
		return "Opening Cairn"
	}
	switch m.page {
	case threadMessages:
		return m.discussions.current.Title
	case memoryHistory:
		if m.revisions.Gap {
			return "History · Some revisions unavailable"
		}
	case revisionOptions:
		return m.revisions.Revisions[m.revisionIndex].Summary()
	case agentsPage, agentPage, agentItems, comparePage, compareItems, comparePick:
		return m.agentTitle()
	case healthPage:
		return healthPage + " · " + m.prefs.Config.Driver
	case healthItems:
		return m.health.category + " · " + healthPage
	case handoffPage, handoffDraft:
		return m.page + " · " + cmp.Or(m.handoff.Branch, "Branch unavailable")
	case modulesPage,
		cataloguePage, pinnedSourcesPage,
		moduleRecipients,
		pendingPage, excludedPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		moduleOptions:
		return m.moduleTitle()
	case filterPicker:
		return m.selection.groups()[m.selection.group].label + " · " + agentName(m.selection.provider)
	case customise:
		return customise + " · " + agentName(m.selection.provider)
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
	case providerSync:
		return providerSync + " · " + countLabel(len(m.choices), "recipient")
	case choose:
		if m.source == firstRun {
			return firstRun + " · " + countLabel(len(m.choices), "recipient")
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
	if status := cmp.Or(m.status, m.conflictStatus(), m.healthStatus()); status != "" {
		return status
	}
	switch m.page {
	case agentsPage, agentPage:
		return "Sent counts current revisions returned by the startup hook"
	case threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat:
		return m.threadStatus()
	case comparePage, compareItems:
		c := m.agents.comparison
		switch {
		case c.Offline:
			return "Offline copy · Skills may be unverified"
		case c.SkillsUnavailable:
			return "Some skill installations are unverified"
		case c.FromStatus != cli.AgentConnected:
			return agentName(c.From) + " · " + c.FromStatus
		case c.ToStatus != cli.AgentConnected:
			return agentName(c.To) + " · " + c.ToStatus
		default:
			return "Shared means available to both · Open an item for delivery details"
		}
	case preferences:
		if group := m.foundRule(); group != nil {
			if len(group.sources) > 1 {
				return fmt.Sprintf(
					"Unsaved · %s · Source %d/%d",
					agentName(group.selected().Proposal().Source),
					group.index+1,
					len(group.sources),
				)
			}
			return "Found in project memories · Unsaved"
		}
	case projectRecognition, projectConnections:
		return m.projectStatus()
	case handoffPage, handoffDraft:
		return m.handoffStatus()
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
	case welcome, providerSync, choose:
		return m.choiceStatus()
	}
	return ""
}

const allProjects = "All projects"

func (m *Model) header(p palette) string {
	scope := m.scopeName()
	if m.automationState.publish {
		scope = allProjects
	}
	switch m.page {
	case projectRecognition:
		scope = m.binding.Project
	case welcome, home, agentsPage, agentPage, agentItems, comparePage, comparePick, compareItems,
		healthPage, healthItems, healthReview,
		modulesPage, moduleSkills, moduleRules, excludedPage, providerSync:
		scope = allProjects
	case choose, confirm:
		if m.page == choose && m.source == firstRun || m.page == confirm &&
			(m.askFrom == welcome || m.askFrom == providerSync || m.askFrom == choose && m.source == firstRun) {
			scope = allProjects
		}
	case notes:
		if m.noteProvider == "" {
			scope = allProjects
		}
	}
	header := p.accent.Render("◆ CAIRN") + "  " + p.quiet.Render(m.version) + "   /   " + clean(scope)
	if (m.page == switchAgent || m.page == confirm && m.prompt == reviewSetup) && m.width < narrow {
		header = p.accent.Render("Project") + " · " + clean(m.scopeName())
		if n := len(m.switcher.projects); n > 1 {
			header = p.accent.Render(fmt.Sprintf("p %d/%d", m.switcher.index+1, n)) + " · " + clean(m.scopeName())
		}
	}
	return header
}

func (m *Model) screenHeading(p palette, rule, progress string) []string {
	header, title := m.header(p), m.title()
	if m.memoryContext() {
		scope, sharing := m.memoryHeading()
		header, rule = p.accent.Render(clean(scope)), p.quiet.Render(clean(sharing))
		if m.readingMemory() {
			line, _, _ := strings.Cut(strings.TrimSpace(memoryTitle(m.currentNote)), "\n")
			title += " · " + line
		}
	}
	return []string{header, rule, p.accent.Render(clean(title)), p.quiet.Render(progress)}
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
	var body []string
	progress := ""
	switch m.page {
	case inspect, review, confirm, groupPreview:
		body = m.detailLines()
		start := min(m.offset, max(0, len(body)-m.bodyHeight()))
		if (m.page == confirm || m.page == inspect) && len(body) > m.bodyHeight() {
			progress = m.readerProgress(start, len(body))
		}
		body = body[start:]
	default:
		body = strings.Split(m.body(p), "\n")
		switch m.page {
		case notes:
			progress = m.memoryProgress()
		case home,
			advanced,
			agentsPage,
			agentPage,
			comparePage,
			comparePick,
			compareItems,
			healthPage, healthItems, healthReview,
			teamPage, teamItems, teamReview,
			moduleOptions,
			threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat,
			modulesPage,
			excludedPage,
			moduleUpdates,
			moduleSharing,
			projectConnections,
			projectRecognition,
			handoffPage, handoffDraft,
			cataloguePage, pinnedSourcesPage,
			providers, providerSync, choose:
			if n := len(m.rows()); n > m.rowsPerPage() {
				progress = m.listPosition(n)
			}
		}
	}
	status := m.pageStatus()
	lines := m.screenHeading(p, rule, progress)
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
	lines = append(lines, m.choiceLine(p), status, rule, footer)
	for i, line := range lines {
		lines[i] = "  " + ansi.Truncate(line, width, "…")
	}
	screen.SetContent(strings.Join(lines, "\n"))
	return screen
}

func (m *Model) choiceLine(p palette) string {
	if m.page == notes {
		return p.quiet.Render(clean(m.memoryPreview()))
	}
	if m.page == providerSync || m.page == choose && m.source == firstRun {
		return p.accent.Render(topicSummary(m.importTopics))
	}
	if m.page == confirm {
		labels := m.confirmChoices()
		labels[m.confirmPos] = p.focus.Render("› " + labels[m.confirmPos])
		return strings.Join(labels, "   ")
	}
	return ""
}

func (m *Model) listPosition(total int) string {
	if m.page == providerSync || m.page == choose && m.source == firstRun {
		count := m.rowsPerPage()
		start := max(0, m.pos-count+1)
		var hidden []string
		for i, tool := range config.Providers() {
			if (i < start || i >= start+count) && slices.Contains(m.choices, tool) {
				hidden = append(hidden, tool)
			}
		}
		if len(hidden) > 0 {
			return fmt.Sprintf("%d/%d · Also to %s", m.pos+1, total, agentNames(hidden))
		}
	}
	return fmt.Sprintf("%d of %d · ↑↓ Scroll", m.pos+1, total)
}

func (m *Model) choiceStatus() string {
	if m.page == welcome {
		if m.width < narrow {
			return m.welcomeRows()[m.pos].hint
		}
		return "Use ↑↓ to choose how to start"
	}
	if m.page == providerSync || m.source == firstRun {
		if len(m.choices) == 0 {
			return "No agents receive notes"
		}
		return "Startup access · All projects"
	}
	if len(m.choices) == 0 {
		return "No providers · Library only"
	}
	return "Order  ·  " + agentNames(m.choices)
}

func (m *Model) providerRows() []row {
	if m.page == choose && m.source == firstRun {
		return m.syncRows()
	}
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
		label := agentName(name)
		if m.page == choose || m.page == destinations {
			label = mark(slices.Contains(m.choices, name)) + label
		}
		hint := map[string]string{kiroName: "v3", "antigravity": "CLI", cursorName: "Project · preview only"}[name]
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
		if m.archive {
			return "No archived memories"
		}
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
	case welcome:
		return "Enter Choose  Esc Quit"
	case customise:
		return "Enter Pick  e Type  Esc Back"
	case recipients, defaultAgents:
		return "Space Pick  Enter Review  Esc"
	case personalDefaults:
		return "a Add  r Use  x Change  f Off  ?"
	case notes:
		return m.memoryFooter()
	case home:
		return "Enter Open  g Sharing  / Search  ?"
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
			return m.contextFooter()
		}
		return "Space Pick  Enter Review  Esc"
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
		if m.page == share || m.page == guidance {
			return clean(r.label + " · " + r.hint)
		}
	}
	return clean(r.label)
}

func (m *Model) rowHint(value, label string, width int) string {
	hint := clean(value)
	if m.page == notes || m.page == scan || m.page == filterPicker || m.page == customise || m.page == cataloguePage {
		return ansi.Truncate(hint, width/2, "…")
	}
	if m.hasRoom() || m.page == providerSync || m.page == choose || m.page == home || m.page == advanced {
		return ansi.Truncate(hint, max(1, width-lipgloss.Width(label)-3), "…")
	}
	return ansi.Truncate(hint, width*2/3, "…")
}

func (m *Model) settingsRows() []row {
	var rows []row
	for i, f := range m.prefs.Fields() {
		value := cmp.Or(f.Value, "Default")
		if f.Key == config.ProjectKey && m.repair.BoundRepository != "" {
			rows = append(
				rows,
				row{label: "Default project   " + value, hint: "This checkout uses " + m.project, index: i},
			)
			continue
		}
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
