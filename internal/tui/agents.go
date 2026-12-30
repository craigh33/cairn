package tui

import (
	"context"
	"fmt"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

const (
	agentsPage    = "Agents"
	agentPage     = "Agent access"
	agentItems    = "Agent contents"
	agentSkills   = "Installed skills"
	agentExcluded = "Excluded memories"
	agentCommand  = "Optional Cairn command"
	agentContext  = "Startup context"
	cursorName    = "cursor"
	syncOff       = "Off"
)

type agentState struct {
	all        []cli.AgentInfo
	current    cli.AgentInfo
	title      string
	memories   []*cli.AgentMemory
	comparison cli.AgentComparison
	startup    cli.StartupPreview
	difference cli.ComparisonItem
	category   string
	pickFrom   bool
}

func agentName(tool string) string {
	switch tool {
	case claudeName, codexName, antigravityName:
		return switchLabel(tool)
	case kiroName:
		return "Kiro"
	case cursorName:
		return "Cursor"
	case manualSource:
		return "Markdown file"
	default:
		return tool
	}
}

func agentNames(tools []string) string {
	names := make([]string, len(tools))
	for i, tool := range tools {
		names[i] = agentName(tool)
	}
	return strings.Join(names, ", ")
}

func (m *Model) openAgents() tea.Cmd {
	open, tool := m.open, m.agents.current.Tool
	return m.run("Checking agent access", false, func(ctx context.Context) result {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return result{err: err}
		}
		agents, err := cli.AgentInventory(ctx, prefs, open)
		receivers, filters, enabled := cli.SyncSettings(prefs)
		return result{err: err, apply: func(ui *Model) {
			ui.prefs = prefs
			ui.receivers, ui.savedFilters, ui.syncEnabled = receivers, filters, enabled
			if ui.page != agentsPage && ui.page != agentPage {
				ui.goTo(agentsPage)
				ui.agents = agentState{all: agents}
				return
			}
			ui.agents.all = agents
			for _, item := range agents {
				if item.Tool == tool {
					ui.agents.current = item
				}
			}
			ui.pos = min(ui.pos, len(ui.agentRows())-1)
		}}
	})
}

func (m *Model) agentTitle() string {
	switch m.page {
	case comparePage, compareItems:
		c := m.agents.comparison
		title := agentName(c.From) + " → " + agentName(c.To)
		if m.page == compareItems {
			return m.agents.category + " · " + title
		}
		return title
	case comparePick:
		if m.agents.pickFrom {
			return "Choose first agent"
		}
		return "Choose second agent"
	}
	title := agentsPage + " · All modules and projects"
	if m.page == agentPage {
		a := m.agents.current
		title = agentName(a.Tool) + " · Disconnected"
		switch {
		case a.Connected && a.Paused:
			title = agentName(a.Tool) + " · Memory delivery paused"
		case a.Hook:
			title = agentName(a.Tool) + " · Connected"
		case a.Connected:
			title = agentName(a.Tool) + " · Check startup hook"
		}
	}
	if m.page == agentItems {
		title = m.agents.title
	}
	if len(m.agents.all) > 0 && m.agents.all[0].Offline {
		title = "Offline copy · " + title
	}
	return title
}

func (m *Model) agentFooter() string {
	const actions = "↑↓ Move  Enter Open  Esc Back"
	if m.page == agentsPage || m.page == agentPage {
		if m.width < narrow {
			return "Enter Open  r Refresh  Esc Back"
		}
		return "↑↓ Move  Enter Open  r Refresh delivery  Esc Back"
	}
	if m.width < narrow || m.page == agentItems && !strings.HasPrefix(m.agents.title, "Memories for ") {
		return actions
	}
	return actions + "   Available = eligible at next startup"
}

