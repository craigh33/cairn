package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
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
	skillSelector   = "skill alias/module/ID"
	onlySkills      = "Only skills"
	clearSkills     = "All approved module skills"
	pauseDelivery   = "Pause memory delivery"
	resumeDelivery  = "Resume memory delivery"
	allMemories     = "All synced notes"
	commandWrite    = "Command can remember"
	removeCommand   = "Remove command files"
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
		m.status = "Press Space to select " + agentName(tool) + " first"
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
				ui.pos = slices.IndexFunc(s.rows(), func(r row) bool { return r.label == agentCommand })
			}
			ui.status = agentName(tool) + " · Changes include future matches"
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
		{allMemories, "Clear memory filters across projects", nil},
		{onlySkills, skillSelector, &f.Skills.OnlyEntries},
		{"Exclude skills", skillSelector, &f.Skills.Entries},
	}
}

func (s *syncOptions) editable(pos int) bool {
	groups := s.groups()
	return pos < len(groups) && groups[pos].values != nil
}

func (s *syncOptions) footer(pos int) string {
	if s.editable(pos) {
		return "Enter Choose  e Type IDs  Esc Back"
	}
	switch s.rows()[pos].label {
	case allMemories, clearSkills:
		return "Enter Clear filters  Esc Back"
	case pauseDelivery, resumeDelivery:
		return "Enter Toggle  Esc Back"
	default:
		return "Enter Review  Esc Back"
	}
}

func (s *syncOptions) rows() []row {
	var rows []row
	for _, group := range s.groups() {
		hint := group.kind
		if group.values != nil {
			hint = cmp.Or(strings.Join(*group.values, ", "), "No restriction")
		}
		rows = append(rows, row{label: group.label, hint: hint})
	}
	skillHint := "Clear skill filters"
	if s.filter.Skills.Disabled || len(s.filter.Skills.Sources)+len(s.filter.Skills.OnlySources) > 0 {
		skillHint = "Clear previous module restrictions"
	}
	delivery := pauseDelivery
	if s.filter.Paused {
		delivery = resumeDelivery
	}
	rows = append(rows,
		row{label: clearSkills, hint: skillHint},
		row{label: delivery, hint: "Keep imports, skills and filters"})
	if s.pending || s.provider != codexName && s.provider != claudeName {
		return rows
	}
	skill := syncOff
	if s.enabled {
		skill = "Recall + refresh"
	}
	if s.write {
		skill += " + remember"
	}
	rows = append(rows,
		row{label: agentCommand, hint: skill},
		row{label: commandWrite, hint: fmt.Sprintf("Personal saves · %t", s.write)})
	if s.provider == claudeName || s.provider == codexName {
		rows = append(rows, row{label: removeCommand, hint: "Review and revoke command access"})
	}
	return rows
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
			return m.openAgents()
		}
		if m.page == compareItems || m.page == comparePage {
			if m.page == compareItems {
				m.returnPage()
			}
			return m.compareAgents(m.agents.comparison.From, m.agents.comparison.To)
		}
	case "e":
		if m.selection.editable(m.pos) {
			return m.editSelection()
		}
	case keyEnter:
		if !m.selection.editable(m.pos) {
			return m.toggleSelection()
		}
		return m.pickFilter()
	}
	return nil
}

