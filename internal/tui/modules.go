package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const (
	disableAction = "disable"
	modulesPage   = "Modules"
	cataloguePage = "Choose modules"
	pendingPage   = "Module changes"
)

type moduleState struct {
	descriptions map[string]string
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
		for _, id := range m.modules.available {
			rows = append(rows, row{label: mark(m.selected[id]) + id, hint: m.modules.descriptions[id]})
		}
	case pendingPage:
		for _, id := range m.modules.current.Pending {
			rows = append(rows, row{label: id, hint: "Review before sharing"})
		}
	default:
		rows = append(
			rows,
			row{label: "Add repository", hint: "Choose one or more modules"},
			row{label: "local", hint: "Your memories · writable"},
		)
		for _, item := range m.modules.items {
			rows = append(rows, row{label: item.Key, hint: strings.TrimPrefix(item.Summary(), item.Key+" · ")})
		}
	}
	return rows
}

func (m *Model) moduleKey(key string) tea.Cmd {
	if m.page == cataloguePage {
		return m.catalogueKey(key)
	}
	if m.page == pendingPage {
		action := map[string]string{keyEnter: "accept", "m": "keep", "c": "copy"}[key]
		if action != "" && len(m.modules.current.Pending) > 0 {
			return m.reviewModule(
				cli.ModuleChange{Action: action, Key: m.modules.current.Key + "/" + m.modules.current.Pending[m.pos]},
			)
		}
		return nil
	}
	if key == "a" || key == keyEnter && m.pos == 0 {
		return m.input("Git address or local repository", "", func(repo string) tea.Cmd {
			m.page = modulesPage
			return m.readSource(cli.SourceOptions{Repo: strings.TrimSpace(repo), Providers: m.receivers})
		})
	}
	if m.pos < 2 {
		if key == keyEnter {
			return m.searchNotes("")
		}
		return nil
	}
	item := m.modules.items[m.pos-2]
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
	switch key {
	case " ", keySpace:
		if len(s.available) > 0 {
			id := s.available[m.pos]
			m.selected[id] = !m.selected[id]
		}
	case "s":
		s.source.Skills = !s.source.Skills
	case "t":
		return m.input(
			"Recipient names, comma-separated · blank for private",
			strings.Join(s.source.Providers, ","),
			func(value string) tea.Cmd {
				m.page = cataloguePage
				s.source.Providers = nil
				for v := range strings.SplitSeq(value, ",") {
					if v = strings.TrimSpace(v); v != "" {
						s.source.Providers = append(s.source.Providers, v)
					}
				}
				return nil
			},
		)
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
		for _, id := range s.available {
			if m.selected[id] {
				opts.Modules = append(opts.Modules, id)
			}
		}
		if len(opts.Modules) == 0 {
			m.status = "Select modules with Space"
			return nil
		}
		return m.readSource(opts)
	}
	m.status = fmt.Sprintf("Skills %t · Recipients %s", s.source.Skills, strings.Join(s.source.Providers, ", "))
	return nil
}

func (m *Model) readSource(options cli.SourceOptions) tea.Cmd {
	prefs := m.prefs
	return m.run("Reviewing catalogue", false, func(ctx context.Context) result {
		plan, err := cli.PrepareSource(ctx, prefs, options)
		return result{err: err, apply: func(ui *Model) {
			if len(options.Modules) == 0 {
				ui.goTo(cataloguePage)
				ui.modules.available = plan.Available
				ui.modules.descriptions = plan.Descriptions
				ui.modules.source = options
				ui.status = "Skills off · Choose modules with Space"
				return
			}
			summary, _, _ := strings.Cut(plan.Summary(), "\nConfirm this review")
			ui.ask("Connect these modules?", summary, func() tea.Cmd { return ui.applyModule(plan.Apply) })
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
