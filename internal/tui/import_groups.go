package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	importGroups       = "Review imports"
	groupPreview       = "Approve one import"
	privateDestination = "Private Memories"
	libraryDestination = "Portable Library"
)

type importCounts struct {
	saved, unchanged, skipped  int
	pending, conflicts, failed int
}

func (c importCounts) plus(other importCounts) importCounts {
	c.saved += other.saved
	c.unchanged += other.unchanged
	c.skipped += other.skipped
	c.pending += other.pending
	c.conflicts += other.conflicts
	c.failed += other.failed
	return c
}

type importSelection struct {
	importCounts

	group   cli.ImportGroup
	tool    string
	private bool
	count   int
	done    bool
}

func (m *Model) importTotals() string {
	byDestination := make(map[string]importCounts)
	maps.Copy(byDestination, m.completedImports)
	for _, g := range m.groups {
		if !g.done {
			destination := g.destination()
			byDestination[destination] = byDestination[destination].plus(g.importCounts)
		}
	}
	var sections []string
	for _, destination := range []string{libraryDestination, privateDestination} {
		if c, ok := byDestination[destination]; ok {
			total := c.saved + c.unchanged + c.skipped + c.pending + c.conflicts + c.failed
			sections = append(sections, fmt.Sprintf(
				"%s · %s\n%d saved · %d unchanged\n%d skipped · %d pending\n%s · %d failed",
				destination,
				countLabel(total, "item"),
				c.saved,
				c.unchanged,
				c.skipped,
				c.pending,
				countLabel(c.conflicts, "conflict"),
				c.failed,
			))
		}
	}
	return strings.Join(sections, "\n\n")
}

