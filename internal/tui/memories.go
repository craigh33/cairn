package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) loadNotes() tea.Cmd {
	scope := models.Scope{Project: m.project}
	cfg, open := m.prefs.Config, m.open
	return m.run(false, func(ctx context.Context) result {
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		list, err := service.NewMemories(db).Search(ctx, scope, "")
		return result{err: err, apply: func(ui *Model) { ui.goTo(notes); ui.memories = list }}
	})
}

func (m *Model) editor(existing bool) tea.Cmd {
	note := models.Memory{Entry: models.Entry{Scope: models.Scope{Project: m.project}}}
	label := "Add memory"
	if existing {
		rows := m.rows()
		if len(rows) == 0 {
			return nil
		}
		note = m.memories[rows[m.pos].index]
		label = "Edit memory"
	}
	m.page, m.back, m.prompt = edit, notes, label
	m.area = textarea.New()
	m.area.Prompt = "  "
	m.area.MaxHeight = 0
	m.area.ShowLineNumbers = false
	m.area.Placeholder = "Write a private note…"
	m.resize()
	m.area.SetValue(note.Content)
	m.submit = func(value string) tea.Cmd {
		if strings.TrimSpace(value) == "" {
			m.status = "Write a note before saving"
			return nil
		}
		return m.ask("Save private memory?", value, func() tea.Cmd { return m.writeNote(note, value) })
	}
	return m.area.Focus()
}

func (m *Model) removeNote() tea.Cmd {
	rows := m.rows()
	if len(rows) == 0 {
		return nil
	}
	note := m.memories[rows[m.pos].index]
	return m.ask(fmt.Sprintf("Delete revision %d?", note.Revision), note.Content, func() tea.Cmd {
		return m.writeNote(note, "")
	})
}

func (m *Model) writeNote(note models.Memory, value string) tea.Cmd {
	cfg, open := m.prefs.Config, m.open
	return m.run(true, func(ctx context.Context) result {
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		svc := service.NewMemories(db)
		switch {
		case value == "":
			err = db.Delete(ctx, note.ID, note.Revision)
		case note.ID == "":
			_, err = svc.Add(ctx, note.Scope, value)
		default:
			_, err = svc.Update(ctx, note.ID, note.Revision, value)
		}
		if err != nil {
			return result{err: err}
		}
		list, err := svc.Search(ctx, note.Scope, "")
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(notes)
			ui.memories = list
			ui.status = "Memory saved"
			if value == "" {
				ui.status = "Memory deleted"
			}
		}}
	})
}
