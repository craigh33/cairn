package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

type foundRule struct {
	sources []cli.MemorySuggestion
	index   int
}

func (g foundRule) selected() cli.MemorySuggestion {
	return g.sources[g.index]
}

func (m *Model) foundRule() *foundRule {
	i := m.pos - len(m.rules.Items)
	if m.page != preferences || i < 0 || i >= len(m.foundRules) {
		return nil
	}
	return &m.foundRules[i]
}

func (m *Model) foundRuleKey(group *foundRule, key string) tea.Cmd {
	switch key {
	case "g":
		m.status = ""
		group.index = (group.index + 1) % len(group.sources)
	case keyEnter:
		m.confirmSuggestion(group.selected(), m.rules.Project)
	case "d":
		plan, open := group.selected(), m.open
		detail := fmt.Sprintf(
			"Project · %s\n\n%s\n\nHide this wording across all matching memories in this checkout. No memory changes. You can still press v on a note in Memories to suggest it.",
			m.rules.Project,
			plan.Proposal().Text,
		)
		return m.ask("Hide from discovery?", detail, func() tea.Cmd {
			return m.run("Hiding suggestion", true, func(ctx context.Context) result {
				if err := plan.Hide(ctx, open); err != nil {
					return result{apply: func(ui *Model) {
						ui.cancelPrompt()
						ui.status = err.Error()
					}}
				}
				return loadPreferences(ctx, open)
			})
		})
	}
	return nil
}
