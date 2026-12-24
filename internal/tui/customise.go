package tui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const customise = "Customise sync"
const filterPicker = "Choose memories"

const (
	projectSelector = "project or @personal"
	sourceSelector  = "tool or alias/module"
	entrySelector   = "ID or alias/module/ID"
)

type syncOptions struct {
	provider, page string
	group          int
	keys           []string
	labels         map[string]string
	pos            int
	pending        bool
	prior          cli.FilterSelection
	filter         service.DeliveryFilter
	enabled, write bool
}

func (m *Model) customiseSync(tool string) tea.Cmd {
	prefs := m.prefs
	s := syncOptions{provider: tool, page: m.page, pos: m.pos, pending: !slices.Contains(m.receivers, tool)}
	if s.pending && !slices.Contains(m.choices, tool) {
		m.status = "Press Space to select " + tool + " first"
		return nil
	}
	draft, ok := m.filters[tool]
	return m.run("Checking provider access", false, func(_ context.Context) result {
		filter, err := cli.ProviderFilters(prefs, tool)
		s.prior, s.filter = filter, filter.DeliveryFilter
		if ok {
			s.filter = draft
		}
		if !s.pending {
			s.enabled, s.write = cli.CommandSkillStatus(prefs, tool)
		}
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(customise)
			ui.selection = s
			if s.page == agentPage && ui.agentMenu()[s.pos].label == agentCommand {
				ui.pos = len(s.groups()) + 1
			}
			ui.status = tool + " · Changes include future matches"
			if s.pending {
				ui.status = "Esc to return · Review before connecting"
			}
		}}
	})
}

type filterGroup struct {
	label, kind string
	values      *[]string
}

func (s *syncOptions) groups() []filterGroup {
	f := &s.filter
	return []filterGroup{
		{"Only projects", projectSelector, &f.OnlyProjects},
		{"Only sources", sourceSelector, &f.OnlySources},
		{"Only entries", entrySelector, &f.OnlyEntries},
		{"Exclude projects", projectSelector, &f.Projects},
		{"Exclude sources", sourceSelector, &f.Sources},
		{"Exclude entries", entrySelector, &f.Entries},
	}
}

func (s *syncOptions) rows() []row {
	var rows []row
	for _, group := range s.groups() {
		hint := cmp.Or(strings.Join(*group.values, ", "), "No restriction")
		rows = append(rows, row{label: group.label, hint: hint})
	}
	rows = append(rows, row{label: "All synced notes", hint: "Clear filters across projects"})
	if s.pending {
		return rows
	}
	skill := syncOff
	if s.enabled {
		skill = "Recall + refresh"
	}
	if s.write {
		skill += " + remember"
	}
	return append(rows,
		row{label: "Optional Cairn command", hint: skill},
		row{label: "Command can remember", hint: fmt.Sprintf("Personal saves · %t", s.write)})
}

func (m *Model) filterRows() []row {
	var rows []row
	for _, key := range m.selection.keys {
		label := m.selection.labels[key]
		var hint string
		if key != label {
			hint = key
		}
		rows = append(rows, row{label: mark(m.selected[key]) + label, hint: hint})
	}
	return rows
}

func (m *Model) filterKey(key string) tea.Cmd {
	if m.page == filterPicker {
		switch key {
		case keyEsc:
			m.page, m.pos, m.status = customise, m.selection.group, ""
			m.selection.keys, m.selection.labels = nil, nil
		case keySpace, " ":
			id := m.selection.keys[m.pos]
			m.selected[id] = !m.selected[id]
		case keyEnter:
			return m.acceptFilter()
		}
		return nil
	}
	switch key {
	case keyEsc:
		m.page, m.pos, m.status = m.selection.page, m.selection.pos, ""
		if m.page == agentPage {
			return m.refreshAgent()
		}
		if m.page == compareItems {
			m.returnPage()
			return m.compareAgents(m.agents.comparison.From, m.agents.comparison.To)
		}
	case "e":
		return m.editSelection()
	case keyEnter:
		return m.pickFilter()
	}
	return nil
}

func (m *Model) pickFilter() tea.Cmd {
	s, prefs, open := m.selection, m.prefs, m.open
	s.group = m.pos
	if s.group >= len(s.groups()) {
		return m.editSelection()
	}
	if s.page == choose {
		prefs.Portable.Providers = slices.Clone(m.choices)
	} else if slices.Contains(m.choices, claudeName) && !slices.Contains(m.receivers, claudeName) &&
		!slices.Contains(prefs.Portable.Providers, claudeName) {
		prefs.Portable.Providers = append(slices.Clone(prefs.Portable.Providers), claudeName)
	}
	return m.run("Finding eligible memories", false, func(ctx context.Context) result {
		items, err := cli.FilterCandidates(ctx, prefs, open, s.provider)
		if err != nil {
			return result{err: err}
		}
		s.populate(items)
		current := *s.groups()[s.group].values
		return result{apply: func(ui *Model) {
			if len(s.keys) == 0 {
				ui.status = "No matches yet · e Enter a future match"
				return
			}
			ui.goTo(filterPicker)
			ui.selection = s
			for _, key := range current {
				ui.selected[key] = true
			}
			ui.status = "Space selects one or more · Includes future matches"
		}}
	})
}