func (m *Model) queueSelection(open bool) tea.Cmd {
	if m.workspace.Tool == manualSource {
		if open && !m.pendingImports() {
			return m.transfer()
		}
		m.status = "Press r to review this file"
		return nil
	}
	var ids []string
	for _, item := range m.items {
		if m.selected[item.ID] {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		m.status = "Select items with Space first"
		return nil
	}
	src := m.sourceNote
	group, err := m.workspace.GroupImport(m.prefs, m.items, ids, src.path, src.topics)
	if err != nil {
		m.status = err.Error()
		return nil
	}
	selection := importSelection{
		group: group, tool: m.workspace.Tool, private: src.path != "", count: len(ids),
		importCounts: importCounts{pending: len(ids)},
	}
	m.groups = append(m.groups, selection)
	slices.SortStableFunc(m.groups, func(a, b importSelection) int {
		return strings.Compare(a.destination(), b.destination())
	})
	m.returnToProviders()
	if open {
		m.openGroups()
	} else {
		m.status = fmt.Sprintf("%d added · b Review imports or choose another source", len(ids))
	}
	return nil
}

func (m *Model) openGroups() {
	if len(m.groups) == 0 {
		m.status = "Scan a source and press b to add selected items"
		return
	}
	m.goTo(importGroups)
	if index := slices.IndexFunc(m.groups, func(g importSelection) bool { return !g.done }); index >= 0 {
		m.pos = index
	}
}

func (g importSelection) destination() string {
	if g.private {
		return privateDestination
	}
	return libraryDestination
}

func (g importSelection) outcome() string {
	switch {
	case g.done:
		return fmt.Sprintf("%d saved · %d unchanged · %d skipped", g.saved, g.unchanged, g.skipped)
	case g.conflicts > 0:
		return countLabel(g.conflicts, "conflict") + " · Enter to retry"
	case g.failed > 0:
		return fmt.Sprintf("%d failed · Enter to retry", g.failed)
	default:
		return countLabel(g.count, "item") + " · Review"
	}
}

func (m *Model) importRows() []row {
	rows := make([]row, 0, len(m.groups))
	for i, g := range m.groups {
		label := g.destination() + " · " + agentName(g.tool)
		if m.width < narrow {
			label = agentName(g.tool) + " · " + g.destination()
			if g.done {
				label = "✓ " + label
			}
		}
		rows = append(rows, row{label: label, hint: g.outcome(), index: i})
	}
	return rows
}

func (m *Model) pendingImports() bool {
	return slices.ContainsFunc(m.groups, func(group importSelection) bool { return !group.done })
}

func (m *Model) importKey(key string) tea.Cmd {
	g := m.groups[m.pos]
	switch key {
	case "t":
		m.status = ""
		m.show("Import totals", m.importTotals())
	case "x":
		m.groups = slices.Delete(m.groups, m.pos, m.pos+1)
		if len(m.groups) == 0 {
			m.returnToProviders()
		} else {
			m.pos = min(m.pos, len(m.groups)-1)
			m.status = ""
		}
	case keyEnter, "r":
		if g.done && m.pendingImports() {
			m.status = "Review or remove the remaining imports before leaving"
			return nil
		}
		if g.done && g.private {
			return m.searchNotes("")
		}
		if g.done {
			return m.inventory()
		}
		return m.previewGroup(false)
	}
	return nil
}

func (m *Model) previewGroup(keep bool) tea.Cmd {
	g, open := m.groups[m.pos], m.open
	return m.run("Checking selected items", false, func(ctx context.Context) result {
		plan, err := g.group.Preview(ctx, open, keep)
		// The direct import reports a retained edit on its scan screen.
		// Here it is an unchanged item in the group's read-only preview.
		if err != nil && !errors.Is(err, cli.ErrPrivateEditKept) {
			return groupFailed(g, plan, err)
		}
		return result{discard: plan.Portable.Release, apply: func(ui *Model) {
			ui.groupPreview.Portable.Release()
			ui.status = ""
			ui.groups[ui.pos].importCounts = importCounts{pending: g.count}
			ui.groupPreview = plan
			ui.page = groupPreview
			ui.detail = groupDetail(g, plan)
			ui.offset = 0
		}}
	})
}

func (m *Model) groupPreviewKey(key string) tea.Cmd {
	switch key {
	case keyUp, "k":
		m.move(-1)
	case keyDown, "j":
		m.move(1)
	case keyPgUp:
		m.move(-m.bodyHeight())
	case keyPgDown:
		m.move(m.bodyHeight())
	}
	plan := m.groupPreview
	g := m.groups[m.pos]
	if key == "d" && plan.Duplicates > 0 {
		return m.previewGroup(plan.Skipped > 0)
	}
	if key == keyEsc || key == "left" {
		m.backToGroups()
	}
	if key != "y" {
		return nil
	}
	if plan.New == 0 {
		m.finishGroup(plan)
		return nil
	}
	open := m.open
	return m.run("Saving to "+g.destination(), true, func(ctx context.Context) result {
		err := plan.Save(ctx, open)
		if err != nil && !errors.Is(err, cli.ErrImportSync) {
			return groupFailed(g, plan, err)
		}
		return result{apply: func(ui *Model) {
			ui.finishGroup(plan)
			if plan.SyncNotice != "" {
				ui.savedSyncIssue(err, false, "")
			}
		}}
	})
}

func (m *Model) backToGroups() {
	m.page, m.offset, m.status, m.detail = importGroups, 0, "", ""
	m.groupPreview.Portable.Release()
	m.groupPreview = cli.GroupReview{}
}

func (m *Model) finishGroup(plan cli.GroupReview) {
	g := &m.groups[m.pos]
	g.saved, g.unchanged, g.skipped = plan.New, plan.Unchanged, plan.Skipped
	if g.private && m.saved != nil {
		m.saved[g.tool] += plan.New
	}
	g.done = true
	g.group = cli.ImportGroup{}
	g.pending, g.conflicts, g.failed = 0, 0, 0
	// Removing a completed row cannot undo its approved outcome.
	if m.completedImports == nil {
		m.completedImports = make(map[string]importCounts)
	}
	dest := g.destination()
	m.completedImports[dest] = m.completedImports[dest].plus(g.importCounts)
	m.backToGroups()
}

func groupFailed(g importSelection, plan cli.GroupReview, err error) result {
	return result{apply: func(ui *Model) {
		ui.backToGroups()
		// A conflict blocks approval for the rest of the group. When a
		// save fails, only items that needed a write count as failed.
		if plan.Conflicts > 0 {
			g.importCounts = importCounts{
				conflicts: plan.Conflicts,
				unchanged: plan.Unchanged,
				pending:   g.count - plan.Conflicts - plan.Unchanged,
			}
		} else {
			g.importCounts = importCounts{
				unchanged: plan.Unchanged, skipped: plan.Skipped, failed: g.count - plan.Unchanged - plan.Skipped,
			}
		}
		ui.groups[ui.pos] = g
		ui.status = err.Error()
	}}
}

func groupDetail(g importSelection, r cli.GroupReview) string {
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"%s · %s\n%d new · %d unchanged · %d skipped\n",
		g.destination(),
		agentName(g.tool),
		r.New,
		r.Unchanged,
		r.Skipped,
	)
	if r.Duplicates > 0 {
		if r.Skipped > 0 {
			b.WriteString("d Include duplicates\n")
		} else {
			b.WriteString("d Skip duplicates\n")
		}
	}
	if g.private {
		fmt.Fprintln(
			&b,
			cmp.Or(r.SyncNoticeWithNames(agentNames), "Inactive notes in your private database. No portable copies."),
		)
	} else {
		fmt.Fprintf(&b, "Configuration in %s. Agent files stay untouched.\n", r.Portable.Destination)
	}
	for _, item := range g.group.Items() {
		action := r.Action(item.ID)
		fmt.Fprintf(
			&b,
			"\n%s · %s · %s · %s\n",
			action,
			scopeLabel(item.Scope),
			item.Kind,
			artifactLabel(item),
		)
		if action != service.PortableNew && action != service.PortableUnchanged {
			fmt.Fprintln(&b, r.Reason(item.ID))
		}
		if len(item.Targets) > 0 {
			fmt.Fprintf(&b, "Targets  %s\n", agentNames(item.Targets))
		}
		if item.Activation != "" {
			fmt.Fprintf(&b, "Activation  %s\n", item.Activation)
		}
		for _, warning := range item.Warnings {
			fmt.Fprintln(&b, warning)
		}
		if g.private {
			b.WriteString(string(item.Files[0].Data) + "\n")
		}
	}
	if !g.private {
		appendLibraryDiff(&b, r.Portable)
	}
	return b.String()
}

