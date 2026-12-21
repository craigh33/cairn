package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const customise = "Customise sync"

type syncOptions struct {
	provider       string
	filter         service.DeliveryFilter
	enabled, write bool
}

func (m *Model) customiseSync(tool string) tea.Cmd {
	prefs := m.prefs
	return m.run("Checking provider access", false, func(_ context.Context) result {
		filter, err := cli.ProviderFilters(prefs, tool)
		enabled, write := cli.CommandSkillStatus(prefs, tool)
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(customise)
			ui.selection = syncOptions{tool, filter, enabled, write}
			ui.status = tool + " · Changes include future matches"
		}}
	})
}

func (s *syncOptions) groups() []*[]string {
	f := &s.filter
	return []*[]string{&f.OnlyProjects, &f.OnlySources, &f.OnlyEntries, &f.Projects, &f.Sources, &f.Entries}
}

func (s *syncOptions) rows() []row {
	names := []string{
		"Only projects",
		"Only sources",
		"Only entries",
		"Exclude projects",
		"Exclude sources",
		"Exclude entries",
	}
	var rows []row
	for i, group := range s.groups() {
		hint := strings.Join(*group, ", ")
		if hint == "" {
			hint = "No restriction"
		}
		rows = append(rows, row{label: names[i], hint: hint})
	}
	skill := "Off"
	if s.enabled {
		skill = "Recall + refresh"
	}
	if s.write {
		skill += " + remember"
	}
	return append(rows, row{label: "All synced notes", hint: "Clear filters across projects"},
		row{label: "Optional Cairn command", hint: skill},
		row{label: "Command can remember", hint: fmt.Sprintf("Personal saves · %t", s.write)})
}

func (m *Model) editSelection() tea.Cmd {
	s := m.selection
	groups := s.groups()
	switch {
	case m.pos < len(groups):
		group := groups[m.pos]
		title := s.rows()[m.pos].label + " · comma-separated IDs, blank to clear"
		return m.input(title, strings.Join(*group, ", "), func(text string) tea.Cmd {
			*group = nil
			for value := range strings.SplitSeq(text, ",") {
				if value = strings.TrimSpace(value); value != "" {
					*group = append(*group, value)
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
	var body strings.Builder
	for _, r := range s.rows()[:len(s.groups())] {
		fmt.Fprintf(&body, "%s   %s\n", r.label, r.hint)
	}
	body.WriteString(
		"\nOnly matching notes reach this agent, including future matches. Exclusions take priority. Already running sessions can retain notes.",
	)
	prefs, open := m.prefs, m.open
	return m.ask("Change delivery to "+s.provider+"?", body.String(), func() tea.Cmd {
		return m.run("Updating filters", true, func(ctx context.Context) result {
			err := cli.SetProviderFilters(ctx, prefs, open, s.provider, s.filter)
			return result{
				err:   err,
				apply: func(ui *Model) { ui.selection = s; ui.goTo(customise); ui.status = "Saved · " + s.provider },
			}
		})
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
