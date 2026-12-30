package tui

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

const kiroName = "kiro"
const autoSync = "Enable automatic memory sync?"
const changeSync = "Change memory sync?"
const stopSync = "Stop delivery and new copies?"
const localSync = "Sync to .cairn only?"
const filterReview = "Change delivery to "
const topicsOffHint = "Import off · Space on last row"

func (m *Model) openSync() tea.Cmd {
	prefs, err := config.ReadSettings("")
	if err != nil {
		m.status = err.Error()
		return nil
	}
	m.prefs = prefs
	m.receivers, m.savedFilters, m.syncEnabled = cli.SyncSettings(prefs)
	m.goTo(providerSync)
	m.filters = nil
	m.choices = slices.Clone(m.receivers)
	m.importTopics = m.prefs.Portable.ImportsClaudeTopics()
	m.topicsSet = m.importTopics != slices.Contains(m.receivers, claudeName)
	return nil
}

func (m *Model) selectionLabel(tool string) string {
	if f, ok := m.filters[tool]; ok {
		return cli.FilterSummary(f)
	}
	if f, ok := m.savedFilters[tool]; ok {
		return cli.FilterSummary(f)
	}
	return ""
}

func (m *Model) syncRows() []row {
	var rows []row
	for i, tool := range config.Providers() {
		selected := slices.Contains(m.choices, tool)
		active := slices.Contains(m.receivers, tool)
		label := mark(selected) + "To " + agentName(tool)
		hint := syncOff
		switch {
		case m.page == choose:
			hint = m.sources[i].Status
			if selected {
				hint = cmp.Or(m.selectionLabel(tool), hint)
			}
		case selected && active && m.savedFilters[tool].Paused:
			hint = cli.FilterSummary(m.savedFilters[tool])
		case selected && active:
			hint = "On · " + cli.FilterSummary(m.savedFilters[tool])
		case selected:
			hint = "Connect · " + cmp.Or(m.selectionLabel(tool), "All synced notes")
		case active:
			hint = "Disconnect"
		}
		if tool == kiroName {
			hint += " · CLI v3"
		}
		rows = append(rows, row{label: label, hint: hint})
	}
	rows[0].section = "Receive at startup"
	importHint := "All projects"
	if !m.importTopics {
		importHint = "Off · Space to import"
	}
	return append(
		rows,
		row{
			section: "Import into Cairn",
			label:   mark(m.importTopics) + "Import Claude Code topics",
			hint:    importHint,
		},
	)
}

func (m *Model) syncKey(key string) tea.Cmd {
	switch key {
	case " ", keySpace:
		m.toggleProvider()
	case "c":
		if m.pos < len(config.Providers()) {
			return m.customiseSync(config.Providers()[m.pos])
		}
	case "a":
		m.choices = config.Providers()
		m.status = ""
		if !m.topicsSet {
			m.importTopics = true
		}
	case "x":
		m.choices = nil
		if !m.topicsSet && m.importTopics {
			m.importTopics = false
			m.status = topicsOffHint
		}
	case keyEnter:
		return m.reviewSync(slices.Clone(m.choices))
	case "l":
		return m.reviewSync([]string{cli.LocalModule})
	}
	return nil
}

func (m *Model) reviewSync(tools []string) tea.Cmd {
	prefs, open, filters := m.prefs, m.open, maps.Clone(m.filters)
	receivers := m.receivers
	topics := m.importTopics
	if m.page != providerSync {
		topics = prefs.Portable.ImportsClaudeTopics()
	}
	if len(tools) == 0 || slices.Contains(tools, cli.LocalModule) {
		filters = nil
	}
	return m.run("Checking memories and provider files", false, func(ctx context.Context) result {
		plan, err := cli.PrepareConnections(ctx, prefs, open, tools, &topics)
		if err == nil && !slices.Equal(receivers, cli.SyncProviders(prefs)) {
			return result{err: errors.New("connections changed, reopen sharing to review the latest selection")}
		}
		if err == nil {
			err = plan.Customise(filters)
		}
		return result{err: err, apply: func(ui *Model) { ui.confirmSync(plan, tools, topics) }}
	})
}

func (m *Model) confirmSync(plan cli.ProviderPlan, tools []string, topics bool) {
	title := autoSync
	message := "Sync configured · Review hooks in your clients and start a new session"
	switch {
	case len(tools) == 0:
		title = stopSync
		message = "Startup delivery off · Automatic copies off"
		if topics {
			message = "Startup delivery off · Claude Code topics import privately on refresh"
		}
	case slices.Contains(tools, cli.LocalModule):
		title = localSync
		message = "Syncing local notes to .cairn · No connected agents"
	case len(m.receivers) > 0:
		title = changeSync
		message = "Sync updated · Start a new session"
	}
	summary := topicSummary(topics) + "\n" + plan.SummaryWithNames(agentNames)
	m.ask(title, summary, func() tea.Cmd {
		open := m.open
		return m.run("Saving memory sync settings", true, func(ctx context.Context) result {
			if err := plan.Apply(ctx, open); err != nil {
				return result{err: err}
			}
			updated, err := config.ReadSettings("")
			if err != nil {
				return result{err: err}
			}
			receivers, filters, enabled := cli.SyncSettings(updated)
			return result{apply: func(ui *Model) {
				ui.prefs = updated
				ui.receivers, ui.savedFilters = receivers, filters
				ui.syncEnabled = enabled
				ui.goTo(home)
				ui.status = message
			}}
		})
	})
}

func (m *Model) syncHint() string {
	if len(m.receivers) == 0 {
		if m.syncEnabled {
			return "Dotfiles only · Connect agents"
		}
		return "Connect agents"
	}
	var labels []string
	for _, tool := range m.receivers {
		name := agentName(tool)
		if m.savedFilters[tool].Paused {
			name += " (paused)"
		}
		labels = append(labels, name)
	}
	return strings.Join(labels, " · ")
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
