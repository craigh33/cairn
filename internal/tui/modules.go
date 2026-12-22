package tui

import (
	"cmp"
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	disableAction    = "disable"
	modulesPage      = "Modules"
	connectModules   = "Connect these modules?"
	cataloguePage    = "Choose modules"
	moduleRecipients = "Module recipients"
	pendingPage      = "Module changes"
)

type moduleState struct {
	descriptions map[string]string
	selections   map[string]models.ModuleSelection
	pos          int
	items        []cli.ModuleInfo
	available    []string
	source       cli.SourceOptions
	current      cli.ModuleInfo
}

func (m *Model) openModules() tea.Cmd {
	open, prefs := m.open, m.prefs
	return m.run("Checking local modules", false, func(ctx context.Context) result {
		items, err := cli.Modules(ctx, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(modulesPage)
			ui.modules = moduleState{items: items}
		}}
	})
}

func (m *Model) moduleRows() []row {
	var rows []row
	switch m.page {
	case cataloguePage:
		skills := map[bool]string{false: "skills off", true: "skills on"}
		for _, id := range m.modules.available {
			choice := m.modules.selections[id]
			hint := m.modules.descriptions[id]
			if m.selected[id] || choice.Skills || !slices.Equal(choice.Providers, m.modules.source.Providers) {
				hint = cmp.Or(strings.Join(choice.Providers, ", "), "private") + " · " + skills[choice.Skills]
			}
			rows = append(rows, row{label: mark(m.selected[id]) + id, hint: hint})
		}
	case moduleRecipients:
		for _, tool := range config.Providers() {
			hint := "Needs sync approval"
			if slices.Contains(m.receivers, tool) {
				hint = "Connected"
			}
			rows = append(rows, row{label: mark(slices.Contains(m.choices, tool)) + tool, hint: hint})
		}
	case pendingPage:
		for _, id := range m.modules.current.Pending {
			rows = append(rows, row{label: id, hint: "Review before sharing"})
		}
	default:
		for _, item := range m.modules.items {
			rows = append(rows, row{label: item.Key, hint: strings.TrimPrefix(item.Summary(), item.Key+" · ")})
			if item.Writable {
				rows = append(rows, row{label: "Add repository", hint: "Choose one or more modules"})
			}
		}
	}
	return rows
}

func (m *Model) moduleKey(key string) tea.Cmd {
	switch m.page {
	case cataloguePage, moduleRecipients:
		return m.catalogueKey(key)
	case pendingPage:
		action := map[string]string{keyEnter: "accept", "m": "keep", "c": "copy"}[key]
		if action != "" && len(m.modules.current.Pending) > 0 {
			return m.reviewModule(
				cli.ModuleChange{Action: action, Key: m.modules.current.Key + "/" + m.modules.current.Pending[m.pos]},
			)
		}
		return nil
	}
	switch {
	case key == "g":
		return m.openSync()
	case key == "l" && m.pos == 0:
		return m.syncKey("l")
	case key == "a" || key == keyEnter && m.pos == 1:
		return m.input("Git address or local repository", "", func(repo string) tea.Cmd {
			m.page = modulesPage
			return m.readSource(cli.SourceOptions{Repo: strings.TrimSpace(repo), Providers: m.receivers})
		})
	case key == keyEnter && m.pos == 0:
		return m.searchNotes("")
	case m.pos < 2:
		return nil
	}
	item := m.modules.items[m.pos-1]
	if key == keyEnter {
		if len(item.Pending) == 0 {
			m.show(item.Key, item.Summary()+"\n"+item.Commit+"\n\nSearch Memories for "+item.Key+"/")
			return nil
		}
		m.modules.current = item
		m.goTo(pendingPage)
		return nil
	}
	action := map[string]string{"p": "pause", "d": "remove", "r": "rollback", keySpace: disableAction, " ": disableAction}[key]
	if action == disableAction && item.Status == "disabled" {
		action = "enable"
	}
	if action == "pause" && item.Status == "paused" {
		action = "resume"
	}
	if action != "" {
		return m.reviewModule(cli.ModuleChange{Action: action, Key: item.Key})
	}
	return nil
}

