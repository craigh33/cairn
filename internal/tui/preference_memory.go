package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

func (m *Model) suggestMemory() tea.Cmd {
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	open, prefs := m.open, m.prefs
	return m.run("Checking project memory", false, func(ctx context.Context) result {
		plan, err := cli.SuggestFromMemory(ctx, open, prefs, note)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			ui.confirmSuggestion(plan, note.Scope.Project)
		}}
	})
}

func (m *Model) confirmSuggestion(plan cli.MemorySuggestion, project string) {
	open, rule := m.open, plan.Proposal()
	detail := fmt.Sprintf(
		"Project · %s\nFrom · %s\n\n%s\n\nSave a private copy for review. The original memory stays unchanged.\nNo agent receives this rule until you approve recipients.",
		project,
		preferenceSource(rule),
		rule.Text,
	)
	m.ask("Suggest project preference?", detail, func() tea.Cmd {
		return m.updatePreferences("Saving private suggestion", func(ctx context.Context) result {
			return saveSuggestion(ctx, open, plan)
		})
	})
}

func saveSuggestion(ctx context.Context, open cli.OpenStore, plan cli.MemorySuggestion) result {
	if err := plan.Save(ctx, open); err != nil {
		return result{apply: func(ui *Model) {
			ui.cancelPrompt()
			ui.status = err.Error()
		}}
	}
	next := loadPreferences(ctx, open)
	if next.err != nil {
		return result{apply: func(ui *Model) {
			ui.goTo(home)
			ui.status = "Saved · v Reopen project preferences"
		}}
	}
	return result{apply: func(ui *Model) {
		next.apply(ui)
		for i, rule := range ui.rules.Items {
			if rule.ID == plan.Proposal().ID {
				ui.pos = i
				ui.status = "Saved for review · r Choose agents · e Edit · d Remove"
				break
			}
		}
	}}
}
