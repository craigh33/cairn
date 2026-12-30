package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/cli"
)

type location struct {
	notes       memoryList
	page, query string
	pos         int
	selected    map[string]bool
}

func (m *Model) rememberPage(next string) {
	if next == home {
		m.history = nil
		return
	}
	from := m.page
	if from == confirm {
		from = m.askFrom
	}
	if from == entry {
		from = m.back
	}
	if from == next {
		return
	}
	switch from {
	case settings:
		if next != choose {
			return
		}
		fallthrough
	case home,
		advanced,
		teamPage, teamItems, teamReview,
		threadsPage, threadMessages, threadActions, threadContinue,
		agentsPage,
		agentPage,
		agentItems,
		comparePage,
		compareItems,
		healthPage,
		healthItems,
		healthReview,
		modulesPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		moduleOptions,
		cataloguePage, pinnedSourcesPage,
		pendingPage, excludedPage,
		projectConnections,
		projectRecognition,
		handoffPage, handoffDraft,
		memoryHistory,
		notes,
		providers:
		if next == customise || next == filterPicker || next == scan && from == providers || next == importGroups {
			return
		}
		to := location{page: from, pos: m.pos, query: m.query, selected: m.selected}
		if from == notes {
			to.notes = m.memoryList
		}
		m.history = append(m.history, to)
	}
}

func (m *Model) returnPage() {
	if len(m.history) == 0 {
		m.goTo(home)
		return
	}
	last := len(m.history) - 1
	to := m.history[last]
	m.history[last] = location{}
	m.history = m.history[:last]
	if to.page == notes {
		m.memoryList = to.notes
	}
	if to.page == home {
		m.goTo(home)
	} else {
		m.page = to.page
		m.offset, m.status, m.detail = 0, "", ""
		m.plan.Release()
		m.plan = cli.Review{}
	}
	m.selected, m.query = to.selected, to.query
	m.pos = max(0, min(to.pos, len(m.rows())-1))
}

func (m *Model) localModule() cli.ModuleInfo {
	if len(m.modules.items) > 0 {
		return m.modules.items[0]
	}
	return cli.ModuleInfo{Key: cli.LocalModule, Writable: true, Status: moduleOffline}
}

func (m *Model) toolsRows() []row {
	return []row{
		{
			label: automationScreen,
			hint:  "Export, Git backup, two-way sync and schedules",
			open:  func() tea.Cmd { m.goTo(automationScreen); return nil },
		},
		{label: "Project", hint: "Set scope for new memories", open: m.scope},
		{label: switchAgent, hint: "Project access and startup", open: m.chooseAgent},
		{label: preferences, hint: "Review project rules", open: m.openPreferences},
		{label: handoffPage, hint: "Wrap up or resume work", open: m.openHandoff},
		{
			label: "Import sources & storage",
			hint:  "Preferences on this machine",
			open:  func() tea.Cmd { m.goTo(settings); return nil },
		},
		{label: "Library location", hint: "Change local directory", open: m.setupRoot},
		{label: "Portable files", hint: "Browse this scope", open: m.inventory},
		{label: adopt, hint: "Review existing skills and files", open: m.discoverConfig},
		{label: managed, hint: "Update agent files", open: m.managedFiles},
		{label: "Memory conflicts", hint: "Resolve pending changes", open: m.openConflicts},
		{label: teamPage, hint: "Offer or review project guidance", open: func() tea.Cmd {
			m.goTo(teamPage)
			return nil
		}},
	}
}

func (m *Model) overviewRows() []row {
	switch m.page {
	case welcome:
		return m.welcomeRows()
	case teamPage, teamItems, teamReview:
		return m.teamRows()
	case healthPage, healthItems, healthReview:
		return m.healthRows()
	case advanced:
		return m.toolsRows()
	case projectConnections:
		return m.repairRows()
	case projectRecognition:
		return m.projectRows()
	case handoffPage, handoffDraft:
		return m.handoffRows()
	}
	items := m.modules.items
	if len(items) == 0 {
		items = []cli.ModuleInfo{m.localModule()}
	}
	var rows []row
	total, offline := 0, items[0].Status == moduleOffline
	for _, item := range items {
		alias, label, _ := strings.Cut(item.Key, "/")
		hint := memoryCount(item.ActiveMemories()) + " · " + countLabel(item.SkillCount, "skill")
		switch {
		case item.Writable:
			label = "Local"
			hint = m.localHint(item, offline, hint)
		case offline:
			hint = alias + " · " + item.Status + " · Offline"
		case item.Status != "enabled":
			hint = alias + " · " + item.Status + " · " + hint
		default:
			hint = alias + " · " + hint
		}
		if item.Status != moduleDisabled {
			total += item.ActiveMemories()
		}
		rows = append(rows, row{label: label, hint: hint, open: func() tea.Cmd { m.openModule(item); return nil }})
	}
	rows[0].section = "Modules"
	count := memoryCount(total) + " · All projects"
	if offline {
		count = allProjects
	}
	rows = append(
		rows,
		row{label: "Add source", hint: "Git repository or folder", open: m.addSource},
		row{
			section: "Across modules",
			label:   "Search all sources",
			hint:    count,
			open:    func() tea.Cmd { return m.searchNotes("") },
		},
		row{label: "Agents", hint: m.syncHint(), open: m.openAgents},
		row{label: "Sync now", hint: "Auto-sync on open", open: m.Init},
		row{
			label: settings,
			hint:  "Backup, automation and projects",
			open:  func() tea.Cmd { m.goTo(advanced); return nil },
		},
	)
	repair := m.repair.Attention()
	attention := m.attentionRows(repair)
	if repair != "" || len(m.issues) > 0 {
		rows = append(attention, rows...)
	} else {
		rows = append(rows, attention...)
	}
	rows = append(rows, row{
		section: "Review",
		label:   healthPage,
		hint:    "Duplicates, conflicts and stale memories",
		open:    m.openHealth,
	})
	if m.repair.Project != "" {
		rows = append(rows, row{
			section: "This checkout",
			label:   projectRecognition,
			hint:    "Match this checkout to a project",
			open:    m.openProjectBinding,
		})
	}
	return rows
}

