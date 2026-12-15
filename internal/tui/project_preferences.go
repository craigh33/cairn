package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const preferences = "Project preferences"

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
	if m.pos >= len(m.rules.Items) {
		return nil
	}
	rules, open := m.rules, m.open
	item := rules.Items[m.pos]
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
	case keyEnter:
		m.show(
			"Project preference",
			detail+"\n\n1 Claude · 2 Codex · 3 Both · e Edit · d Remove\nPress Esc before choosing an action.",
		)
	case "1", "2", "3":
		target := map[string]string{"1": claudeName, "2": codexName, "3": "claude,codex"}[key]
		return decide(
			"approve",
			target,
			"Send to "+target+" on startup?",
			detail+"\n\nThis replaces the recipient list. Hosted agents may receive the rule. Codex treats it as a developer instruction.",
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
