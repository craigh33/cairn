package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const (
	preferences     = "Project preferences"
	recipients      = "Choose receiving agents"
	antigravityName = "antigravity"
)

func (m *Model) openPreferences() tea.Cmd {
	open := m.open
	return m.run("Loading preferences", false, func(ctx context.Context) result {
		return loadPreferences(ctx, open)
	})
}

func loadPreferences(ctx context.Context, open cli.OpenStore) result {
	rules, err := cli.ProjectPreferences(ctx, open)
	return result{err: err, apply: func(ui *Model) {
		ui.goTo(preferences)
		ui.rules = rules
	}}
}

func (m *Model) preferenceRows() []row {
	rows := make([]row, 0, len(m.rules.Items))
	for i, r := range m.rules.Items {
		status := "Review"
		if len(r.Targets) > 0 {
			status = strings.Join(r.Targets, ", ")
		}
		rows = append(rows, row{label: status + " · " + r.Text, hint: r.Source, index: i})
	}
	return rows
}

func (m *Model) preferenceKey(key string) tea.Cmd {
	if key == keySave && m.page != recipients {
		return nil
	}
	index := m.pos
	if m.page == recipients {
		index = m.sharePos
	}
	if index >= len(m.rules.Items) {
		return nil
	}
	rules, open := m.rules, m.open
	item := rules.Items[index]
	detail := fmt.Sprintf(
		"Project · %s\nFrom · %s\nRevision · %d\n\n%s",
		rules.Project,
		item.Source,
		rules.Revision,
		item.Text,
	)
	if len(item.Targets) > 0 {
		detail += "\n\nCurrently shared with " + strings.Join(item.Targets, ", ")
	}
	decide := func(action, value, title, body string) tea.Cmd {
		return m.ask(title, body, func() tea.Cmd {
			return m.run("Updating preference", true, func(ctx context.Context) result {
				if err := rules.Decide(ctx, open, item.ID, action, value); err != nil {
					return result{err: err}
				}
				return loadPreferences(ctx, open)
			})
		})
	}
	switch key {
	case "r":
		m.chooseRecipients(item.Targets)
	case keyEnter:
		m.show(
			"Project preference",
			detail+"\n\nr Choose agents · e Edit · d Remove\n1 Claude · 2 Codex · 3 Claude and Codex · 4 Antigravity\nPress Esc before choosing an action.",
		)
	case "1", "2", "3", "4", keySave:
		target := map[string]string{"1": claudeName, "2": codexName, "3": "claude,codex", "4": antigravityName}[key]
		if key == keySave {
			target = strings.Join(m.choices, ",")
		}
		warning := "This replaces the recipient list. Hosted agents may receive the rule."
		if strings.Contains(target, codexName) {
			warning += " Codex treats it as a developer instruction."
		}
		if strings.Contains(target, antigravityName) {
			warning += " Antigravity workspace hooks can run in the CLI and App."
		}
		return decide(
			"approve",
			target,
			"Send to "+target+" on startup?",
			detail+"\n\n"+warning,
		)
	case "d":
		return decide("remove", "", "Remove preference?", detail+"\n\nThis stops delivery in new sessions.")
	case "e":
		return m.input("Edit preference", item.Text, func(value string) tea.Cmd {
			m.page = preferences
			return decide(
				"edit",
				value,
				"Save for review?",
				detail+"\n\nNew wording\n"+value+"\n\nDelivery pauses until you approve again.",
			)
		})
	}
	return nil
}

func (m *Model) recipientRows() []row {
	var rows []row
	for _, name := range m.rules.Available {
		rows = append(
			rows,
			row{label: mark(slices.Contains(m.choices, name)) + switchLabel(name), hint: "Startup enabled"},
		)
	}
	return rows
}

func (m *Model) recipientKey(key string) tea.Cmd {
	switch key {
	case keySpace, " ":
		m.toggleChoice(m.rules.Available[m.pos])
	case keyEnter, keySave:
		if len(m.choices) == 0 {
			m.status = "Select at least one agent"
			return nil
		}
		return m.preferenceKey(keySave)
	}
	return nil
}

func (m *Model) chooseRecipients(targets []string) {
	if len(m.rules.Available) == 0 {
		m.status = "Enable startup in Switch agent first"
		return
	}
	m.sharePos, m.pos, m.page = m.pos, 0, recipients
	m.choices = nil
	for _, tool := range m.rules.Available {
		if slices.Contains(targets, tool) {
			m.choices = append(m.choices, tool)
		}
	}
}