func (m *Model) localHint(item cli.ModuleInfo, offline bool, count string) string {
	const subtitle = "Your notes and skills"
	switch {
	case m.moduleProblem != "":
		return "Module data unavailable"
	case offline:
		return fmt.Sprintf("Database offline · %d in .cairn", item.Portable)
	case m.width < narrow:
		return subtitle
	case m.bodyWidth() < ansi.StringWidth("› Local   "+subtitle+" · "+count):
		return "Your library · " + count
	default:
		return subtitle + " · " + count
	}
}

func (m *Model) attentionRows(repair string) []row {
	var attention []row
	if len(m.issues) > 0 {
		attention = append(attention, row{
			label: countLabel(len(m.issues), "issue") + " · Enter to review",
			open: func() tea.Cmd {
				m.statusReview = &statusReview{title: "Sync issues", text: m.issueDetails()}
				return nil
			},
		})
	}
	if repair != "" {
		attention = append(attention, row{label: projectConnections, hint: repair, open: m.openProjectRepair})
	}
	if m.handoffReminder {
		attention = append(attention, row{label: handoffPage, hint: "Review wrap-up reminder", open: m.openHandoff})
	}
	if m.claudeSkipped {
		attention = append(attention, row{
			label: "Claude Code · File scan",
			hint:  "Retry skipped files",
			open:  func() tea.Cmd { return m.scanProvider(claudeName) },
		})
	}
	if m.reviewHint != "" {
		attention = append(attention, row{
			label: "Review configuration",
			hint:  strings.TrimPrefix(m.reviewHint, "a  "),
			open:  m.discoverConfig,
		})
	}
	if m.moduleProblem != "" {
		attention = append(attention, row{
			label: "Module error",
			hint:  "Open for details",
			open:  func() tea.Cmd { m.show("Module error", m.moduleProblem); return nil },
		})
	}
	if len(attention) > 0 {
		attention[0].section = "Needs attention"
	}
	return attention
}

func (m *Model) leaveMemories() tea.Cmd {
	m.memoryList = memoryList{}
	m.returnPage()
	if m.page == healthReview {
		return m.openHealth()
	}
	return nil
}

func memoryCount(n int) string {
	if n == 1 {
		return "1 memory"
	}
	return fmt.Sprintf("%d memories", n)
}

func (m *Model) openPage() tea.Cmd {
	rows := m.rows()
	if m.pos >= 0 && m.pos < len(rows) && rows[m.pos].open != nil {
		return rows[m.pos].open()
	}
	return nil
}

func (m *Model) confirmChoices() []string {
	if m.prompt == discardDraft {
		return []string{"Keep editing", "Discard"}
	}
	labels := []string{"Cancel", "Apply"}
	if m.prompt == copyThread {
		labels[1] = "Copy"
	}
	if m.prompt == scanPrompt {
		labels[1] = "Scan"
	}
	if m.privateSetup != nil {
		labels = append(labels, "Private")
	}
	return labels
}

func (m *Model) confirmKey(key string) tea.Cmd {
	switch key {
	case keyLeft:
		m.confirmPos = max(0, m.confirmPos-1)
	case keyRight:
		m.confirmPos = min(len(m.confirmChoices())-1, m.confirmPos+1)
	case keyEnter:
		switch m.confirmPos {
		case 1:
			return m.accept()
		case 2:
			return m.privateSetup()
		default:
			m.cancelPrompt()
		}
	case "y":
		if m.prompt != discardDraft {
			return m.accept()
		}
	}
	return nil
}
