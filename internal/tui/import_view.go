package tui

import (
	"fmt"
	"path"
	"strings"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) privateScan() bool {
	return m.page == scan && m.sourceNote.path != ""
}

func (src noteSource) blockedReason(id string) string {
	if src.states[id] == service.NoteBlocked {
		return "Sensitive or invalid note hidden. Redact or fix the source, then press s to rescan."
	}
	if src.topics && src.states[id] == service.NoteConflict {
		return "Conflict. Compare with the private copy in Memories before rescanning."
	}
	return ""
}

func (m *Model) privateRows() []row {
	var rows []row
	for i, item := range m.items {
		name := artifactLabel(item)
		action := string(m.sourceNote.states[item.ID])
		scope := scopeLabel(item.Scope)
		if !m.matches(name + " " + action + " " + scope + " " + item.Source.Tool + " inactive note") {
			continue
		}
		prefix := "Inactive " + mark(m.selected[item.ID])
		hint := action + " · " + scope
		if m.sourceNote.blockedReason(item.ID) != "" {
			prefix, hint = action+"  ", scope
		}
		if m.width < narrow {
			name = path.Base(name)
		}
		rows = append(rows, row{label: prefix + name, hint: hint, index: i})
	}
	return rows
}

func (m *Model) hiddenSelections() int {
	if m.query == "" || len(m.selected) == 0 {
		return 0
	}
	hidden := len(m.selected)
	for _, r := range m.rows() {
		if m.selected[m.items[r.index].ID] {
			hidden--
		}
	}
	return hidden
}

func (m *Model) noteReviewDetail(plan cli.GroupReview, items []models.Artifact) string {
	var detail strings.Builder
	fmt.Fprintf(
		&detail,
		"%s · %s · Private Memories\n%d new · %d unchanged · %d skipped\n",
		m.workspace.Tool,
		m.scopeName(),
		plan.New, plan.Unchanged, plan.Skipped,
	)
	if plan.Skipped > 0 {
		detail.WriteString("d Include duplicates\n")
	} else if plan.Duplicates > 0 {
		detail.WriteString("d Skip duplicates\n")
	}
	if hidden := m.hiddenSelections(); hidden > 0 {
		fmt.Fprintf(&detail, "%d selected outside the filter. Review all selected notes below.\n", hidden)
	}
	if plan.SyncNotice != "" {
		fmt.Fprintln(&detail, plan.SyncNotice)
	} else {
		detail.WriteString("Notes stay inactive. The Portable Library stays unchanged.\n")
	}
	for _, item := range items {
		action := plan.Action(item.ID)
		label := clean(artifactLabel(item))
		if action == service.PortableUnchanged {
			fmt.Fprintf(&detail, "\nUnchanged · %s\n", label)
			continue
		}
		fmt.Fprintf(&detail, "\n── %s · %s ──\n%s\n", label, action, item.Files[0].Data)
	}
	return detail.String()
}
