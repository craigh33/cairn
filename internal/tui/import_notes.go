package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const topicKey = "claude-topics"

// A private preview interleaves labels with literal Markdown. Keep the byte
// ranges so resizing never has to infer which lines came from a file.
type noteBody struct{ start, end int }

type noteSource struct {
	bodies  []noteBody
	path    string
	topics  bool
	states  map[string]service.PrivateNoteStatus
	retired map[string]models.Retirement
}

func (m *Model) findTopics() tea.Cmd {
	if topics := m.topicSource(); topics.action == "" {
		m.status = topics.status
		return nil
	}
	if !slices.Contains(m.prefs.Enabled(), claudeName) {
		m.providerPicker(settings)
		m.status = "Auto on · Pick for manual review"
		return nil
	}
	w := m.workspaceFor(claudeName)
	if w.Project == "" {
		return m.providerKey("p")
	}
	return m.run("Locating Claude memories", false, func(_ context.Context) result {
		path, err := w.TopicRoot()
		return result{apply: func(ui *Model) {
			label := "Confirm Claude Code memory directory for " + w.Project
			if err != nil || path == "" {
				label = "Choose Claude Code memory directory for " + w.Project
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
	if p.Tool == manualSource && m.page == providers {
		return m.openSource()
	}
	if p.Tool == topicKey {
		if !slices.Contains(m.prefs.Enabled(), claudeName) {
			return m.findTopics()
		}
		return m.chooseFile(claudeName)
	}
	if p.NeedsProject {
		if len(m.groups) > 0 {
			m.status = reviewImportsFirst
			return nil
		}
		m.status = "Press p to choose a project first"
		return nil
	}
	return m.chooseFile(p.Tool)
}

func (m *Model) chooseFile(tool string) tea.Cmd {
	label := "Reviewed .md file for " + agentName(tool)
	if tool == manualSource {
		label = "Markdown file · Absolute path or ~/"
	}
	return m.chooseNote(m.workspaceFor(tool), label+" · "+m.scopeName(), "", false)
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
		return m.scanNotes(w, noteSource{path: filepath.Clean(value), topics: topics})
	})
}

func (m *Model) scanNotes(w cli.Workspace, src noteSource) tea.Cmd {
	cfg, open := m.prefs.Config, m.open
	cfg.ReadOnly = true
	return m.run("Reading memory sources", false, func(ctx context.Context) result {
		r := src.read(ctx, w)
		if r.err != nil {
			return result{err: r.err}
		}
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		if src.topics {
			src.retired, err = cli.KnownRetirements(ctx, db, w.Root)
			if err != nil {
				return result{err: err}
			}
			scope := models.Scope{Project: w.Project}
			src.states, err = service.NewMemories(db).WithRetirements(src.retired).InspectNotes(ctx, scope, r.items)
		} else {
			id := r.items[0].ID
			plan, check := w.PrepareSelection(ctx, db, r.items, []string{id}, src.path)
			state := service.NoteNew
			switch {
			case errors.Is(check, cli.ErrPrivateEditKept):
				state = service.NoteUnchanged
				r.warnings = check.Error()
			case check != nil:
				// A file may need to go through the existing history review.
				state = service.NoteConflict
				r.warnings = check.Error()
			case plan.Unchanged > 0:
				state = service.NoteUnchanged
			case plan.PossibleDuplicates > 0:
				state = service.NoteDuplicate
			}
			src.states = map[string]service.PrivateNoteStatus{id: state}
		}
		return result{err: err, apply: func(ui *Model) {
			if src.topics {
				ui.results[topicKey] = r
			}
			ui.openInventory(w, r, src)
		}}
	})
}

func (src *noteSource) read(ctx context.Context, w cli.Workspace) inventoryResult {
	if !src.topics {
		items, err := w.ReviewedFile(src.path)
		return inventoryResult{items: items, err: err}
	}
	var warnings strings.Builder
	items, err := w.Topics(ctx, src.path, &warnings)
	return inventoryResult{items: items, warnings: warnings.String(), err: err}
}

func (m *Model) previewNotes() tea.Cmd {
	var ids []string
	for _, item := range m.items {
		if m.selected[item.ID] {
			ids = append(ids, item.ID)
		}
	}
	src := m.sourceNote
	group, err := m.workspace.GroupImport(m.prefs, m.items, ids, src.path, src.topics)
	if err != nil {
		m.status = err.Error()
		return nil
	}
	return m.previewPrivate(group, false)
}

func (m *Model) previewPrivate(group cli.ImportGroup, keep bool) tea.Cmd {
	open := m.open
	return m.run("Checking for duplicates", false, func(ctx context.Context) result {
		plan, err := group.Preview(ctx, open, keep)
		if err != nil && !errors.Is(err, cli.ErrPrivateEditKept) {
			list, e := group.FileConflicts(ctx, open)
			if e == nil && len(list) > 0 {
				return result{apply: func(ui *Model) { ui.showConflicts(list) }}
			}
		}
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) { ui.reviewNotes(group, plan) }}
	})
}

func (m *Model) reviewNotes(group cli.ImportGroup, plan cli.GroupReview) {
	detail := m.noteReviewDetail(plan, group.Items())
	if plan.New == 0 && plan.Duplicates == 0 {
		m.show("Already up to date", detail)
		return
	}
	title := "Save private memories?"
	if plan.SyncNotice != "" {
		title = "Save memories for sync?"
	}
	if plan.New == 0 {
		title = "Skip duplicate memories?"
	}
	m.ask(title, detail, func() tea.Cmd {
		status := fmt.Sprintf("%d imported · %d unchanged · %d skipped", plan.New, plan.Unchanged, plan.Skipped)
		if plan.New == 0 {
			m.cancelPrompt()
			m.status = status
			return nil
		}
		return m.saveNotes(plan, status)
	})
	if plan.Duplicates > 0 {
		m.toggleDuplicates = func() tea.Cmd {
			m.cancelPrompt()
			return m.previewPrivate(group, plan.Skipped > 0)
		}
	}
}

func (m *Model) saveNotes(plan cli.GroupReview, status string) tea.Cmd {
	prefs, open := m.prefs, m.open
	prefs.Config.ReadOnly = true
	return m.run("Importing private memories", true, func(ctx context.Context) result {
		syncErr := plan.Save(ctx, open)
		if syncErr != nil && !errors.Is(syncErr, cli.ErrImportSync) {
			return retryNotes(syncErr)
		}
		finish := func(ui *Model) {
			ui.status = status
			if plan.SyncNotice != "" {
				ui.savedSyncIssue(syncErr, false, "")
			}
		}
		db, err := open(ctx, prefs.Config)
		var list []models.Memory
		if err == nil {
			defer db.DB.Close()
			list, err = db.ListAll(ctx)
		}
		if err == nil {
			next := loadedMemories(ctx, prefs, db, list, func(ui *Model) {
				ui.focusImported(plan.FirstPrivateNote())
				finish(ui)
			})
			if next.err == nil {
				return next
			}
		}
		// A failed list or delivery reload must never re-open the committed import.
		return result{apply: func(ui *Model) {
			ui.goTo(home)
			status += " · Open Memories to refresh"
			finish(ui)
		}}
	})
}

func retryNotes(err error) result {
	return result{apply: func(ui *Model) {
		ui.cancelPrompt()
		ui.status = "s Rescan · " + err.Error()
	}}
}

func (m *Model) focusImported(first models.Memory) {
	for i, r := range m.noteRows() {
		note := m.memories[r.index]
		if note.ID == first.ID || (!m.expanded && note.Scope == first.Scope && note.Content == first.Content) {
			m.pos = i
			return
		}
	}
}
