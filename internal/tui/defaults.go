package tui

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const (
	personalDefaults = "Personal defaults"
	defaultAgents    = "Use in this project"
)

type defaultsState struct {
	cli.DefaultReview

	from     string
	override string
}

func (m *Model) openDefaults() tea.Cmd {
	open, from := m.open, m.page
	return m.run("Reading personal defaults", false, func(ctx context.Context) result {
		return loadDefaults(ctx, open, from, 0)
	})
}

func loadDefaults(ctx context.Context, open cli.OpenStore, from string, pos int) result {
	rules, err := cli.PersonalDefaults(ctx, open)
	return result{err: err, apply: func(ui *Model) {
		ui.goTo(personalDefaults)
		ui.defaults = defaultsState{DefaultReview: rules, from: from}
		ui.pos = max(0, min(pos, len(rules.Items)-1))
	}}
}

func (m *Model) leaveDefaults() tea.Cmd {
	from := m.defaults.from
	m.defaults = defaultsState{}
	m.goTo(from)
	if from == preferences {
		return m.openPreferences()
	}
	return nil
}

func (m *Model) defaultRows() []row {
	var rows []row
	if m.page == defaultAgents {
		for _, tool := range m.defaults.Available {
			rows = append(
				rows,
				row{label: mark(slices.Contains(m.choices, tool)) + switchLabel(tool), hint: "Startup enabled"},
			)
		}
		return rows
	}
	for _, item := range m.defaults.Items {
		label := "Off here"
		if len(item.Targets) > 0 {
			label = m.defaultRecipients(item)
			if item.Override != "" {
				label += " · Exception"
			}
		}
		rows = append(rows, row{label: label + " · " + cmp.Or(item.Override, item.Text)})
	}
	return rows
}

func (m *Model) defaultRecipients(item cli.PersonalRule) string {
	labels := slices.Clone(item.Targets)
	for i, tool := range labels {
		if !slices.Contains(m.defaults.Available, tool) {
			labels[i] += " (paused)"
		}
	}
	return strings.Join(labels, ", ")
}

func (m *Model) defaultKey(key string) tea.Cmd {
	if key == "a" {
		return m.defaultInput(cli.PersonalRule{}, "add")
	}
	if m.pos >= len(m.defaults.Items) {
		return nil
	}
	item := m.defaults.Items[m.pos]
	switch key {
	case keyEnter:
		detail := "Personal default\n" + item.Text
		if len(item.Targets) > 0 {
			detail += fmt.Sprintf(
				"\n\n%s · %s\n%s",
				m.defaults.Project,
				m.defaultRecipients(item),
				cmp.Or(item.Override, item.Text),
			)
		} else {
			detail += "\n\nNo recipients in this project."
		}
		m.show(
			"Personal default",
			detail+"\n\nr  Choose agents and use the default\nx  Use other wording in this project\nf  Turn off here\ne  Edit for all projects\nd  Remove everywhere",
		)
	case "r":
		return m.chooseDefaultAgents(item, "")
	case "x", "e":
		return m.defaultInput(item, key)
	case "f":
		return m.reviewDefault("off", item.ID, "", nil)
	case "d":
		return m.reviewDefault("remove", item.ID, "", nil)
	}
	return nil
}

func (m *Model) defaultInput(item cli.PersonalRule, action string) tea.Cmd {
	prompt, value := "New personal default", item.Text
	switch action {
	case "e":
		prompt, action = "Edit for all projects", "edit"
	case "x":
		prompt, value = "Wording for this project", cmp.Or(item.Override, item.Text)
	}
	return m.input(prompt, value, func(text string) tea.Cmd {
		m.page = personalDefaults
		if action == "x" {
			if strings.TrimSpace(text) == "" {
				m.status = "Enter project wording or use r for the default"
				return nil
			}
			return m.chooseDefaultAgents(item, text)
		}
		return m.reviewDefault(action, item.ID, text, nil)
	})
}

func (m *Model) chooseDefaultAgents(item cli.PersonalRule, wording string) tea.Cmd {
	if len(m.defaults.Available) == 0 {
		m.status = "Enable startup in Switch agent first"
		return nil
	}
	m.defaults.override = wording
	m.choices = nil
	for _, tool := range m.defaults.Available {
		if slices.Contains(item.Targets, tool) {
			m.choices = append(m.choices, tool)
		}
	}
	m.page, m.pos, m.sharePos, m.status = defaultAgents, 0, m.pos, ""
	return nil
}

func (m *Model) defaultAgentKey(key string) tea.Cmd {
	switch key {
	case " ", keySpace:
		m.toggleChoice(m.defaults.Available[m.pos])
	case keyEnter, keySave:
		if len(m.choices) == 0 {
			m.status = "Select at least one agent"
			return nil
		}
		return m.reviewDefault("use", m.defaults.Items[m.sharePos].ID, m.defaults.override, m.choices)
	}
	return nil
}

func (m *Model) reviewDefault(action, id, text string, targets []string) tea.Cmd {
	change, err := m.defaults.Plan(action, id, text, targets)
	if err != nil {
		m.status = err.Error()
		return nil
	}
	open, from, pos := m.open, m.defaults.from, m.pos
	if m.page == defaultAgents {
		pos = m.sharePos
	}
	if action == "add" {
		pos = len(m.defaults.Items)
	}
	return m.ask("Save personal default changes?", change.Summary, func() tea.Cmd {
		return m.run("Updating personal defaults", true, func(ctx context.Context) result {
			if err := change.Apply(ctx, open); err != nil {
				return result{err: err}
			}
			return loadDefaults(ctx, open, from, pos)
		})
	})
}
