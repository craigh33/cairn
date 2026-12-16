package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const importGroups = "Review imports"
const groupPreview = "Approve one import"

type importSelection struct {
	group                                        cli.ImportGroup
	tool                                         string
	private                                      bool
	count                                        int
	saved, unchanged, skipped, conflicts, failed int
	done                                         bool
}

func (m *Model) queueSelection(open bool) tea.Cmd {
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
	selection := importSelection{group: group, tool: m.workspace.Tool, private: src.path != "", count: len(ids)}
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
		return "Private Memories"
	}
	return "Portable Library"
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
		label := g.destination() + " · " + g.tool
		if m.width < narrow {
			label = g.tool + " · " + g.destination()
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
		if err != nil {
			return groupFailed(g, plan, err)
		}
		return result{discard: plan.Portable.Release, apply: func(ui *Model) {
			ui.groupPreview.Portable.Release()
			ui.status = ""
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
	case "pgup":
		m.move(-m.bodyHeight())
	case "pgdown":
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
		if err := plan.Save(ctx, open); err != nil {
			return groupFailed(g, plan, err)
		}
		return result{apply: func(ui *Model) { ui.finishGroup(plan) }}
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
	m.backToGroups()
}

func groupFailed(g importSelection, plan cli.GroupReview, err error) result {
	return result{apply: func(ui *Model) {
		ui.backToGroups()
		g.conflicts = plan.Conflicts
		g.failed = g.count - g.conflicts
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
		g.tool,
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
		b.WriteString("Inactive notes in your private database. No portable copies.\n")
	} else {
		fmt.Fprintf(&b, "Configuration in %s. Agent files stay untouched.\n", r.Portable.Destination)
	}
	for _, item := range g.group.Items() {
		fmt.Fprintf(
			&b,
			"\n%s · %s · %s · %s\n",
			r.Action(item.ID),
			scopeLabel(item.Scope),
			item.Kind,
			artifactLabel(item),
		)
		if len(item.Targets) > 0 {
			fmt.Fprintf(&b, "Targets  %s\n", strings.Join(item.Targets, ", "))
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
		return m.groups[m.pos].outcome()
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
		if g.done && m.pendingImports() {
			return "↑↓ Next  x Remove  Esc Back"
		}
		if g.done && g.private {
			return "Enter Memories  x Remove  Esc"
		}
		if g.done {
			return "Enter Library  x Remove  Esc"
		}
		return "Enter Review  x Remove  Esc"
	case scan:
		if m.width < narrow {
			if m.sourceNote.path != "" {
				return "Space b / s  r Review  Esc Back"
			}
			return "Space  b Add  / Filter  r Review"
		}
		if m.sourceNote.path != "" {
			return ""
		}
		return "Space Pick  b Add  r Review  / Filter  Enter View  Esc Back"
	}
	return ""
}