func (m *Model) agentRows() []row {
	switch m.page {
	case agentPage:
		return m.agentMenu()
	case agentItems:
		return m.agentContents()
	case comparePage:
		return m.comparisonRows()
	case comparePick:
		return m.comparisonAgents()
	case compareItems:
		return m.comparisonItems()
	}
	var rows []row
	for i, a := range m.agents.all {
		section := ""
		if i == 0 || a.Connected != m.agents.all[i-1].Connected {
			section = "Other agents"
			if a.Connected {
				section = "Connected"
			}
		}
		hint := "Disconnected"
		skills := countLabel(len(a.Skills), "skill") + " installed"
		if a.SkillsUnavailable {
			skills = "Skills unverified"
		}
		switch {
		case a.Connected && a.Paused:
			hint = "Memory delivery paused · " + skills
		case a.Hook:
			hint = fmt.Sprintf("%d available · %d sent · %s", len(a.Available), a.Sent, skills)
		case a.Connected:
			hint = "Check startup hook · " + skills
		case len(a.Skills) > 0:
			hint += " · " + skills
		}
		rows = append(rows, row{section: section, label: agentName(a.Tool), hint: hint, open: func() tea.Cmd {
			m.agents.current = a
			m.goTo(agentPage)
			return nil
		}})
	}
	if len(rows) < 2 {
		return rows
	}
	rows = append(rows, row{
		section: "Across agents", label: "Compare", hint: "Memories and skills",
		open: func() tea.Cmd {
			if c := &m.agents.comparison; c.From != "" {
				return m.compareAgents(c.From, c.To)
			}
			return m.compareAgents(m.agents.all[0].Tool, m.agents.all[1].Tool)
		},
	}, row{label: "Manage sharing", hint: "Choose startup recipients", open: m.openSync})
	if len(m.receivers) > 0 {
		rows = append(rows, row{
			label: "Stop sharing", hint: "All agents · Keep imports and existing copies",
			open: func() tea.Cmd { return m.reviewSync(nil) },
		})
	}
	return rows
}

func (m *Model) agentMenu() []row {
	a := m.agents.current
	name := agentName(a.Tool)
	list := func(title string, memories []*cli.AgentMemory) func() tea.Cmd {
		return func() tea.Cmd {
			m.agents.title, m.agents.memories = title, memories
			m.goTo(agentItems)
			if title == "Memories from Codex" && len(memories) == 0 && !a.Offline {
				m.status = "Generated Codex memories are not imported automatically."
			}
			return nil
		}
	}
	available := "Memories for " + name
	from := "Memories from " + name
	skills := countLabel(len(a.Skills), "skill")
	if a.SkillsUnavailable {
		skills = "Cannot verify all skills"
	}
	rows := []row{
		{
			section: "Across all modules",
			label:   available,
			hint:    fmt.Sprintf("%d available · %d sent", len(a.Available), a.Sent),
			open:    list(available, a.Available),
		},
		{label: agentExcluded, hint: memoryCount(len(a.Excluded)), open: list(agentExcluded, a.Excluded)},
		{label: agentSkills, hint: skills, open: list(agentSkills, nil)},
		{section: "Origin", label: from, hint: memoryCount(len(a.From)), open: list(from, a.From)},
	}
	if a.Tool == claudeName {
		hint := "Instructions, rules and skills"
		if m.claudeSkipped {
			hint = "Review skipped files"
		}
		rows = append(rows, row{label: "File scan", hint: hint, open: func() tea.Cmd { return m.scanProvider(a.Tool) }})
	}
	label := "Change access"
	if !a.Connected {
		label = "Connect " + name
	}
	rows = append(
		rows,
		row{section: manageSection, label: label, hint: "Startup access and filters", open: func() tea.Cmd {
			return m.openAgentAccess(a.Tool)
		}},
	)
	if a.Connected {
		rows = append(
			rows,
			row{
				label: "Memory filters",
				hint:  cli.FilterSummary(m.savedFilters[a.Tool]),
				open:  func() tea.Cmd { return m.customiseSync(a.Tool) },
			},
		)
	}
	if a.Tool == codexName || a.Tool == claudeName {
		rows = append(rows, m.commandRows(a)...)
	}
	if a.Hook && !a.Paused {
		rows = append(
			rows,
			row{
				label: agentContext,
				hint:  "Preview size and order",
				open:  func() tea.Cmd { return m.previewStartup(nil) },
			},
		)
	}
	return rows
}

func (m *Model) commandRows(a cli.AgentInfo) []row {
	var rows []row
	if a.Connected {
		hint := syncOff
		if a.Command {
			hint = "Recall + refresh"
		}
		if a.Remember {
			hint += " + remember"
		}
		return []row{{label: agentCommand, hint: hint, open: func() tea.Cmd { return m.customiseSync(a.Tool) }}}
	}
	if a.SavedCommand || a.ManagedCommand {
		s := syncOptions{provider: a.Tool, enabled: a.SavedCommand, pending: true}
		if a.SavedCommand {
			rows = append(rows, row{label: "Disable saved command", hint: "Keep installed files",
				open: func() tea.Cmd { return m.reviewCommand(s, agentCommand) }})
		}
		rows = append(rows, row{label: removeCommand, hint: "Review and revoke command access",
			open: func() tea.Cmd { return m.reviewCommand(s, removeCommand) }})
	}
	return rows
}

