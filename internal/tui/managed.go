package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	managed      = "Managed files"
	destinations = "Choose destinations"
)

func (m *Model) managedFiles() tea.Cmd {
	w := m.workspaceFor("")
	return m.run("Reading managed files", false, func(ctx context.Context) result { return managedList(ctx, w, "") })
}

func managedList(ctx context.Context, w cli.Workspace, status string) result {
	items, err := w.Inventory(ctx)
	if err != nil {
		return result{err: err}
	}
	items = slices.DeleteFunc(items, func(i models.Artifact) bool { return i.Kind == models.Note })
	return result{apply: func(ui *Model) {
		if len(items) == 0 {
			ui.show(managed, "No configuration yet. Press Esc then a to adopt your existing agent files.")
			return
		}
		pos := 0
		if ui.page == compareItems {
			pos = slices.IndexFunc(items, func(item models.Artifact) bool {
				return cli.LocalModule+"/"+item.ID == ui.agents.difference.ID
			})
			if pos < 0 {
				ui.status = "The skill has changed · Refresh the comparison"
				return
			}
		}
		ui.goTo(managed)
		ui.items, ui.pos = items, pos
		ui.status = status
	}}
}

func (m *Model) managedRows() []row {
	rows := make([]row, 0, len(m.items))
	for i, item := range m.items {
		name := scopeLabel(item.Scope) + " · " + artifactLabel(item)
		tools := strings.Join(cli.Destinations(item), ", ")
		if tools == "" {
			tools = "Detached"
		}
		if m.width < narrow {
			name += " → " + tools
		}
		rows = append(rows, row{label: name, hint: tools, index: i})
	}
	return rows
}

func (m *Model) managedKey(key string) tea.Cmd {
	item := m.items[m.pos]
	switch key {
	case "r":
		return m.reviewScope(item.Scope.Project)
	case "d":
		m.sharePos = m.pos
		m.goTo(destinations)
		m.choices = cli.Destinations(item)
		m.status = "Clear all to detach. Existing agent files stay in place."
	case "e":
		return m.editGuidance(item)
	}
	return nil
}

func (m *Model) editGuidance(item models.Artifact) tea.Cmd {
	if item.Kind != models.Guidance || len(item.Files) != 1 || service.Sensitive(item.Files[0]) {
		m.status = "Edit the portable source in " + item.Path
		return nil
	}
	m.area = textarea.New()
	m.area.Prompt = "  "
	m.area.MaxHeight = 0
	m.area.CharLimit = 0
	m.area.ShowLineNumbers = false
	m.resize()
	m.area.SetValue(string(item.Files[0].Data))
	if m.area.Value() != string(item.Files[0].Data) {
		m.status = "Edit the original formatting in " + item.Path
		return nil
	}
	m.page, m.back, m.prompt = edit, managed, "Edit "+item.Path
	m.submit = func(value string) tea.Cmd { return m.previewConfig(item, cli.Destinations(item), []byte(value)) }
	return m.area.Focus()
}

func (m *Model) previewConfig(item models.Artifact, tools []string, data []byte) tea.Cmd {
	w := cli.Workspace{Root: m.prefs.Config.Root, Project: item.Scope.Project}
	return m.run("Preparing the portable diff", false, func(ctx context.Context) result {
		plan, err := w.ChangeConfiguration(ctx, item, tools, data)
		if err != nil {
			return result{err: err}
		}
		var b strings.Builder
		fmt.Fprintf(&b, "%s\nOnly .cairn will change. Review provider updates separately with r.\n", item.Path)
		for _, file := range plan.Files() {
			appendChange(&b, plan, file)
		}
		return result{apply: func(ui *Model) {
			ui.ask("Save portable configuration?", b.String(), func() tea.Cmd {
				return ui.run("Saving configuration", true, func(ctx context.Context) result {
					if err := plan.Apply(); err != nil {
						return result{err: err}
					}
					return managedList(ctx, w, "Saved to .cairn · r Review provider updates")
				})
			})
		}}
	})
}

func (m *Model) reviewScope(project string) tea.Cmd {
	w := cli.Workspace{Root: m.prefs.Config.Root, Project: project}
	if project == "" {
		return m.previewUpdates(w)
	}
	if project == m.project && m.repo != "" {
		w.Repo = m.repo
		return m.previewUpdates(w)
	}
	return m.repositoryDirectory(w, "Review provider file updates", func(w cli.Workspace) tea.Cmd {
		prefs := m.prefs
		if err := prefs.Change(config.ProjectKey, project+"="+w.Repo); err != nil {
			m.status = err.Error()
			return nil
		}
		return m.ask(
			"Remember this project locally?",
			project+"\n"+w.Repo+"\n\nThis replaces the current project selection. Provider writes need a separate review.",
			func() tea.Cmd {
				return m.run("Saving project and checking files", true, func(ctx context.Context) result {
					return bindProject(ctx, w, prefs)
				})
			},
		)
	})
}

func (m *Model) previewUpdates(w cli.Workspace) tea.Cmd {
	return m.run("Comparing provider files", false, func(ctx context.Context) result { return updatesFor(ctx, w) })
}

func updatesFor(ctx context.Context, w cli.Workspace) result {
	plan, err := w.Pending(ctx)
	if err != nil {
		return result{err: err}
	}
	detail := updateDetail(w, plan)
	return result{apply: func(ui *Model) {
		if !plan.NeedsApproval() {
			ui.show("Provider status", detail)
			return
		}
		title := "Approve matching files?"
		if len(plan.Files()) > 0 {
			title = "Apply " + countLabel(len(plan.Files()), "active file") + "?"
		}
		ui.ask(title, detail, func() tea.Cmd {
			return ui.run("Updating provider files", true, func(ctx context.Context) result {
				if err := plan.Apply(); err != nil {
					return result{err: err}
				}
				return managedList(ctx, w, "Approved · "+countLabel(len(plan.Files()), "file")+" written")
			})
		})
	}}
}

func updateDetail(w cli.Workspace, plan cli.Updates) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s\n", scopeLabel(models.Scope{Project: w.Project}), plan.Destination)
	if plan.NeedsApproval() {
		b.WriteString(
			"Active configuration for this scope. Other agents may read shared paths.\nRecord matching files locally for future comparisons.\n",
		)
	} else {
		b.WriteString("No eligible updates.\n")
	}
	for _, name := range plan.Matches {
		fmt.Fprintln(&b, name)
	}
	for _, msg := range plan.Notices {
		fmt.Fprintln(&b, "Skipped · "+msg)
	}
	for _, f := range plan.Files() {
		appendChange(&b, plan.Review, f)
	}
	return b.String()
}

func bindProject(ctx context.Context, w cli.Workspace, prefs config.Settings) result {
	if err := prefs.Save(config.ProjectKey); err != nil {
		return result{err: err}
	}
	saved, err := config.ReadSettings("")
	if err != nil {
		return result{err: err}
	}
	next := updatesFor(ctx, w)
	return result{apply: func(ui *Model) {
		ui.project, ui.repo, ui.prefs = saved.Machine.Project, saved.Machine.Repository, saved
		ui.page = managed
		if next.err != nil {
			ui.status = next.err.Error()
			return
		}
		next.apply(ui)
	}}
}
