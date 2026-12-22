package tui

import (
	"cmp"
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"
	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) searchNotes(query string) tea.Cmd {
	prefs, open := m.prefs, m.open
	local := m.page == modulesPage || m.localNotes
	return m.run("Loading memories", false, func(ctx context.Context) result {
		db, err := open(ctx, prefs.Config)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		list, err := db.ListAll(ctx)
		if err != nil {
			return result{err: err}
		}
		if local {
			return loadedMemories(ctx, prefs, nil, list, func(ui *Model) {
				ui.localNotes = true
				ui.query = query
			})
		}
		return loadedMemories(ctx, prefs, db, list, func(ui *Model) { ui.query = query })
	})
}

func loadedMemories(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	list []models.Memory,
	after func(*Model),
) result {
	// Sharing reuses the displayed list, including the previous module rows.
	if i := slices.IndexFunc(list, func(n models.Memory) bool { return strings.Contains(n.ID, "/") }); i >= 0 {
		list = slices.Clip(list[:i])
	}
	var moduleNotes map[string]cli.ModuleMemory
	delivery := cli.MemoryDeliveries(ctx, prefs, list)
	if db != nil {
		items, err := cli.LibraryModules(ctx, prefs, db)
		if err != nil {
			return result{err: err}
		}
		maps.Copy(delivery, cli.ModuleDeliveries(prefs, items))
		moduleNotes = make(map[string]cli.ModuleMemory, len(items))
		for _, item := range items {
			note := item.Qualified()
			moduleNotes[note.ID] = item
			list = append(list, note)
		}
	}
	enabled := cli.ProviderSyncEnabled(prefs)
	return result{apply: func(ui *Model) {
		ui.goTo(notes)
		ui.memories, ui.delivery, ui.syncEnabled = list, delivery, enabled
		ui.moduleNotes = moduleNotes
		after(ui)
	}}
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
		if strings.Contains(note.ID, "/") {
			label = "Private correction"
		}
	}
	m.page, m.back, m.prompt = edit, notes, label
	m.area = textarea.New()
	m.area.Prompt = "  "
	m.area.MaxHeight = 0
	m.area.ShowLineNumbers = false
	m.area.Placeholder = "Write a private note…"
	if m.syncEnabled {
		m.area.Placeholder = "Write a memory to sync…"
	}
	m.resize()
	m.area.SetValue(note.Content)
	m.submit = func(value string) tea.Cmd {
		if strings.TrimSpace(value) == "" {
			m.status = "Write a note before saving"
			return nil
		}
		if strings.Contains(note.ID, "/") {
			return m.reviewModule(cli.ModuleChange{Action: "correct", Key: note.ID, Text: value})
		}
		title, detail := "Save private memory?", value
		if m.syncEnabled {
			title = "Save memory for sync?"
			detail = "Saving also copies eligible memories to .cairn.\n\n" + value
		}
		return m.ask(title, detail, func() tea.Cmd { return m.writeNote(note, value) })
	}
	return m.area.Focus()
}

func (m *Model) removeNote() tea.Cmd {
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	if strings.Contains(note.ID, "/") {
		return m.reviewModule(cli.ModuleChange{Action: "exclude", Key: note.ID})
	}
	return m.ask(fmt.Sprintf("Delete revision %d?", note.Revision), note.Content, func() tea.Cmd {
		return m.writeNote(note, "")
	})
}

