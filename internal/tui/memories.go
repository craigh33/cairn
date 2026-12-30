package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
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
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

func (m *Model) searchNotes(query string) tea.Cmd {
	return m.readNotes("", query, false)
}

func (m *Model) moduleMemories(key string) tea.Cmd {
	return m.readNotes(key, "", false)
}

func (m *Model) readNotes(module, query string, archive bool) tea.Cmd {
	prefs, open := m.prefs, m.open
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
		if module == cli.LocalModule {
			db = nil
		}
		current := memoryList{memories: list, noteModule: module, archive: archive}
		return current.display(ctx, prefs, db, current.searchesSkills(), func(ui *Model) {
			ui.updateLocalCounts(list)
			ui.noteModule = module
			ui.archive = archive
			ui.query = query
		})
	})
}

func (m *Model) updateLocalCounts(notes []models.Memory) {
	i := slices.IndexFunc(m.modules.items, func(item cli.ModuleInfo) bool { return item.Key == cli.LocalModule })
	if i < 0 {
		return
	}
	local := &m.modules.items[i]
	local.Memories, local.Archived = len(notes), 0
	for _, note := range notes {
		if m.delivery[note.ID].Expiry.Withheld {
			local.Archived++
		}
	}
	if m.modules.current.Key == cli.LocalModule {
		m.modules.current = *local
	}
}

func loadedMemories(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	list []models.Memory,
	after func(*Model),
) result {
	current := memoryList{memories: list}
	return current.display(ctx, prefs, db, false, after)
}

func (l *memoryList) searchesSkills() bool {
	return !l.archive && l.noteModule == "" && l.noteProvider == ""
}

func (l *memoryList) display(
	ctx context.Context, prefs config.Settings, db *repository.Notes, withSkills bool, after func(*Model),
) result {
	view, err := l.refreshDelivery(ctx, prefs, db, withSkills)
	if err != nil {
		return result{err: err}
	}
	return result{apply: func(ui *Model) {
		ui.goTo(notes)
		ui.memories, ui.delivery, ui.syncEnabled = l.memories, l.delivery, view.SyncEnabled
		ui.moduleNotes, ui.searchSkills = l.moduleNotes, l.searchSkills
		after(ui)
		if view.SkillsUnavailable && ui.query != "" {
			if ui.status == "" {
				ui.status = "Skills unavailable · Showing memories only"
			} else {
				ui.status += " · Skills unavailable"
			}
		}
	}}
}

func (l *memoryList) refreshDelivery(
	ctx context.Context, prefs config.Settings, db *repository.Notes, withSkills bool,
) (cli.MemoryView, error) {
	// Replace any module rows after the local notes so we use current grants.
	if i := slices.IndexFunc(l.memories, func(n models.Memory) bool { return strings.Contains(n.ID, "/") }); i >= 0 {
		l.memories = slices.Clip(l.memories[:i])
	}
	view, err := cli.ReadMemoryView(ctx, prefs, db, l.memories, withSkills)
	l.delivery, l.searchSkills = view.Delivery, view.Skills
	l.moduleNotes = nil
	if err != nil || db == nil {
		return view, err
	}
	l.moduleNotes = make(map[string]cli.ModuleMemory, len(view.Modules))
	for _, item := range view.Modules {
		note := item.Qualified()
		l.moduleNotes[note.ID] = item
		l.memories = append(l.memories, note)
	}
	return view, nil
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
	if m.area.Value() != note.Content {
		m.status = "Use cairn memory update to preserve formatting"
		if strings.Contains(note.ID, "/") {
			m.status = "Use cairn module correct to preserve formatting"
		}
		return nil
	}
	m.page, m.back, m.prompt = edit, notes, label
	m.submit = func(value string) tea.Cmd {
		if strings.TrimSpace(value) == "" {
			m.status = "Write a note before saving"
			return nil
		}
		if strings.Contains(note.ID, "/") {
			return m.reviewModule(cli.ModuleChange{Action: "correct", Key: note.ID, Text: value})
		}
		sharing, err := cli.ReviewMemorySharing(m.prefs.Config)
		if err != nil {
			m.status = err.Error()
			return nil
		}
		title, detail := "Save private memory?", value
		if sharing.Enabled {
			title = "Save memory for sync?"
			detail = "Saving also copies eligible memories to .cairn."
			if sharing.Recipients != "" {
				detail += "\nConnected agents · " + sharing.Recipients + " · Filters apply"
			}
			detail += "\n\n" + value
		}
		return m.ask(title, detail, func() tea.Cmd { return m.writeNote(note, value, sharing) })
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
	detail := "Remove this memory and its private history here. A portable or source copy can return on a later import or restore.\n\n" + note.Content
	return m.ask("Remove on this machine?", detail, func() tea.Cmd {
		return m.writeNote(note, "", cli.MemorySharing{})
	})
}

func (m *Model) retireNote() tea.Cmd {
	m.returnPage()
	note, ok := m.singleNote()
	if !ok {
		return nil
	}
	prefs, open := m.prefs, m.open
	return m.run("Checking copies and recipients", false, func(ctx context.Context) result {
		plan, err := cli.PrepareRetirement(ctx, prefs, open, note.ID, note.Revision, false)
		return result{err: err, apply: func(ui *Model) {
			ui.ask("Retire from my library?", memoryTitle(note)+"\n"+plan.Summary(), func() tea.Cmd {
				ui.cancelPrompt()
				return ui.applyMemoryChange("Memory retired", plan.Apply)
			})
		}}
	})
}

func (m *Model) applyMemoryChange(message string, apply func(context.Context, cli.OpenStore) error) tea.Cmd {
	prefs, open, query, pos, tool, module := m.prefs, m.open, m.query, m.pos, m.noteProvider, m.noteModule
	withSkills := m.searchesSkills()
	scope := models.Scope{Project: m.project}
	return m.run("Updating memory", true, func(ctx context.Context) result {
		applyErr := apply(ctx, open)
		cfg := prefs.Config
		cfg.ReadOnly = true
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: cmp.Or(applyErr, err)}
		}
		defer db.DB.Close()
		var list []models.Memory
		if tool != "" {
			list, err = db.ListBySource(ctx, scope, tool)
			db = nil
		} else {
			list, err = db.ListAll(ctx)
			if module == cli.LocalModule {
				db = nil
			}
		}
		if err != nil {
			return result{err: cmp.Or(applyErr, err)}
		}
		current := memoryList{memories: list}
		return current.display(ctx, prefs, db, withSkills, func(ui *Model) {
			ui.query, ui.noteProvider, ui.noteModule = query, tool, module
			ui.pos = max(0, min(pos, len(ui.noteRows())-1))
			ui.status = message
			if applyErr != nil {
				ui.status = applyErr.Error()
			}
		})
	})
}