// A manifest diff can include unrelated local paths and provider metadata.
// Summarise the index separately and show the full selected file changes.
func appendLibraryDiff(b *strings.Builder, review cli.Review) {
	for _, file := range review.Files() {
		if file.Path == "cairn.json" {
			b.WriteString("\nUpdate cairn.json for the selected files.\n")
			continue
		}
		appendChange(b, review, file)
	}
}

func (m *Model) importStatus(status string) string {
	if m.page == importGroups && status == "" {
		if m.width >= narrow {
			return "Each group needs approval · No agent files change"
		}
		return strings.ReplaceAll(m.groups[m.pos].outcome(), " · ", "  ")
	}
	return status
}

func (m *Model) importFooter() string {
	switch m.page {
	case groupPreview:
		if m.groupPreview.New == 0 {
			return "y Finish  Esc Back  ↑↓ Scroll"
		}
		return "y Save  Esc Back  ↑↓ Scroll"
	case importGroups:
		g := m.groups[m.pos]
		action := reviewLabel
		switch {
		case g.done && m.pendingImports():
			return "↑↓ Next  t Totals  x Remove  Esc Back"
		case g.done && g.private:
			action = "Memories"
		case g.done:
			action = "Library"
		case g.failed > 0 || g.conflicts > 0:
			action = "Retry"
		}
		return "Enter " + action + "  t Totals  x Remove  r " + action + "  Esc Back"
	case scan:
		return m.scanFooter()
	}
	return ""
}

func (m *Model) scanFooter() string {
	var actions []string
	rows := m.rows()
	switch {
	case m.pos >= len(rows):
		// A filter can hide selected entries. They remain available for review.
	case rows[m.pos].open != nil:
		actions = append(actions, "Enter Open")
	default:
		actions = append(actions, "Enter View")
		if m.blockedImport(m.items[rows[m.pos].index].ID) == "" {
			actions = append(actions, "Space Pick")
		}
	}
	if len(m.selected) > 0 {
		if m.workspace.Tool != manualSource {
			actions = append(actions, "b Add")
		}
		actions = append(actions, "r Review")
	}
	actions = append(actions, "/ Filter")
	if m.privateScan() {
		actions = append(actions, "s Rescan")
	}
	actions = append(actions, "f Markdown file", escBack)
	return strings.Join(actions, "  ")
}
