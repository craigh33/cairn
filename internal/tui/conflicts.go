package tui

import (
	"context"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const conflictPage = "Needs review"

func (m *Model) openConflicts() tea.Cmd {
	open := m.open
	return m.run("Comparing memory versions", false, func(ctx context.Context) result {
		list, err := cli.Conflicts(ctx, open, cli.ReviewedInput{})
		if err != nil {
			return result{err: err}
		}
		v, vaultErr := reviewVaultSelection(ctx, open)
		return result{apply: func(ui *Model) {
			if len(list) == 0 && len(v.changes) > 0 {
				ui.goTo(vaultPage)
			} else {
				ui.showConflicts(list)
			}
			ui.vault = v
			if vaultErr != nil {
				ui.status = "Obsidian unavailable · check Settings"
			}
		}}
	})
}

func (m *Model) showConflicts(list []cli.MemoryConflict) {
	if len(list) == 0 {
		m.status = "No pending memory conflicts"
		return
	}
	m.goTo(conflictPage)
	m.conflicts = list
}

func (m *Model) conflictRows() []row {
	var rows []row
	for _, c := range m.conflicts {
		rows = append(rows, row{label: c.Source + " · " + c.Reason, hint: c.ID})
	}
	if n := len(m.vault.changes); n > 0 {
		rows = append(rows, row{label: "Obsidian · " + countLabel(n, "change"), hint: "Enter Review"})
	}
	return rows
}

func (m *Model) conflictKey(key string) tea.Cmd {
	if m.pos >= len(m.conflicts) {
		if key == keyEnter && len(m.vault.changes) > 0 {
			m.goTo(vaultPage)
		}
		return nil
	}
	c := m.conflicts[m.pos]
	if c.Blocked || key == keyEnter {
		m.show(conflictPage, c.Details())
		return nil
	}
	switch key {
	case "m":
		return m.reviewDecision(c, "mine", "")
	case "i":
		return m.reviewDecision(c, "incoming", "")
	case "e":
		m.page, m.back, m.prompt = edit, conflictPage, "Merge privately"
		m.area = textarea.New()
		m.area.Prompt = "  "
		m.area.MaxHeight = 0
		m.area.ShowLineNumbers = false
		m.resize()
		m.area.SetValue(c.Mine())
		m.submit = func(value string) tea.Cmd { return m.reviewDecision(c, "merge", value) }
		return m.area.Focus()
	}
	return nil
}

func (m *Model) reviewDecision(c cli.MemoryConflict, choice, body string) tea.Cmd {
	d, err := c.Decide(choice, body)
	if err != nil {
		m.status = err.Error()
		return nil
	}
	open := m.open
	return m.ask("Resolve private memory?", d.Details(), func() tea.Cmd {
		return m.run("Saving private decision", true, func(ctx context.Context) result {
			if e := d.Apply(ctx, open); e != nil {
				return result{apply: func(ui *Model) { ui.goTo(home); ui.status = e.Error() + " · x Review" }}
			}
			return refreshed(ctx, "Memory reviewed · x Check remaining changes", cli.SyncReport{})
		})
	})
}