func (m *Model) writeNote(note models.Memory, value string, sharing cli.MemorySharing) tea.Cmd {
	prefs, open := m.prefs, m.open
	tool, query, pos := m.noteProvider, m.query, m.pos
	displayed := m.memoryList
	return m.run("Saving memory changes", true, func(ctx context.Context) result {
		db, err := open(ctx, prefs.Config)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		note.Content = value
		saved, err := sharing.Save(ctx, prefs.Config, db, note, value == "")
		if errors.Is(err, cli.ErrSharingChanged) {
			return displayed.sharingChanged(ctx, prefs, db)
		}
		if err != nil {
			return result{err: err}
		}
		message := "Memory saved"
		if value == "" {
			message = "Memory deleted on this machine"
		}
		if saved.SyncErr != nil {
			message += " · Sync incomplete, refresh to retry"
		}
		var list []models.Memory
		if tool != "" {
			list, err = db.ListBySource(ctx, note.Scope, tool)
			db = nil
		} else {
			list, err = db.ListAll(ctx)
		}
		if err == nil {
			current := memoryList{memories: list}
			next := current.display(ctx, prefs, db, displayed.searchesSkills(), func(ui *Model) {
				ui.query = query
				ui.pos = max(0, min(pos, len(ui.noteRows())-1))
				ui.status = message
			})
			if next.err == nil {
				return next
			}
			err = next.err
		}
		// Never leave a successful write's confirmation open when reloading fails.
		return result{moduleError: err, apply: func(ui *Model) {
			ui.goTo(home)
			ui.status = message + " · Memories unavailable"
		}}
	})
}

