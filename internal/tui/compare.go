package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

const (
	comparePage   = "Compare agents"
	comparePick   = "Choose agent to compare"
	compareItems  = "Comparison items"
	compareDetail = "Comparison details"
)

func (m *Model) compareAgents(from, to string) tea.Cmd {
	prefs, open := m.prefs, m.open
	return m.run("Comparing agents", false, func(ctx context.Context) result {
		c, err := cli.CompareAgents(ctx, prefs, open, from, to)
		return result{err: err, apply: func(ui *Model) {
			if ui.page == comparePick {
				ui.returnPage()
			}
			ui.goTo(comparePage)
			ui.agents.comparison = c
		}}
	})
}

func (m *Model) comparisonRows() []row {
	c := &m.agents.comparison
	var rows []row
	for _, group := range []struct {
		label            string
		memories, skills int
	}{
		{"Shared", c.Memories.Shared, c.Skills.Shared},
		{"Missing", c.Memories.Missing, c.Skills.Missing},
		{"Excluded", c.Memories.Excluded, c.Skills.Excluded},
		{"Incompatible", c.Memories.Incompatible, c.Skills.Incompatible},
		{"Unknown", c.Memories.Unknown, c.Skills.Unknown},
	} {
		if group.label == "Unknown" && group.memories+group.skills == 0 {
			continue
		}
		hint := memoryCount(group.memories) + " · " + countLabel(group.skills, "skill")
		if m.width < narrow {
			hint = fmt.Sprintf("%d mem · %s", group.memories, countLabel(group.skills, "skill"))
		}
		rows = append(rows, row{label: group.label, hint: hint, open: func() tea.Cmd {
			if group.memories+group.skills == 0 {
				m.status = "No items in this group"
				return nil
			}
			m.agents.category = group.label
			m.goTo(compareItems)
			return nil
		}})
	}
	for _, side := range []struct{ tool, status string }{{c.From, c.FromStatus}, {c.To, c.ToStatus}} {
		if side.status != cli.AgentConnected {
			rows = append(rows, row{
				label: "Review " + agentName(side.tool) + " access", hint: side.status,
				open: func() tea.Cmd {
					if side.status == cli.AgentPaused {
						return m.customiseSync(side.tool)
					}
					return m.openAgentAccess(side.tool)
				},
			})
		}
	}
	return append(rows,
		row{section: "Comparison", label: "Reverse direction", hint: agentName(c.To) + " → " + agentName(c.From),
			open: func() tea.Cmd { return m.compareAgents(c.To, c.From) }},
		row{label: "From", hint: agentName(c.From), open: func() tea.Cmd {
			m.agents.pickFrom = true
			m.goTo(comparePick)
			return nil
		}},
		row{label: "To", hint: agentName(c.To), open: func() tea.Cmd {
			m.agents.pickFrom = false
			m.goTo(comparePick)
			return nil
		}},
		row{label: "Refresh", hint: "Recheck without syncing", open: func() tea.Cmd {
			return m.compareAgents(c.From, c.To)
		}},
	)
}

func (m *Model) comparisonAgents() []row {
	c := &m.agents.comparison
	current, other := c.To, c.From
	if m.agents.pickFrom {
		current, other = other, current
	}
	var rows []row
	for _, agent := range m.agents.all {
		if agent.Tool == other {
			continue
		}
		hint := ""
		if agent.Tool == current {
			hint = "Selected"
		}
		rows = append(rows, row{label: agentName(agent.Tool), hint: hint, open: func() tea.Cmd {
			if m.agents.pickFrom {
				return m.compareAgents(agent.Tool, other)
			}
			return m.compareAgents(other, agent.Tool)
		}})
	}
	return rows
}

func (m *Model) comparisonItems() []row {
	c := &m.agents.comparison
	var rows []row
	for _, entries := range [][]cli.ComparisonItem{c.Memories.Items, c.Skills.Items} {
		for _, item := range entries {
			if !strings.EqualFold(item.Status, m.agents.category) {
				continue
			}
			label, kind := item.Name, "Skill"
			if item.Note != nil {
				label, kind = memoryTitle(*item.Note), "Memory"
			}
			scope := cmp.Or(item.Project, "Personal")
			if item.Module != cli.LocalModule {
				scope = item.Module + " · " + scope
			}
			hint := kind + " · " + scope + " · " + cmp.Or(item.Reason, item.ToStatus)
			rows = append(rows, row{label: label, hint: hint, open: func() tea.Cmd {
				m.agents.difference = item
				title := ansi.Truncate(clean(label), m.bodyWidth()-len(kind)-3, "…")
				detail := fmt.Sprintf(
					"%s · %s\nProject  %s\nModule  %s\nSource  %s · revision %d\n\n%s  %s\n%s  %s",
					kind, title, cmp.Or(item.Project, "Personal"), item.Module,
					agentName(item.Source), item.Revision, agentName(c.From), item.FromStatus,
					agentName(c.To), item.ToStatus,
				)
				if !strings.HasPrefix(item.ToStatus, item.Reason) {
					detail += "\n\n" + item.Reason
				}
				if c.Offline {
					detail += "\nOffline copy"
				}
				m.show(compareDetail, detail)
				return nil
			}})
		}
	}
	return rows
}

func (m *Model) openAgentAccess(tool string) tea.Cmd {
	connected := slices.Contains(m.receivers, tool)
	cmd := m.openSync()
	if m.page != providerSync {
		return cmd
	}
	if !connected && !slices.Contains(m.choices, tool) {
		m.choices = append(m.choices, tool)
		if tool == claudeName {
			m.importTopics = true
		}
	}
	m.pos = slices.Index(config.Providers(), tool)
	return cmd
}

func (m *Model) reviewDifference() tea.Cmd {
	item, to := m.agents.difference, m.agents.comparison.To
	switch item.Action {
	case cli.ActionAccess:
		return m.openAgentAccess(to)
	case cli.ActionFilters:
		return m.customiseSync(to)
	case cli.ActionManaged:
		return m.managedFiles()
	case cli.ActionModule:
		for _, module := range m.modules.items {
			if module.Key == item.Module {
				m.openModule(module)
				target := moduleSharing
				if item.Note == nil && item.Status != "excluded" {
					target = moduleSkills
				}
				m.pos = slices.IndexFunc(m.moduleMenu(), func(r row) bool { return r.label == target })
				return nil
			}
		}
		m.status = "Module unavailable · Refresh and try again"
	}
	return nil
}
