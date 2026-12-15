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
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const topicKey = "claude-topics"

type noteSource struct {
	path   string
	topics bool
}

func (m *Model) findTopics() tea.Cmd {
	w := m.workspaceFor(m.sources[m.pos].Tool)
	if w.Tool != claudeName {
		m.status = "Use f for a reviewed Markdown file"
		return nil
	}
	if w.Project == "" {
		m.status = "Press p to choose a project for Claude topics"
		return nil
	}
	return m.run("Locating Claude memories", false, func(_ context.Context) result {
		path, err := w.TopicRoot()
		return result{apply: func(ui *Model) {
			label := "Confirm Claude memory directory for " + w.Project
			if err != nil || path == "" {
				label = "Choose Claude memory directory for " + w.Project
			}
			ui.chooseNote(w, label, path, true)
			if err != nil {
				ui.status = err.Error()
			}
		}}
	})
}

func (m *Model) reviewedFile() tea.Cmd {
	index := m.pos
	if m.page == scan {
		index = m.sourcePos
	}
	p := m.sources[index]
	if p.NeedsProject {
		m.status = "Press p to choose a project first"
		return nil
	}
	return m.chooseNote(m.workspaceFor(p.Tool), "Reviewed .md file for "+p.Tool+" · "+m.scopeName(), "", false)
}

func (m *Model) chooseNote(w cli.Workspace, label, path string, topics bool) tea.Cmd {
	return m.input(label, path, func(value string) tea.Cmd {
		if strings.HasPrefix(value, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				m.status = "Enter an absolute path"
				return nil
			}
			value = filepath.Join(home, value[2:])
		}
		if !filepath.IsAbs(value) {
			m.status = "Enter an absolute path or use ~/"
			return nil
		}
		src := noteSource{path: filepath.Clean(value), topics: topics}
		return m.run("Reading memory sources", false, func(ctx context.Context) result {
			r := src.read(ctx, w)
			if r.err != nil {
				return result{err: r.err}
			}
			return result{apply: func(ui *Model) {
				if topics {
					ui.results[topicKey] = r
				}
				ui.openInventory(w, r, src)
			}}
		})
	})
}

func (src noteSource) read(ctx context.Context, w cli.Workspace) inventoryResult {
	if !src.topics {
		items, err := w.ReviewedFile(src.path)
		return inventoryResult{items: items, err: err}
	}
	var warnings strings.Builder
	items, err := w.Topics(ctx, src.path, &warnings)
	return inventoryResult{items: items, warnings: warnings.String(), err: err}
}

func (m *Model) previewNotes() tea.Cmd {
	w, items, src := m.workspace, m.items, m.sourceNote
	cfg, open := m.prefs.Config, m.open
	var ids []string
	for _, item := range items {
		if m.selected[item.ID] {
			ids = append(ids, item.ID)
		}
	}
	return m.run("Checking for duplicates", false, func(ctx context.Context) result {
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		plan, err := w.PrepareSelection(ctx, db, items, ids, src.file())
		if err != nil && !src.topics && src.path != "" && len(ids) == 1 {
			file := cli.ReviewedInput{Path: src.path, Tool: w.Tool, Project: w.Project}
			list, e := cli.Conflicts(ctx, open, file)
			if e == nil && len(list) > 0 {
				return result{apply: func(ui *Model) { ui.showConflicts(list) }}
			}
		}
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) { ui.reviewNotes(plan, src, w, items, ids) }}
	})
}

func (m *Model) reviewNotes(
	plan cli.NoteReview,
	src noteSource,
	w cli.Workspace,
	items []models.Artifact,
	ids []string,
) {
	var detail strings.Builder
	fmt.Fprintf(
		&detail,
		"%s · %s · Private Memories\n%d new · %d unchanged\n",
		w.Tool,
		m.scopeName(),
		len(plan.Notes),
		plan.Unchanged,
	)
	if plan.PossibleDuplicates > 0 {
		fmt.Fprintf(
			&detail,
			"\n%d potential duplicates. Confirm to keep both or Esc to change selection.\n",
			plan.PossibleDuplicates,
		)
	}
	detail.WriteString("Notes stay inactive. No portable copy will be created.\n")
	for _, note := range plan.Notes {
		label := note.Extensions["native.path"]
		if label == "" {
			label = note.Path
		}
		fmt.Fprintf(&detail, "\n── %s ──\n%s\n", label, note.Content)
	}
	if len(plan.Notes) == 0 {
		m.show("Already up to date", detail.String())
		return
	}
	cfg, open := m.prefs.Config, m.open
	m.ask("Save private memories?", detail.String(), func() tea.Cmd {
		return m.run("Importing private memories", true, func(ctx context.Context) result {
			if err := src.recheck(ctx, w, items, ids); err != nil {
				return result{err: err}
			}
			db, err := open(ctx, cfg)
			if err != nil {
				return result{err: err}
			}
			defer db.DB.Close()
			err = plan.SaveSelection(ctx, db, src.file(), true)
			if err != nil {
				return result{err: err}
			}
			list, err := db.ListAll(ctx)
			if err != nil {
				return result{err: errors.New("notes saved, reopen Memories to refresh")}
			}
			return result{apply: func(ui *Model) {
				ui.goTo(notes)
				ui.memories = list
				ui.status = fmt.Sprintf("%d imported · %d unchanged", len(plan.Notes), plan.Unchanged)
			}}
		})
	})
}

func (src noteSource) recheck(ctx context.Context, w cli.Workspace, items []models.Artifact, ids []string) error {
	r := src.read(ctx, w)
	if r.err != nil {
		return r.err
	}
	before, err := service.Select(items, ids)
	if err != nil {
		return err
	}
	after, err := service.Select(r.items, ids)
	if err != nil || !reflect.DeepEqual(before, after) {
		return errors.New("source changed, cancel and scan again")
	}
	return nil
}

func (src noteSource) file() string {
	if src.topics {
		return ""
	}
	return src.path
}