func (m *Model) writeNote(note models.Memory, value string) tea.Cmd {
	prefs, open := m.prefs, m.open
	tool := m.noteProvider
	return m.run("Saving memory changes", true, func(ctx context.Context) result {
		db, err := open(ctx, prefs.Config)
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
		syncErr := cli.SyncAfterSave(ctx, prefs.Config, db)
		var list []models.Memory
		if tool != "" {
			list, err = db.ListBySource(ctx, note.Scope, tool)
		} else {
			list, err = db.ListAll(ctx)
		}
		if err != nil {
			return result{err: err}
		}
		return loadedMemories(ctx, prefs, db, list, func(ui *Model) {
			ui.status = "Memory saved"
			if value == "" {
				ui.status = "Memory deleted"
			}
			if syncErr != nil {
				ui.status += " · Sync incomplete, refresh to retry"
			}
		})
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
		if m.localNotes && strings.Contains(n.ID, "/") {
			continue
		}
		location := scopeLabel(n.Scope)
		source := n.Source.Tool
		if !m.matches(n.Content + " " + location + " " + source + " " + n.Extensions["native.path"] + " " + n.ID) {
			continue
		}
		k := key{n.Scope, n.Content}
		if idx, ok := groups[k]; ok && !m.expanded {
			rows[idx].copies++
			rows[idx].hint = location
			continue
		}
		groups[k] = len(rows)
		hint := fmt.Sprintf("%s · revision %d", location, n.Revision)
		rows = append(rows, row{label: n.Content, hint: hint, index: i, copies: 1})
	}
	return rows
}

const wideMemories = 120

func (m *Model) memoryRow(r row) (row, string) {
	note := m.memories[r.index]
	r.label = memoryTitle(note)
	d := m.delivery[note.ID]
	storage := "Private"
	if d.Copy == cli.CopyCurrent {
		storage = "Private + .cairn"
	}
	if strings.Contains(note.ID, "/") {
		storage = "Module " + note.ID[:strings.LastIndex(note.ID, "/")]
	}
	meta := "Source " + note.Source.Tool + " · " + storage
	if agents := deliveryLabel(d); agents != "" {
		if m.width < narrow {
			meta = agents + " · " + meta
		} else {
			meta += " · " + agents
		}
	}
	if r.copies > 1 {
		meta = fmt.Sprintf("%d sources · g Expand for destinations", r.copies)
	}
	if m.width >= wideMemories {
		r.hint = meta + " · " + r.hint
		return r, ""
	}
	if m.width < narrow {
		meta += " · " + r.hint
	}
	return r, meta
}

func memoryTitle(note models.Memory) string {
	if note.Source.Tool != claudeName || !strings.HasPrefix(note.Content, "---") {
		return note.Content
	}
	head, err := agentskills.Frontmatter([]byte(note.Content))
	var fields struct{ Name, Description string }
	if err != nil || yaml.Unmarshal(head, &fields) != nil {
		return note.Content
	}
	return cmp.Or(strings.TrimSpace(fields.Description), strings.TrimSpace(fields.Name), note.Content)
}

func deliveryLabel(d cli.MemoryDelivery) string {
	var labels []string
	if len(d.Active) > 0 {
		labels = append(labels, "Active in "+strings.Join(d.Active, ", "))
	}
	if len(d.Ready) > 0 {
		labels = append(labels, "Ready for "+strings.Join(d.Ready, ", "))
	}
	return strings.Join(labels, " · ")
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
	var sources, local []models.Memory
	var modules []cli.ModuleMemory
	for _, n := range m.memories {
		if n.Scope != note.Scope || n.Content != note.Content || m.expanded && n.ID != note.ID {
			continue
		}
		sources = append(sources, n)
		if item, ok := m.moduleNotes[n.ID]; ok {
			modules = append(modules, item)
		} else {
			local = append(local, n)
		}
	}
	prefs := m.prefs
	return m.run("Checking memory delivery", false, func(ctx context.Context) result {
		delivery := make(map[string]cli.MemoryDelivery, len(sources))
		if len(local) > 0 {
			maps.Copy(delivery, cli.MemoryDeliveries(ctx, prefs, local))
		}
		if len(modules) > 0 {
			maps.Copy(delivery, cli.ModuleDeliveries(prefs, modules))
		}
		var b strings.Builder
		fmt.Fprintln(&b, scopeLabel(note.Scope))
		describeSources(&b, prefs, sources, delivery)
		return result{apply: func(ui *Model) {
			maps.Copy(ui.delivery, delivery)
			ui.show("Memory details", b.String()+"\nChanges apply to new sessions.\n\n"+note.Content)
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

func describeSources(
	b *strings.Builder,
	prefs config.Settings,
	sources []models.Memory,
	delivery map[string]cli.MemoryDelivery,
) {
	tools := cli.SyncProviders(prefs)
	for _, n := range sources {
		d := delivery[n.ID]
		fmt.Fprintf(b, "Source %s · revision %d\n", n.Source.Tool, n.Revision)
		if i := strings.LastIndexByte(n.ID, '/'); i >= 0 {
			fmt.Fprintf(b, "Module %s · Local snapshot\n", n.ID[:i])
		} else {
			fmt.Fprintf(b, "Stored locally · %s\n", copyLabel(d.Copy))
		}
		if len(d.Active) > 0 {
			fmt.Fprintf(b, "Active in %s · sent as startup memory\n", strings.Join(d.Active, ", "))
		}
		if len(d.Ready) > 0 {
			fmt.Fprintf(b, "Ready for %s · awaiting a new session\n", strings.Join(d.Ready, ", "))
		}
		for _, tool := range tools {
			if !slices.Contains(d.Active, tool) && !slices.Contains(d.Ready, tool) {
				fmt.Fprintf(b, "%s · Withheld · g Check filters, scope and sync status\n", tool)
			}
		}
		fmt.Fprintf(b, "%s  %s\n", n.ID, n.Extensions["native.path"])
	}
}
