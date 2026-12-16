package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) searchNotes(query string) tea.Cmd {
	cfg, open := m.prefs.Config, m.open
	return m.run("Loading memories", false, func(ctx context.Context) result {
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		list, err := db.ListAll(ctx)
		return result{err: err, apply: func(ui *Model) { ui.goTo(notes); ui.memories = list; ui.query = query }}
	})
}

func (m *Model) editor(existing bool) tea.Cmd {
	note := models.Memory{Entry: models.Entry{Scope: models.Scope{Project: m.project}}}
	label := "Add memory"
	if existing {
		var ok bool
		note, ok = m.singleNote()
		if !ok {
			return nil
		}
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
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	return m.ask(fmt.Sprintf("Delete revision %d?", note.Revision), note.Content, func() tea.Cmd {
		return m.writeNote(note, "")
	})
}

func (m *Model) writeNote(note models.Memory, value string) tea.Cmd {
	cfg, open := m.prefs.Config, m.open
	tool := m.noteProvider
	return m.run("Saving memory changes", true, func(ctx context.Context) result {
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
		var list []models.Memory
		if tool != "" {
			list, err = db.ListBySource(ctx, note.Scope, tool)
		} else {
			list, err = db.ListAll(ctx)
		}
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

func scopeLabel(scope models.Scope) string {
	if scope.Project == "" {
		return "Personal"
	}
	if scope.Directory != "" {
		return scope.Project + "/" + scope.Directory
	}
	return scope.Project
}

func (m *Model) noteRows() []row {
	type key struct {
		scope models.Scope
		text  string
	}
	groups := map[key]int{}
	var rows []row
	for i, n := range m.memories {
		location := scopeLabel(n.Scope)
		source := n.Source.Tool
		if !m.matches(n.Content + " " + location + " " + source + " " + n.Extensions["native.path"] + " " + n.ID) {
			continue
		}
		k := key{n.Scope, n.Content}
		if idx, ok := groups[k]; ok && !m.expanded {
			rows[idx].copies++
			rows[idx].hint = fmt.Sprintf("%s · %d sources", location, rows[idx].copies)
			continue
		}
		groups[k] = len(rows)
		hint := fmt.Sprintf("%s · %s · revision %d", location, source, n.Revision)
		rows = append(rows, row{label: clean(n.Content), hint: hint, index: i, copies: 1})
	}
	return rows
}

func (m *Model) singleNote() (models.Memory, bool) {
	rows := m.rows()
	if len(rows) == 0 {
		return models.Memory{}, false
	}
	r := rows[m.pos]
	if r.copies > 1 {
		m.status = "Press g to expand sources and choose a single memory"
		return models.Memory{}, false
	}
	return m.memories[r.index], true
}

func (m *Model) inspectNote() tea.Cmd {
	rows := m.rows()
	if len(rows) == 0 {
		return nil
	}
	note := m.memories[rows[m.pos].index]
	var sources []models.Memory
	for _, n := range m.memories {
		if n.Scope == note.Scope && n.Content == note.Content && (!m.expanded || n.ID == note.ID) {
			sources = append(sources, n)
		}
	}
	w := m.workspaceFor("")
	return m.run("Checking portable copies", false, func(ctx context.Context) result {
		status := w.PortableCopies(ctx, sources)
		var b strings.Builder
		fmt.Fprintln(&b, scopeLabel(note.Scope))
		for _, n := range sources {
			fmt.Fprintf(&b, "%s · revision %d · %s\n", n.Source.Tool, n.Revision, copyLabel(status[n.ID]))
			fmt.Fprintf(&b, "%s  %s\n", n.ID, n.Extensions["native.path"])
		}
		return result{apply: func(ui *Model) {
			ui.show("Memory details", b.String()+"\n"+note.Content)
		}}
	})
}

func copyLabel(status cli.CopyStatus) string {
	switch status {
	case cli.CopyAbsent:
		return "No copy in .cairn"
	case cli.CopyCurrent:
		return "Matches .cairn"
	case cli.CopyDifferent:
		return "Differs from .cairn"
	case cli.CopyUnknown:
		return "Cannot verify .cairn copy"
	}
	return "Unknown copy status"
}
