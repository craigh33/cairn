package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func providerInventory(
	ctx context.Context,
	w cli.Workspace,
	prefs config.Settings,
	open cli.OpenStore,
) (discoveryState, error) {
	sources, err := w.Detect(ctx, prefs.Enabled())
	state := discoveryState{sources: sources, results: map[string]inventoryResult{}}
	if err != nil || open == nil {
		return state, err
	}
	// A private store failure must not block a portable scan or look like an empty store.
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return state, ctx.Err()
	}
	defer db.DB.Close()
	counts, err := db.SourceCounts(ctx, models.Scope{Project: w.Project})
	if err == nil {
		state.saved = counts
	}
	return state, ctx.Err()
}

func (m *Model) providerNotes(tool string) tea.Cmd {
	if m.saved == nil {
		m.status = "Cannot read private store · r Retry"
		return nil
	}
	if m.saved[tool] == 0 {
		m.status = "No saved notes here for " + tool
		return nil
	}
	cfg, open := m.prefs.Config, m.open
	cfg.ReadOnly = true
	scope := models.Scope{Project: m.project}
	return m.run("Loading memories", false, func(ctx context.Context) result {
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		list, err := db.ListBySource(ctx, scope, tool)
		return result{err: err, apply: func(ui *Model) {
			if len(list) == 0 {
				ui.saved[tool] = 0
				ui.status = "No saved notes here for " + tool
				return
			}
			ui.goTo(notes)
			ui.noteProvider, ui.memories = tool, list
		}}
	})
}

func (m *Model) libraryTitle() string {
	title := m.page
	if m.page == notes {
		if m.noteProvider != "" {
			title += " · " + m.noteProvider
		} else if m.query == "" {
			return "Memories · All projects and personal"
		}
	}
	if m.query != "" {
		title += " / " + m.query
	}
	return title
}