func (m *Model) agentContents() []row {
	a := m.agents.current
	if m.agents.title == agentContext {
		return m.startupRows()
	}
	var rows []row
	if m.agents.title == agentSkills {
		for _, skill := range a.Skills {
			name := path.Base(skill.Entry.Path)
			rows = append(
				rows,
				row{label: name, hint: skill.Key + " · " + scopeLabel(skill.Entry.Scope), open: func() tea.Cmd {
					m.show(name, fmt.Sprintf(
						"Module %s\nSource %s · %s\nInstalled for %s\n\n%s",
						skill.Key,
						agentName(skill.Entry.Source.Tool),
						scopeLabel(skill.Entry.Scope),
						agentNames(skill.Installed),
						skill.Entry.Path,
					))
					return nil
				}},
			)
		}
		if a.SkillsUnavailable {
			rows = append(
				rows,
				row{
					label: "Unable to verify all skill installations",
					hint:  "Check sync and retry",
					open: func() tea.Cmd {
						m.show(
							agentSkills,
							"Open the module’s Skills to check for older copies or blocked installs. Check the database connection and retry sync.",
						)
						return nil
					},
				},
			)
		}
		if len(rows) == 0 {
			rows = append(
				rows,
				row{
					label: "No verified skill installations",
					hint:  "Back to agent",
					open:  func() tea.Cmd { m.returnPage(); return nil },
				},
			)
		}
		return rows
	}
	for _, item := range m.agents.memories {
		hint := item.Module + " · " + scopeLabel(item.Note.Scope)
		switch {
		case m.agents.title == agentExcluded:
			hint = item.Reason
		case strings.HasPrefix(m.agents.title, "Memories for "):
			status, _ := a.DeliveryEvidence(item)
			hint = status + " · " + hint
		}
		rows = append(rows, row{label: memoryTitle(item.Note), hint: hint, open: func() tea.Cmd {
			n := item.Note
			detail := fmt.Sprintf(
				"Source %s · %s\nModule %s · revision %d\n",
				agentName(n.Source.Tool),
				scopeLabel(n.Scope),
				item.Module,
				n.Revision,
			)
			if item.Reason != "" {
				detail += agentName(a.Tool) + " · " + item.Reason + " · " + memoryAction(item.MemoryExclusion) + "\n"
			}
			if status := deliveryLabel(item.Delivery, true); status != "" {
				detail += status + "\n"
			}
			m.show("Memory details", detail+"\n"+n.Content)
			return nil
		}})
	}
	if len(rows) == 0 {
		return m.emptyAgentMemories()
	}
	return rows
}

func (m *Model) emptyAgentMemories() []row {
	a := m.agents.current
	name := agentName(a.Tool)
	if strings.HasPrefix(m.agents.title, "Memories from ") && !a.Offline {
		message := "No memories imported from " + name
		detail := "Only notes saved from " + name + " appear here. Incoming memories appear under Memories for " + name + "."
		if a.Tool == codexName {
			detail = "Generated Codex memories and session history stay outside automatic imports.\n\n" +
				"Choose reviewed Markdown or enable the optional Cairn command and grant personal saves " +
				"to use $cairn remember.\n\nOpen Memories for Codex to see what it can receive."
		}
		return []row{
			{label: message, hint: "Why?", open: func() tea.Cmd { m.show(message, detail); return nil }},
			{
				label: "Import reviewed Markdown",
				hint:  "Choose a file",
				open:  func() tea.Cmd { return m.importReviewed(a.Tool) },
			},
			{label: "Memories for " + name, hint: memoryCount(len(a.Available)) + " available", open: func() tea.Cmd {
				m.returnPage()
				m.pos = 0
				return m.openPage()
			}},
		}
	}
	message := "No available memories"
	if m.agents.title == agentExcluded {
		message = "No excluded memories"
	}
	if a.Offline {
		message = "No matches in the offline copy"
	}
	return []row{{label: message, hint: "Back to agent", open: func() tea.Cmd { m.returnPage(); return nil }}}
}
