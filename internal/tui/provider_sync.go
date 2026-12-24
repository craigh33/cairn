package tui

import (
	"cmp"
	"context"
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
const stopSync = "Stop automatic memory sync?"
const localSync = "Sync to .cairn only?"
const filterReview = "Change delivery to "

func (m *Model) openSync() tea.Cmd {
	m.goTo(providerSync)
	m.filters = nil
	m.choices = slices.Clone(m.receivers)
	m.importTopics = slices.Contains(m.prefs.Portable.Providers, claudeName)
	m.topicsSet = m.importTopics != slices.Contains(m.receivers, claudeName)
	return nil
}

func (m *Model) importSources(providers []string) []string {
	sources := append([]string{}, providers...)
	if !m.importTopics {
		return slices.DeleteFunc(sources, func(tool string) bool { return tool == claudeName })
	}
	if !slices.Contains(sources, claudeName) {
		sources = append(sources, claudeName)
	}
	return sources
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
		label := mark(selected) + tool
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
	return append(
		rows,
		row{
			section: "Import into Cairn",
			label:   mark(m.importTopics) + "Import Claude topics",
			hint:    "All projects · on refresh",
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
		if !m.topicsSet {
			m.importTopics = true
		}
	case "x":
		m.choices = nil
		if !m.topicsSet {
			m.importTopics = false
		}
	case keyEnter, "l":
		prefs, tools, open, filters := m.prefs, slices.Clone(m.choices), m.open, maps.Clone(m.filters)
		topics := m.importTopics
		if m.page != providerSync {
			topics = slices.Contains(prefs.Portable.Providers, claudeName)
		}
		if key == "l" {
			tools = []string{cli.LocalModule}
			filters = nil
		}
		return m.run("Checking memories and provider files", false, func(ctx context.Context) result {
			plan, err := cli.PrepareConnections(ctx, prefs, open, tools, &topics)
			if err == nil {
				err = plan.Customise(filters)
			}
			return result{err: err, apply: func(ui *Model) { ui.reviewSync(plan, tools) }}
		})
	}
	return nil
}

func (m *Model) reviewSync(plan cli.ProviderPlan, tools []string) {
	title := autoSync
	message := "Sync configured · Review hooks in your clients and start a new session"
	switch {
	case len(tools) == 0:
		title = stopSync
		message = "Automatic sync off"
		if m.importTopics {
			message += " · Claude topics import privately on refresh"
		}
	case slices.Contains(tools, cli.LocalModule):
		title = localSync
		message = "Syncing local notes to .cairn · No connected agents"
	case len(m.receivers) > 0:
		title = changeSync
		message = "Sync updated · Start a new session"
	}
	m.ask(title, plan.Summary(), func() tea.Cmd {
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
