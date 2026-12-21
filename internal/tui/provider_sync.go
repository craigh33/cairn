package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

const kiroName = "kiro"
const autoSync = "Enable automatic memory sync?"

func (m *Model) openSync() tea.Cmd {
	m.goTo(providerSync)
	m.choices = slices.Clone(m.receivers)
	if len(m.choices) == 0 {
		m.choices = m.prefs.Enabled()
	}
	return nil
}

func (m *Model) syncRows() []row {
	var rows []row
	for _, tool := range config.Providers() {
		label := mark(slices.Contains(m.choices, tool)) + tool
		hint := "Off"
		if slices.Contains(m.receivers, tool) {
			hint = "Configured"
		}
		if tool == kiroName {
			hint += " · CLI v3"
		}
		rows = append(rows, row{label: label, hint: hint})
	}
	return rows
}

func (m *Model) syncKey(key string) tea.Cmd {
	switch key {
	case " ", keySpace:
		m.toggleProvider()
	case "a":
		m.choices = config.Providers()
	case "x":
		m.choices = nil
	case keyEnter:
		prefs, tools, open := m.prefs, slices.Clone(m.choices), m.open
		return m.run("Checking memories and provider files", false, func(ctx context.Context) result {
			plan, err := cli.PrepareProviderSync(ctx, prefs, open, tools)
			return result{err: err, apply: func(ui *Model) { ui.reviewSync(plan, tools) }}
		})
	}
	return nil
}

func (m *Model) reviewSync(plan cli.ProviderPlan, tools []string) {
	title := autoSync
	message := "Sync configured · Review hooks in your clients and start a new session"
	if len(tools) == 0 {
		title = "Stop automatic memory sync?"
		message = "Automatic sync off"
	}
	m.ask(title, plan.Summary(), func() tea.Cmd {
		open := m.open
		return m.run("Saving memory sync settings", true, func(ctx context.Context) result {
			if err := plan.Apply(ctx, open); err != nil {
				return result{err: err}
			}
			return result{apply: func(ui *Model) {
				ui.receivers = slices.Clone(tools)
				ui.syncEnabled = len(tools) > 0
				ui.goTo(home)
				ui.status = message
			}}
		})
	})
}

func (m *Model) syncHint() string {
	if len(m.receivers) == 0 {
		return "g  Off · Connect providers"
	}
	return "g  .cairn → " + strings.Join(m.receivers, ", ")
}

func (m *Model) shareKey(key string) tea.Cmd {
	switch key {
	case "e":
		if len(m.prefs.Enabled()) > 0 {
			m.page, m.pos, m.status = guidance, 0, "Writes active instructions"
		}
	case "g":
		return m.openSync()
	}
	return nil
}
