package tui

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

const portable = ".cairn"

func (m *Model) chooseDestination() tea.Cmd {
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	m.shareNote, m.sharePos = note, m.pos
	connection, err := cli.OpenVault()
	if err != nil {
		connection = cli.VaultPlan{}
	}
	m.shareVault = connection
	m.page, m.pos, m.status = share, 0, scopeLabel(note.Scope)+" · Choose a destination to preview"
	return nil
}

func (m *Model) shareDestination() tea.Cmd {
	tool := m.rows()[m.pos].label
	if tool == vaultPage {
		return m.previewVaultPublication()
	}
	w := m.workspaceFor(tool)
	project := m.shareNote.Scope.Project
	if project == "" {
		w.Project, w.Repo = "", ""
	}
	if tool == portable || w.Project == project {
		return m.previewShare(w)
	}
	w.Project = project
	return m.input("Repository directory for "+project, "", func(dir string) tea.Cmd {
		if !filepath.IsAbs(dir) {
			m.status = "Enter an absolute repository path"
			return nil
		}
		w.Repo = filepath.Clean(dir)
		m.page = share
		return m.previewShare(w)
	})
}

func (m *Model) previewShare(w cli.Workspace) tea.Cmd {
	note, open, cfg := m.shareNote, m.open, m.prefs.Config
	return m.run("Preparing a preview", false, func(ctx context.Context) result {
		var plan cli.Review
		var err error
		var warning string
		if w.Tool == portable {
			db, openErr := open(ctx, cfg)
			if openErr != nil {
				return result{err: openErr}
			}
			defer db.DB.Close()
			plan, err = w.PreparePortable(ctx, db, note)
			warning = "This inactive copy can be shared by your dotfiles repository."
		} else {
			plan, warning, err = w.ShareMemory(ctx, note)
		}
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) { ui.confirmShare(w, plan, note, warning) }}
	})
}

func (m *Model) confirmShare(w cli.Workspace, plan cli.Review, note models.Memory, warning string) {
	files := plan.Files()
	if len(files) == 0 {
		m.status = "Already up to date"
		return
	}
	title := "Write active guidance for " + w.Tool + "?"
	if w.Tool == portable {
		title = "Copy private memory to .cairn?"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s\n%s\n%s\n", scopeLabel(note.Scope), w.Tool, plan.Destination, warning)
	for _, file := range files {
		appendChange(&b, plan, file)
	}
	m.ask(title, b.String(), func() tea.Cmd {
		open, cfg := m.open, m.prefs.Config
		return m.run("Sharing the reviewed copy", true, func(ctx context.Context) result {
			db, err := open(ctx, cfg)
			if err != nil {
				return result{err: err}
			}
			defer db.DB.Close()
			current, err := db.Get(ctx, note.ID)
			if err != nil || !reflect.DeepEqual(current, note) {
				return result{err: errors.New("memory changed, cancel and reopen Memories")}
			}
			if err = plan.Apply(); err != nil {
				return result{err: err}
			}
			if w.Tool == portable {
				if err = db.ConfirmPortable(ctx, w.Root, note); err != nil {
					return result{err: err}
				}
			}
			return result{apply: func(ui *Model) {
				ui.goTo(notes)
				ui.status = "Saved to " + filepath.Join(plan.Destination, files[0].Path)
			}}
		})
	})
}

func (m *Model) previewVaultPublication() tea.Cmd {
	connection, note, open := m.shareVault, m.shareNote, m.open
	return m.run("Preparing Obsidian preview", false, func(ctx context.Context) result {
		pub, err := connection.PreparePublication(ctx, open, note.ID, &note)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			if !pub.Changed() {
				ui.status = "Already up to date"
				return
			}
			ui.ask("Publish to Obsidian?", pub.Details(), func() tea.Cmd {
				return ui.publishVault(pub)
			})
		}}
	})
}

func (m *Model) publishVault(pub cli.VaultPublication) tea.Cmd {
	open := m.open
	return m.run("Publishing to Obsidian", true, func(ctx context.Context) result {
		if err := pub.Apply(ctx, open); err != nil {
			return result{err: err}
		}
		saved, err := pub.SavedNote(ctx, open)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(next *Model) {
			for i := range next.memories {
				if next.memories[i].ID == saved.ID {
					next.memories[i] = saved
					break
				}
			}
			next.goTo(notes)
			next.status = "Published to Obsidian"
		}}
	})
}

func shareHint(name string) string {
	switch name {
	case vaultPage:
		return "Markdown note"
	case portable:
		return "Portable memory"
	case "cursor":
		return "Project guidance only"
	default:
		return "Active guidance"
	}
}