// Refresh delivery without navigating away from the unsaved editor.
func (l *memoryList) sharingChanged(ctx context.Context, prefs config.Settings, db *repository.Notes) result {
	// Local and provider views exclude modules.
	if l.moduleNotes == nil {
		db = nil
	}
	view, err := l.refreshDelivery(ctx, prefs, db, l.searchesSkills())
	receivers, filters, enabled := cli.SyncSettings(prefs)
	return result{moduleError: err, apply: func(ui *Model) {
		ui.cancelPrompt()
		ui.receivers, ui.savedFilters, ui.syncEnabled = receivers, filters, enabled
		ui.memoryList = *l
		ui.pos = max(0, min(ui.pos, len(ui.memoryRows())-1))
		ui.status = "Sharing changed · Press Ctrl+S to review the draft again"
		if err != nil {
			ui.status = "Sharing changed · Modules unavailable · Press Ctrl+S to review again"
		} else if view.SkillsUnavailable && ui.query != "" {
			ui.status = "Sharing changed · Skills unavailable · Press Ctrl+S to review again"
		}
	}}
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

func (m *Model) inModule(id string) bool {
	if m.delivery[id].Expiry.Withheld != m.archive {
		return false
	}
	if m.noteModule == "" {
		return true
	}
	module, ok := m.moduleNotes[id]
	if m.noteModule == cli.LocalModule {
		return !ok && !strings.Contains(id, "/")
	}
	return ok && m.noteModule == module.Module
}

func (m *Model) noteRows() []row {
	type key struct {
		scope models.Scope
		text  string
	}
	groups := map[key]int{}
	var rows []row
	for i, n := range m.memories {
		if !m.inModule(n.ID) {
			continue
		}
		location := scopeLabel(n.Scope)
		source := n.Source.Tool
		d := m.delivery[n.ID]
		if !m.matches(
			strings.Join(
				[]string{
					n.Content,
					location,
					source,
					n.Extensions["native.path"],
					n.ID,
					strings.Join(d.Active, " "),
					strings.Join(d.Ready, " "),
					strings.Join(d.Deferred, " "),
				},
				" ",
			),
		) {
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

func (m *Model) memoryRows() []row {
	switch m.page {
	case expiryPage:
		return m.expiryRows()
	case memoryActions:
		return m.memoryActionRows()
	case memoryHistory:
		return m.revisionRows()
	case revisionOptions:
		return m.revisionActions()
	}
	rows := m.noteRows()
	if m.archive {
		return rows
	}
	switch {
	case m.query != "" && m.searchesSkills():
		for _, skill := range m.searchSkills {
			if m.matches(skill.Key + " " + skill.Entry.Path + " " + strings.Join(skill.Installed, " ")) {
				rows = append(
					rows,
					row{
						label: "Skill · " + path.Base(skill.Entry.Path),
						hint:  skill.Key,
						open:  func() tea.Cmd { m.showSkill(skill); return nil },
					},
				)
			}
		}
	case m.query == "" && m.noteProvider == "" && (m.noteModule == cli.LocalModule || m.noteModule == ""):
		hint := scopeLabel(models.Scope{Project: m.project})
		if len(rows) == 0 {
			hint = "No notes yet · " + hint
		}
		rows = append(rows, row{label: "Add memory", hint: hint, open: func() tea.Cmd { return m.editor(false) }})
	}
	return rows
}

func (m *Model) memoryActionRows() []row {
	if m.actionGroup {
		return []row{{label: "Expand sources", open: func() tea.Cmd { m.returnPage(); return m.noteKey("g") }}}
	}
	if m.archive {
		return []row{
			{label: expiryPage, open: m.openExpiry},
			{label: "History", open: m.openMemoryHistory},
			{label: "Retire from my library", open: m.retireNote},
		}
	}
	editLabel, deleteLabel, shareLabel := "Edit memory", "Remove on this machine", "Share a copy"
	if m.actionExternal {
		editLabel, deleteLabel, shareLabel = "Correct privately", "Exclude", "Copy to Local"
	}
	rows := []row{
		{label: editLabel, open: func() tea.Cmd { m.returnPage(); return m.editor(true) }},
		{label: shareLabel, open: func() tea.Cmd { m.returnPage(); return m.chooseDestination() }},
		{label: "Suggest a project preference", open: func() tea.Cmd { m.returnPage(); return m.suggestMemory() }},
		{label: "History", hint: "Compare or restore revisions", open: m.openMemoryHistory},
		{
			label: "Manage sharing", hint: "All memories · Agents and delivery",
			open: func() tea.Cmd { m.returnPage(); return m.openAgents() },
		},
		{label: deleteLabel, open: func() tea.Cmd { m.returnPage(); return m.removeNote() }},
	}
	if m.actionOwned {
		rows = append(rows, row{label: expiryPage, hint: "Set or change the end condition", open: m.openExpiry})
		rows = append(rows, row{label: "Retire from my library", hint: "All synced machines", open: m.retireNote})
	}
	return rows
}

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
	if d.Expiry.Reason != "" {
		meta = d.Expiry.Reason + " · " + meta
	}
	if d.Pending {
		meta = "Module change pending review · " + meta
	}
	if agents := deliveryLabel(d, false); agents != "" {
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
	content := strings.ReplaceAll(note.Content, "\r\n", "\n")
	if !strings.HasPrefix(content, "---\n") {
		return note.Content
	}
	head, err := agentskills.Frontmatter([]byte(content))
	fallback := strings.TrimSuffix(path.Base(note.Path), ".md")
	if err != nil {
		return fallback
	}
	var fields struct{ Name, Description string }
	if yaml.Unmarshal(head, &fields) == nil {
		if title := cmp.Or(strings.TrimSpace(fields.Description), strings.TrimSpace(fields.Name)); title != "" {
			return title
		}
	}
	_, body, _ := strings.Cut(content, "\n---\n")
	line, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	return cmp.Or(strings.TrimSpace(strings.TrimLeft(line, "#")), fallback)
}

func deliveryLabel(d cli.MemoryDelivery, detail bool) string {
	var labels []string
	separator, sent, ready, deferred := " · ", "", "", ""
	if detail {
		separator = "\n"
		sent = " · startup hook response"
		ready = " · awaiting a new session\nCheck hook trust in the waiting agents and start a new session."
		deferred = " · last startup byte limit\nOpen Agents, choose the agent and review Startup context."
	}
	if len(d.Active) > 0 {
		labels = append(labels, "Sent to "+strings.Join(d.Active, ", ")+sent)
	}
	if len(d.Ready) > 0 {
		labels = append(labels, "Ready for "+strings.Join(d.Ready, ", ")+ready)
	}
	if len(d.Deferred) > 0 {
		labels = append(labels, "Deferred for "+strings.Join(d.Deferred, ", ")+deferred)
	}
	return strings.Join(labels, separator)
}

func (m *Model) singleNote() (models.Memory, bool) {
	rows := m.rows()
	if m.pos >= len(rows) || rows[m.pos].open != nil {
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
	if m.pos >= len(rows) {
		return nil
	}
	if rows[m.pos].open != nil {
		return m.openPage()
	}
	note := m.memories[rows[m.pos].index]
	var sources, local []models.Memory
	var modules []cli.ModuleMemory
	for _, n := range m.memories {
		if !m.inModule(n.ID) || n.Scope != note.Scope || n.Content != note.Content || m.expanded && n.ID != note.ID {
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
		delivery := cli.MemoryDeliveries(ctx, prefs, local, modules...)
		var b strings.Builder
		fmt.Fprintln(&b, scopeLabel(note.Scope))
		describeSources(&b, sources, delivery)
		return result{apply: func(ui *Model) {
			maps.Copy(ui.delivery, delivery)
			// Expiry and delivery filters can move or hide the inspected row.
			rows := ui.noteRows()
			pos := slices.IndexFunc(rows, func(r row) bool {
				current := ui.memories[r.index]
				return current.ID == note.ID && current.Revision == note.Revision
			})
			if pos < 0 {
				ui.pos = max(0, min(ui.pos, len(rows)-1))
				ui.show("Memory no longer in this list", b.String()+"\n"+note.Content)
				return
			}
			ui.pos = pos
			ui.actionGroup = len(sources) > 1
			ui.actionExternal = len(modules) > 0
			ui.actionOwned = len(modules) == 0 && note.Source.Tool != obsidian.Tool
			ui.show(memoryDetails, b.String()+"\nChanges apply to new sessions.\n\n"+note.Content)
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
	sources []models.Memory,
	delivery map[string]cli.MemoryDelivery,
) {
	for _, n := range sources {
		d := delivery[n.ID]
		fmt.Fprintf(b, "Source %s · revision %d\n", n.Source.Tool, n.Revision)
		if n.Expiry != nil {
			fmt.Fprintln(b, expiryLabel(*n.Expiry)+" · "+d.Expiry.Reason)
		}
		if i := strings.LastIndexByte(n.ID, '/'); i >= 0 {
			fmt.Fprintf(b, "Module %s · Local snapshot\n", n.ID[:i])
			if d.Pending {
				fmt.Fprintln(b, "Change pending review · Source & updates")
			}
		} else {
			fmt.Fprintf(b, "Stored locally · %s\n", copyLabel(d.Copy))
		}
		if status := deliveryLabel(d, true); status != "" {
			fmt.Fprintln(b, status)
		}
		for _, blocked := range d.Withheld {
			fmt.Fprintf(b, "%s · Withheld · %s · %s\n", blocked.Tool, blocked.Reason, memoryAction(blocked))
		}
		fmt.Fprintf(b, "%s  %s\n", n.ID, n.Extensions["native.path"])
	}
}

func memoryAction(blocked cli.MemoryExclusion) string {
	switch blocked.Action {
	case cli.ActionFilters:
		return "Agents → " + agentName(blocked.Tool) + " → Memory filters"
	case cli.ActionAccess:
		return "Review access in Agents → " + agentName(blocked.Tool)
	case cli.ActionModule:
		return "Open the module to review sharing or updates"
	default:
		if strings.HasPrefix(blocked.Reason, "Private") {
			return "Check the original restrictions"
		}
		return "Sync now or review memory conflicts"
	}
}
