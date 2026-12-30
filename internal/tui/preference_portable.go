package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const portablePreferences = "Portable preferences"

// An empty ID opens the portable list even when the local project has no rules.
func (m *Model) openPortableRules(id string) tea.Cmd {
	rules := m.rules
	return m.run("Reading portable preferences", false, func(ctx context.Context) result {
		copies, err := rules.Portable(ctx)
		if err != nil {
			return result{err: err}
		}
		if id == "" {
			return result{apply: func(ui *Model) {
				ui.copies = copies
				ui.sharePos, ui.pos, ui.page = ui.pos, 0, portablePreferences
			}}
		}
		plan, err := copies.Export(id)
		return result{err: err, apply: func(ui *Model) { ui.reviewCopy("Save a copy in .cairn?", plan) }}
	})
}

func (m *Model) copyRows() []row {
	items := m.copies.Items()
	rows := make([]row, 0, len(items))
	for i, rule := range items {
		rows = append(rows, row{label: rule.Text, hint: agentName(rule.Source), index: i})
	}
	return rows
}

func (m *Model) copyKey(key string) tea.Cmd {
	items := m.copies.Items()
	if m.pos >= len(items) || (key != keyEnter && key != "d") {
		return nil
	}
	title := "Restore for private review?"
	if key == "d" {
		title = "Revoke portable copy?"
	}
	plan, err := m.copies.Select(items[m.pos].Key(m.rules.Project), key == "d")
	if err != nil {
		m.status = err.Error()
		return nil
	}
	m.reviewCopy(title, plan)
	return nil
}

func (m *Model) reviewCopy(title string, plan cli.PreferenceTransfer) {
	open := m.open
	m.ask(title, plan.Details(), func() tea.Cmd {
		return m.updatePreferences("Updating preferences", func(ctx context.Context) result {
			if err := plan.Apply(ctx, open); err != nil {
				return result{apply: func(ui *Model) {
					ui.cancelPrompt()
					ui.status = err.Error()
				}}
			}
			next := loadPreferences(ctx, open)
			return result{apply: func(ui *Model) {
				if next.err != nil {
					ui.goTo(home)
					ui.status = plan.Outcome() + " · v Reopen preferences"
					return
				}
				next.apply(ui)
				ui.status = plan.Outcome()
				for i, rule := range ui.rules.Items {
					if rule.ID == plan.LocalID() {
						ui.pos = i
						break
					}
				}
			}}
		})
	})
}