func (m *Model) catalogueKey(key string) tea.Cmd {
	s := &m.modules
	if m.page == moduleRecipients {
		switch key {
		case " ", keySpace:
			m.toggleProvider()
			m.status = "Leave all unchecked for private search"
		case keyEnter:
			id := s.available[s.pos]
			choice := s.selections[id]
			choice.Providers = m.choices
			s.selections[id] = choice
			m.page, m.pos, m.status = cataloguePage, s.pos, ""
		}
		return nil
	}
	if len(s.available) == 0 {
		return nil
	}
	id := s.available[m.pos]
	choice := s.selections[id]
	switch key {
	case " ", keySpace:
		m.selected[id] = !m.selected[id]
		m.status = ""
	case "s":
		choice.Skills = !choice.Skills
		s.selections[id] = choice
		m.status = ""
	case "t":
		s.pos, m.pos, m.page = m.pos, 0, moduleRecipients
		m.choices = slices.Clone(choice.Providers)
		m.status = "Leave all unchecked for private search"
	case "f":
		return m.input(
			"Follow branch or pin tag / commit · blank for default",
			s.source.Ref,
			func(value string) tea.Cmd {
				m.page = cataloguePage
				s.source.Ref = strings.TrimSpace(value)
				return m.readSource(s.source)
			},
		)
	case keyEnter:
		opts := s.source
		opts.Selections = make(map[string]models.ModuleSelection)
		for _, name := range s.available {
			if m.selected[name] {
				opts.Modules = append(opts.Modules, name)
				opts.Selections[name] = s.selections[name]
			}
		}
		if len(opts.Modules) == 0 {
			m.status = "Select modules with Space"
			return nil
		}
		return m.readSource(opts)
	}
	return nil
}

func (m *Model) readSource(options cli.SourceOptions) tea.Cmd {
	prefs, open := m.prefs, m.open
	return m.run("Reviewing catalogue", false, func(ctx context.Context) result {
		plan, err := cli.PrepareSource(ctx, prefs, open, options)
		return result{err: err, apply: func(ui *Model) {
			if len(options.Modules) == 0 {
				ui.goTo(cataloguePage)
				ui.modules.available = plan.Available
				ui.modules.descriptions = plan.Descriptions
				ui.modules.source = options
				ui.modules.selections = plan.Saved
				for _, id := range plan.Available {
					if _, saved := plan.Saved[id]; saved {
						continue
					}
					ui.modules.selections[id] = models.ModuleSelection{
						ID:        id,
						Enabled:   true,
						Providers: options.Providers,
					}
				}
				ui.status = "Choose modules with Space · s toggles skills"
				return
			}
			summary, _, _ := strings.Cut(plan.Summary(), "\nConfirm this review")
			ui.ask(connectModules, summary, func() tea.Cmd { return ui.applyModule(plan.Apply) })
		}}
	})
}

func (m *Model) reviewModule(change cli.ModuleChange) tea.Cmd {
	prefs, open := m.prefs, m.open
	return m.run("Reviewing module", false, func(ctx context.Context) result {
		plan, err := change.Review(ctx, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			summary, _, _ := strings.Cut(plan.Summary(), "\nConfirm with")
			ui.ask("Apply this module change?", summary, func() tea.Cmd { return ui.applyModule(plan.Apply) })
		}}
	})
}

func (m *Model) applyModule(apply func(context.Context, cli.OpenStore) error) tea.Cmd {
	open := m.open
	return m.run("Updating modules", true, func(ctx context.Context) result {
		if err := apply(ctx, open); err != nil {
			return result{err: err}
		}
		return refreshed(ctx, "Modules updated · u Manage · / Search", cli.SyncReport{})
	})
}
