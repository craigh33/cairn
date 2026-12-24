package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	memoryHistory   = "Memory history"
	revisionOptions = "Revision actions"
)

func (m *Model) openMemoryHistory() tea.Cmd {
	m.returnPage()
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	prefs, open := m.prefs, m.open
	return m.run("Reading memory history", false, func(ctx context.Context) result {
		h, err := cli.ReadMemoryHistory(ctx, prefs, open, note.ID)
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(memoryHistory)
			ui.revisions = h
		}}
	})
}

func (m *Model) revisionRows() []row {
	versions := m.revisions.Revisions
	rows := make([]row, 0, len(versions)+1)
	for i, r := range versions {
		label := r.Summary()
		if i == 0 {
			label = "Current · " + label
		}
		rows = append(rows, row{label: label, open: func() tea.Cmd {
			if len(versions) == 1 {
				m.status = "No earlier revisions retained"
				return nil
			}
			m.revisionIndex = i
			m.goTo(revisionOptions)
			return nil
		}})
	}
	if len(versions) > 1 {
		rows = append(rows, row{label: "Clear previous versions", hint: "Keep current memory",
			open: func() tea.Cmd { return m.reviewRevision(0) }})
	}
	return rows
}

func (m *Model) revisionActions() []row {
	h, open := m.revisions, m.open
	selected := h.Revisions[m.revisionIndex].Version
	var rows []row
	for _, r := range h.Revisions {
		if r.Version == selected {
			continue
		}
		rows = append(rows, row{label: "Compare with " + r.Summary(), open: func() tea.Cmd {
			return m.run("Comparing versions", false, func(ctx context.Context) result {
				from, to := min(selected, r.Version), max(selected, r.Version)
				diff, err := h.Diff(ctx, open, from, to)
				return result{err: err, apply: func(ui *Model) {
					ui.show(fmt.Sprintf("Changes · v%d to v%d", from, to), diff)
				}}
			})
		}})
	}
	if m.revisionIndex > 0 {
		rows = append(rows, row{label: fmt.Sprintf("Restore v%d as a new version", selected),
			open: func() tea.Cmd { return m.reviewRevision(selected) }})
	}
	return rows
}

func (m *Model) reviewRevision(version int64) tea.Cmd {
	h, open := m.revisions, m.open
	return m.run("Reviewing history", false, func(ctx context.Context) result {
		plan, err := h.Review(ctx, open, version)
		return result{err: err, apply: func(ui *Model) {
			title := "Restore memory?"
			if plan.Clear {
				title = "Clear previous versions?"
			}
			ui.ask(title, plan.Summary(), func() tea.Cmd { return ui.applyRevision(plan) })
		}}
	})
}

func (m *Model) applyRevision(plan cli.RevisionPlan) tea.Cmd {
	m.cancelPrompt()
	m.returnPage()
	if m.page == memoryHistory {
		m.returnPage()
	}
	prefs, open, filter, pos, tool := m.prefs, m.open, m.query, m.pos, m.noteProvider
	scope := models.Scope{Project: m.project}
	return m.run("Updating memory history", true, func(ctx context.Context) result {
		if err := plan.Apply(ctx, open); err != nil {
			return result{err: err}
		}
		cfg := prefs.Config
		cfg.ReadOnly = true
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		var list []models.Memory
		if tool != "" {
			list, err = db.ListBySource(ctx, scope, tool)
			db = nil
		} else {
			list, err = db.ListAll(ctx)
		}
		if err != nil {
			return result{err: err}
		}
		return loadedMemories(ctx, prefs, db, list, func(ui *Model) {
			ui.query, ui.noteProvider = filter, tool
			ui.pos = max(0, min(pos, len(ui.noteRows())-1))
			ui.status = "Memory restored"
			if plan.Clear {
				ui.status = "Previous versions cleared"
			}
		})
	})
}