func (s *syncOptions) populate(items map[string]cli.ModuleMemory) {
	s.labels = make(map[string]string)
	for _, key := range *s.groups()[s.group].values {
		s.labels[key] = key
	}
	switch s.groups()[s.group].kind {
	case projectSelector:
		s.labels[service.PersonalProject] = "Personal notes"
		for _, n := range items {
			if name := n.Note.Scope.Project; name != "" {
				s.labels[name] = name
			}
		}
	case sourceSelector:
		for _, n := range items {
			if tool := cmp.Or(n.Module, n.Note.Source.Tool); tool != "" {
				s.labels[tool] = tool
			}
		}
	default:
		for id, n := range items {
			s.labels[id] = memoryTitle(n.Note)
		}
	}
	s.keys = slices.Sorted(maps.Keys(s.labels))
}

func (m *Model) acceptFilter() tea.Cmd {
	s := m.selection
	var values []string
	for _, key := range s.keys {
		if m.selected[key] {
			values = append(values, key)
		}
	}
	if len(values) == 0 {
		m.status = "Space to select · Esc then e to clear this filter"
		return nil
	}
	*s.groups()[s.group].values = values
	if err := s.filter.Validate(); err != nil {
		m.status = err.Error()
		return nil
	}
	m.page, m.pos = customise, s.group
	s.keys, s.labels = nil, nil
	return m.reviewFilters(s)
}

func (m *Model) editSelection() tea.Cmd {
	s := m.selection
	groups := s.groups()
	switch {
	case m.pos < len(groups):
		group := groups[m.pos].values
		title := groups[m.pos].label + " · " + groups[m.pos].kind + " · commas separate, blank clears"
		return m.input(title, strings.Join(*group, ", "), func(text string) tea.Cmd {
			*group = nil
			if text != "" {
				for value := range strings.SplitSeq(text, ",") {
					*group = append(*group, strings.TrimSpace(value))
				}
			}
			if err := s.filter.Validate(); err != nil {
				m.status = err.Error()
				return nil
			}
			m.page = customise
			return m.reviewFilters(s)
		})
	case m.pos == len(groups):
		s.filter = service.DeliveryFilter{}
		return m.reviewFilters(s)
	default:
		return m.reviewCommand(s, m.pos == len(groups)+2)
	}
}

func (m *Model) reviewFilters(s syncOptions) tea.Cmd {
	if s.pending {
		if m.filters == nil {
			m.filters = make(map[string]service.DeliveryFilter)
		}
		m.filters[s.provider] = s.filter
		m.selection = s
		m.status = "Pending · Esc to return, Enter to review sync"
		return nil
	}
	prefs, open := m.prefs, m.open
	return m.run("Checking matching memories", false, func(ctx context.Context) result {
		text, err := cli.PreviewProviderFilters(ctx, prefs, open, s.provider, s.filter)
		return result{err: err, apply: func(ui *Model) {
			text += "\n\nFuture matches are included. Exclusions take priority. Running sessions can retain notes."
			ui.ask(filterReview+s.provider+"?", text, func() tea.Cmd {
				return ui.run("Updating filters", true, func(ctx context.Context) result {
					err := s.prior.Apply(ctx, prefs, open, s.filter)
					return result{err: err, apply: func(next *Model) {
						s.prior.DeliveryFilter = s.filter
						next.selection = s
						next.savedFilters[s.provider] = s.filter
						next.goTo(customise)
						next.status = "Saved · " + s.provider
					}}
				})
			})
		}}
	})
}

func (m *Model) reviewCommand(s syncOptions, toggleWrites bool) tea.Cmd {
	prefs, open := m.prefs, m.open
	if s.enabled && !toggleWrites {
		return m.ask(
			"Disable the Cairn command?",
			"Startup delivery stays on. Installed files will be inactive.",
			func() tea.Cmd {
				return m.run("Disabling command", true, func(ctx context.Context) result {
					err := cli.DisableCommandSkill(ctx, prefs, s.provider)
					return result{err: err, apply: func(ui *Model) {
						ui.selection.enabled, ui.selection.write = false, false
						ui.goTo(customise)
					}}
				})
			},
		)
	}
	write := toggleWrites && !s.write
	return m.run("Reviewing the optional command", false, func(ctx context.Context) result {
		plan, err := cli.PrepareCommandSkill(ctx, prefs, open, s.provider, write)
		return result{err: err, apply: func(ui *Model) {
			ui.ask("Enable the Cairn command?", plan.Summary(), func() tea.Cmd {
				return ui.run("Saving command permissions", true, func(ctx context.Context) result {
					err := plan.Apply(ctx, open)
					return result{err: err, apply: func(next *Model) {
						next.selection.enabled, next.selection.write = true, write
						next.goTo(customise)
						next.status = "Command configured · " + s.provider
					}}
				})
			})
		}}
	})
}