func (m *Model) pickFilter() tea.Cmd {
	s, prefs, open := m.selection, m.prefs, m.open
	s.group = m.pos
	switch s.page {
	case choose:
		prefs = cli.InitialPreferences(m.prefs, m.choices, m.importTopics, m.topicsSet)
	case providerSync:
		topics := m.importTopics
		prefs.Portable.ClaudeTopics = &topics
	}
	return m.run("Checking provider choices", false, func(ctx context.Context) result {
		var items map[string]cli.ModuleMemory
		var skills []cli.ModuleSkill
		var err error
		if s.groups()[s.group].kind == skillSelector {
			skills, err = cli.ModuleSkills(ctx, prefs, open)
		} else {
			items, err = cli.FilterCandidates(ctx, prefs, open, s.provider)
		}
		if err != nil {
			return result{err: err}
		}
		s.populate(items, skills)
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

func (s *syncOptions) populate(items map[string]cli.ModuleMemory, skills []cli.ModuleSkill) {
	s.labels = make(map[string]string)
	for _, key := range *s.groups()[s.group].values {
		s.labels[key] = key
	}
	switch s.groups()[s.group].kind {
	case skillSelector:
		for _, skill := range skills {
			if skill.Key != cli.LocalModule {
				s.labels[skill.Key+"/"+skill.Entry.ID] = path.Base(skill.Entry.Path)
			}
		}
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
				s.labels[tool] = agentName(tool)
			}
		}
	default:
		for id, n := range items {
			s.labels[id] = memoryTitle(n.Note)
		}
	}
	s.keys = slices.Sorted(maps.Keys(s.labels))
}

func (s *syncOptions) setValues(group int, values []string) error {
	g := s.groups()[group]
	if g.label == onlySkills && len(values) > 0 {
		s.filter.Skills = service.SkillFilter{OnlyEntries: values}
	} else {
		*g.values = values
	}
	return s.filter.Validate()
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
	if err := s.setValues(s.group, values); err != nil {
		m.status = failedPrefix + err.Error()
		return nil
	}
	m.page, m.pos = customise, s.group
	s.keys, s.labels = nil, nil
	return m.reviewFilters(s)
}

func (m *Model) editSelection() tea.Cmd {
	s, index := m.selection, m.pos
	group := s.groups()[index]
	title := group.label + " · " + group.kind + " · commas separate, blank clears"
	return m.input(title, strings.Join(*group.values, ", "), func(text string) tea.Cmd {
		var values []string
		if text != "" {
			for value := range strings.SplitSeq(text, ",") {
				values = append(values, strings.TrimSpace(value))
			}
		}
		if err := s.setValues(index, values); err != nil {
			m.status = failedPrefix + err.Error()
			return nil
		}
		m.page = customise
		return m.reviewFilters(s)
	})
}

func (m *Model) toggleSelection() tea.Cmd {
	s := m.selection
	action := s.rows()[m.pos].label
	switch action {
	case allMemories:
		s.filter = service.DeliveryFilter{Skills: s.filter.Skills, Paused: s.filter.Paused}
	case clearSkills:
		s.filter.Skills = service.SkillFilter{}
	case pauseDelivery, resumeDelivery:
		s.filter.Paused = !s.filter.Paused
	default:
		return m.reviewCommand(s, action)
	}
	return m.reviewFilters(s)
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
			if s.filter.Paused {
				text += "\nMemory delivery stays off until you resume. Imports and other agents continue."
			} else {
				text += "\nFuture matches are included. Exclusions take priority."
			}
			text += "\nRunning sessions can retain notes."
			ui.ask(filterReview+agentName(s.provider)+"?", text, func() tea.Cmd {
				return ui.run("Updating filters", true, func(ctx context.Context) result {
					err := s.prior.Apply(ctx, prefs, open, s.filter)
					return result{err: err, apply: func(next *Model) {
						s.prior.DeliveryFilter = s.filter
						next.selection = s
						next.savedFilters[s.provider] = s.filter
						next.goTo(customise)
						next.status = "Saved · " + agentName(s.provider)
					}}
				})
			})
		}}
	})
}

func (m *Model) reviewCommand(s syncOptions, action string) tea.Cmd {
	prefs, open := m.prefs, m.open
	if action == removeCommand {
		return m.run("Checking command files", false, func(_ context.Context) result {
			plan, err := cli.PrepareCommandRemoval(prefs, s.provider)
			return result{err: err, apply: func(ui *Model) {
				ui.ask("Remove the Cairn command?", plan.Summary(), func() tea.Cmd {
					return ui.run("Removing command", true, func(ctx context.Context) result {
						err := plan.Apply(ctx)
						enabled, write := cli.CommandSkillStatus(prefs, s.provider)
						return result{apply: func(next *Model) {
							next.selection.enabled, next.selection.write = enabled, write
							if err == nil || errors.Is(err, cli.ErrCommandCleanup) {
								next.afterCommandRevocation(s, true)
								next.status = "Command removed"
							} else {
								next.cancelPrompt()
							}
							if err != nil {
								next.status = err.Error()
							}
						}}
					})
				})
			}}
		})
	}
	if s.enabled && action == agentCommand {
		return m.ask(
			"Disable the Cairn command?",
			"Startup delivery stays unchanged. Installed files will be inactive.",
			func() tea.Cmd {
				return m.run("Disabling command", true, func(ctx context.Context) result {
					err := cli.DisableCommandSkill(ctx, prefs, s.provider)
					return result{err: err, apply: func(ui *Model) {
						ui.selection.enabled, ui.selection.write = false, false
						ui.afterCommandRevocation(s, false)
					}}
				})
			},
		)
	}
	write := action == commandWrite && !s.write
	return m.run("Reviewing the optional command", false, func(ctx context.Context) result {
		plan, err := cli.PrepareCommandSkill(ctx, prefs, open, s.provider, write)
		return result{err: err, apply: func(ui *Model) {
			ui.ask("Enable the Cairn command?", plan.Summary(), func() tea.Cmd {
				return ui.run("Saving command permissions", true, func(ctx context.Context) result {
					err := plan.Apply(ctx, open)
					return result{err: err, apply: func(next *Model) {
						next.selection.enabled, next.selection.write = true, write
						next.goTo(customise)
						next.status = "Command configured · " + agentName(s.provider)
					}}
				})
			})
		}}
	})
}

// A disconnected agent can still have a saved grant or managed files.
// Return to the agent menu without exposing controls for a new connection.
func (m *Model) afterCommandRevocation(s syncOptions, removed bool) {
	if !s.pending {
		m.goTo(customise)
		return
	}
	for i := range m.agents.all {
		a := &m.agents.all[i]
		if a.Tool == s.provider {
			a.SavedCommand = false
			if removed {
				a.ManagedCommand = false
			}
			m.agents.current = *a
			break
		}
	}
	m.goTo(agentPage)
}
