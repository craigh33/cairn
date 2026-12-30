package tui

import (
	"cmp"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const enableStartup = "Enable startup · Overview w → s"

func recipient(setup cli.ProjectSetup, tool string) cli.AgentSetup {
	for _, agent := range setup.Agents {
		if agent.Tool == tool {
			return agent
		}
	}
	return cli.AgentSetup{}
}

func recipientLabels(setup cli.ProjectSetup, targets []string) string {
	labels := slices.Clone(targets)
	for i, tool := range targets {
		agent := recipient(setup, tool)
		labels[i] = agentName(tool)
		switch {
		case !agent.Startup:
			labels[i] += " (paused)"
		case !agent.HookCurrent():
			labels[i] += " (hook " + agent.Hook + ")"
		}
	}
	return strings.Join(labels, ", ")
}

func hookWarning(setup cli.ProjectSetup, targets []string) string {
	for _, tool := range targets {
		if !recipient(setup, tool).HookCurrent() {
			return recipientLabels(setup, targets) + "\nCheck startup · Overview w → i\n\n"
		}
	}
	return ""
}

func (m *Model) approveRecipients(id, target, detail string) tea.Cmd {
	targets := strings.Split(target, ",")
	for _, tool := range targets {
		agent := recipient(m.rules.Setup, tool)
		if !agent.Startup {
			_, m.status = recipientGuidance(agent)
			return nil
		}
	}
	warning := "This replaces the recipient list. " + cli.DeliveryWarning(target)
	return m.decidePreference(id, "approve", target, "Send to "+agentNames(targets)+" on startup?",
		hookWarning(m.rules.Setup, targets)+detail+"\n\n"+warning)
}

func (m *Model) chooseRecipients(page string, targets []string) {
	if page == defaultAgents && m.defaults.Project == "" {
		m.status = enableStartup
		return
	}
	m.sharePos, m.pos, m.page, m.status = m.pos, 0, page, ""
	m.choices = nil
	list, setup := m.recipientList()
	for _, tool := range list {
		if recipient(setup, tool).Startup && slices.Contains(targets, tool) {
			m.choices = append(m.choices, tool)
		}
	}
}

// Keep startup approvals first to preserve the existing selection order.
func (m *Model) recipientList() ([]string, cli.ProjectSetup) {
	available, setup := m.rules.Available, m.rules.Setup
	if m.page == defaultAgents {
		available, setup = m.defaults.Available, m.defaults.Setup
	}
	list := slices.Clone(available)
	for _, tool := range service.ProjectAgents() {
		if !slices.Contains(available, tool) {
			list = append(list, tool)
		}
	}
	return list, setup
}

func recipientGuidance(agent cli.AgentSetup) (string, string) {
	switch {
	case agent.Tool == "":
		return "Disabled", "Enable in Settings → Providers"
	case !agent.Startup:
		return "Startup off", enableStartup
	case !agent.HookCurrent():
		return "Hook " + agent.Hook, "Check hook · Overview w → i"
	default:
		return "Startup approved", "Review commands in /hooks"
	}
}

func (m *Model) recipientStatus() string {
	list, setup := m.recipientList()
	agent := recipient(setup, list[m.pos])
	if m.page == defaultAgents && agent.Startup && agent.HookCurrent() {
		return cmp.Or(m.defaults.override, m.defaults.Items[m.sharePos].Text)
	}
	_, hint := recipientGuidance(agent)
	return hint
}

func (m *Model) recipientRows() []row {
	list, setup := m.recipientList()
	rows := make([]row, 0, len(list))
	for _, tool := range list {
		agent := recipient(setup, tool)
		label := switchLabel(tool)
		if agent.Startup {
			label = mark(slices.Contains(m.choices, tool)) + label
		}
		hint, _ := recipientGuidance(agent)
		if m.width < narrow && (!agent.Startup || !agent.HookCurrent()) {
			label += " · " + hint
		}
		rows = append(rows, row{label: label, hint: hint})
	}
	return rows
}

func (m *Model) recipientKey(key string) tea.Cmd {
	list, setup := m.recipientList()
	tool := list[m.pos]
	switch key {
	case keySpace, " ":
		if recipient(setup, tool).Startup {
			m.toggleChoice(tool)
		}
	case keyEnter, keySave:
		if len(m.choices) == 0 {
			if recipient(setup, tool).Startup {
				m.status = "Select at least one agent"
			}
			return nil
		}
		if m.page == defaultAgents {
			return m.reviewDefault("use", m.defaults.Items[m.sharePos].ID, m.defaults.override, m.choices)
		}
		return m.preferenceKey(keySave)
	}
	return nil
}
