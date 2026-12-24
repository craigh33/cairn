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
	prefs, open := m.prefs, m.open
	prefs.Config.ReadOnly = true
	scope := models.Scope{Project: m.project}
	return m.run("Loading memories", false, func(ctx context.Context) result {
		db, err := open(ctx, prefs.Config)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		list, err := db.ListBySource(ctx, scope, tool)
		if err != nil {
			return result{err: err}
		}
		if len(list) == 0 {
			return result{apply: func(ui *Model) {
				ui.saved[tool] = 0
				ui.status = "No saved notes here for " + tool
			}}
		}
		return loadedMemories(ctx, prefs, nil, list, func(ui *Model) { ui.noteProvider = tool })
	})
}

func (m *Model) libraryTitle() string {
	title := m.page
	if m.page == notes {
		switch {
		case m.archive:
			title = archivePage + " · Local"
		case m.noteModule == cli.LocalModule:
			title += " · local · Your writable notes"
		case m.noteModule != "":
			title += " · " + m.noteModule
		case m.noteProvider != "":
			title += " · " + m.noteProvider
		case m.query == "":
			return "Memories · All projects and personal"
		}
	}
	if m.query != "" {
		title += " / " + m.query
	}
	return title
}
