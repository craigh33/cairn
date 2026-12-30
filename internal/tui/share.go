package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
)

const portable = ".cairn"
const shareCurrent = "Already up to date"

func (m *Model) chooseDestination() tea.Cmd {
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	if strings.Contains(note.ID, "/") {
		return m.reviewModule(cli.ModuleChange{Action: "copy", Key: note.ID})
	}
	m.shareNote, m.sharePos = note, m.pos
	connection, err := cli.OpenVault()
	if err != nil {
		connection = cli.VaultPlan{}
	}
	m.shareVault = connection
	m.page, m.pos, m.status = share, 0, scopeLabel(note.Scope)+" · Choose how to use this note"
	return nil
}

func (m *Model) shareDestination() tea.Cmd {
	tool := portable
	if m.page == guidance {
		tool = m.prefs.Enabled()[m.pos]
	} else if m.pos > 0 {
		return m.previewVaultPublication()
	}
	w := m.workspaceFor(tool)
	project := m.shareNote.Scope.Project
	if project == "" {
		w.Project, w.Repo = "", ""
	}
	if tool == portable || project == "" || w.Project == project && w.Repo != "" {
		return m.previewShare(w)
	}
	w.Project = project
	return m.repositoryDirectory(w, "Preview "+agentName(tool)+" instructions", func(dest cli.Workspace) tea.Cmd {
		m.page = m.back
		return m.previewShare(dest)
	})
}

func (m *Model) repositoryDirectory(w cli.Workspace, purpose string, submit func(cli.Workspace) tea.Cmd) tea.Cmd {
	var dir string
	if current, err := (cli.Workspace{Root: w.Root}).AdoptionScope(); err == nil && current.Project == w.Project {
		dir = current.Repo
	}
	m.detail = purpose
	return m.input("Repository directory for "+w.Project, dir, func(dir string) tea.Cmd {
		if strings.HasPrefix(dir, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				m.status = "Enter an absolute path"
				return nil
			}
			dir = filepath.Join(home, dir[2:])
		}
		if !filepath.IsAbs(dir) {
			m.status = "Enter an absolute path or use ~/"
			return nil
		}
		w.Repo = filepath.Clean(dir)
		if _, err := w.ManagedRoot(); err != nil {
			m.status = err.Error()
			return nil
		}
		return submit(w)
	})
}

func (m *Model) repositoryEntry() string {
	return m.detail + "\nEnter the project root path.\nExample · ~/Repos/my-project\n" + m.field.View()
}

func (m *Model) previewShare(w cli.Workspace) tea.Cmd {
	note, open, prefs := m.shareNote, m.open, m.prefs
	return m.run("Preparing a preview", false, func(ctx context.Context) result {
		cfg := prefs.Config
		cfg.ReadOnly = w.Tool != portable
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		if w.Tool != portable {
			export, previewErr := w.ShareMemory(ctx, db, note)
			if conflict, ok := errors.AsType[*cli.EditedGuidanceError](previewErr); ok {
				return result{apply: func(ui *Model) { ui.show("Edited guidance", conflict.Diff) }}
			}
			return result{err: previewErr, apply: func(ui *Model) {
				if !export.Changed() {
					ui.status = shareCurrent
					return
				}
				name := agentName(w.Tool)
				title, status := "Write active guidance for "+name+"?", "Saved to "+name+" instructions"
				if len(export.Files()) == 0 {
					title, status = "Confirm existing guidance for "+name+"?", "Existing guidance confirmed"
				}
				ui.ask(title, export.Details(), func() tea.Cmd {
					return ui.applyShare(status, export.Apply)
				})
			}}
		}
		plan, err := w.PreparePortable(ctx, db, note)
		return result{err: err, apply: func(ui *Model) { ui.confirmShare(w, plan, note) }}
	})
}

func (m *Model) confirmShare(w cli.Workspace, plan cli.Review, note models.Memory) {
	prefs := m.prefs
	files := plan.Files()
	if len(files) == 0 {
		m.status = shareCurrent
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s\n%s\n", scopeLabel(note.Scope), agentName(w.Tool), plan.Destination)
	b.WriteString("Your dotfiles can share this memory. Connected providers can receive it on startup.\n")
	for _, file := range files {
		appendChange(&b, plan, file)
	}
	m.ask("Copy private memory to .cairn?", b.String(), func() tea.Cmd {
		status := "Saved to " + filepath.Join(plan.Destination, files[0].Path)
		return m.applyShare(status, func(ctx context.Context, db *repository.Notes) error {
			current, err := db.Get(ctx, note.ID)
			if err != nil || !reflect.DeepEqual(current, note) {
				return errors.New("memory changed, cancel and reopen Memories")
			}
			if err = plan.ApplyContext(ctx); err != nil {
				return err
			}
			if err = db.ConfirmPortable(ctx, w.Root, note); err != nil {
				return err
			}
			return cli.SyncAfterSave(ctx, prefs.Config, db)
		})
	})
}

func (m *Model) applyShare(status string, apply func(context.Context, *repository.Notes) error) tea.Cmd {
	open, prefs, list := m.open, m.prefs, m.memories
	tool := m.noteProvider
	return m.run("Sharing the reviewed copy", true, func(ctx context.Context) result {
		current, err := config.ReadSettings("")
		if err != nil || current.StorageID() != prefs.StorageID() {
			return result{err: errors.New("storage changed, reopen Memories")}
		}
		db, err := open(ctx, prefs.Config)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		if err = apply(ctx, db); err != nil {
			return result{err: err}
		}
		if tool != "" {
			db = nil
		}
		return loadedMemories(ctx, prefs, db, list, func(ui *Model) { ui.status = status })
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
				ui.status = shareCurrent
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
					next.noteResults = nil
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

func (m *Model) shareFooter() string {
	if len(m.prefs.Enabled()) == 0 {
		return "Enter Preview  g Sync  Esc Back"
	}
	if m.width < narrow {
		return "Enter  g Sync  e Instructions"
	}
	return "Enter Preview  g Sync to providers  e Export as instructions  Esc Back"
}
