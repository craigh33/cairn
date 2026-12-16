package tui

import (
	"fmt"
	"path"
	"strings"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) privateScan() bool {
	return m.page == scan && m.sourceNote.path != ""
}

func (m *Model) selectionStatus() string {
	if !m.privateScan() || m.status != "" {
		return m.status
	}
	return fmt.Sprintf("%d selected · %d hidden", len(m.selected), m.hiddenSelections())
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

func (m *Model) noteReviewDetail(plan cli.NoteReview) string {
	var detail strings.Builder
	fmt.Fprintf(
		&detail,
		"%s · %s · Private Memories\n%d new · %d unchanged\n",
		m.workspace.Tool,
		m.scopeName(),
		len(plan.Notes),
		plan.Unchanged,
	)
	if hidden := m.hiddenSelections(); hidden > 0 {
		fmt.Fprintf(&detail, "%d selected outside the filter. Review all selected notes below.\n", hidden)
	}
	if plan.PossibleDuplicates > 0 {
		fmt.Fprintf(
			&detail,
			"%s. Confirm to keep copies or Esc to change selection.\n",
			countLabel(plan.PossibleDuplicates, "potential duplicate"),
		)
	}
	detail.WriteString("Notes stay inactive. The Portable Library stays unchanged.\n")
	writes := make(map[string]bool, len(plan.Notes))
	for _, note := range plan.Notes {
		writes[note.ID] = true
		label := note.Extensions["native.path"]
		if label == "" {
			label = note.Path
		}
		if plan.Duplicate(note.ID) {
			label += " · Possible duplicate"
		}
		fmt.Fprintf(&detail, "\n── %s ──\n%s\n", clean(label), note.Content)
	}
	for _, item := range m.items {
		if m.selected[item.ID] && !writes[item.ID] {
			fmt.Fprintf(&detail, "\nUnchanged · %s\n", clean(artifactLabel(item)))
		}
	}
	return detail.String()
}
