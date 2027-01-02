package tui

import (
	"fmt"
	"path"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) privateScan() bool {
	return m.page == scan && m.sourceNote.path != ""
}

func (src *noteSource) blockedReason(id string) string {
	_, retired := src.retired[id]
	switch {
	case src.states[id] == service.NoteBlocked:
		return "Sensitive or invalid note hidden. Redact or fix the source, then press s to rescan."
	case retired && src.states[id] == service.NoteConflict:
		return "Source changed after retirement. Review the edit before saving a new memory."
	case retired:
		return "Retired from this library. Cairn skips this copy on import."
	case src.topics && src.states[id] == service.NoteConflict:
		return "Conflict. Compare with the private copy in Memories before rescanning."
	}
	return ""
}

func (m *Model) privateRows() []row {
	var rows []row
	for i, item := range m.items {
		name := artifactLabel(item)
		state := m.sourceNote.states[item.ID]
		action := string(state)
		if _, retired := m.sourceNote.retired[item.ID]; retired && state != service.NoteBlocked {
			action = "Retired"
			if state == service.NoteConflict {
				action = "Changed after retirement"
			}
		}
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
	return m.scanActions(rows)
}

func (m *Model) scanActions(rows []row) []row {
	if m.query != "" && len(rows) == 0 {
		return nil
	}
	if len(m.selected) > 0 {
		rows = append(rows, row{
			label: fmt.Sprintf("Review selected (%d)", len(m.selected)),
			open: func() tea.Cmd {
				if len(m.groups) > 0 {
					return m.queueSelection(true)
				}
				return m.transfer()
			},
		})
	}
	if m.privateScan() {
		return rows
	}
	label := "Scan again"
	if m.diagnostics != "" && (m.workspace.Tool == claudeName || m.results[m.workspace.Tool].err != nil) {
		label = "Retry scan"
	}
	rows = append(rows, row{label: label, open: func() tea.Cmd {
		return m.scanFiles([]cli.Workspace{m.workspace})
	}})
	if m.diagnostics != "" {
		summary, _, _ := strings.Cut(m.diagnostics, "\n")
		if _, details, ok := strings.Cut(m.diagnostics, "\n  "); ok {
			summary, _, _ = strings.Cut(details, "\n")
		}
		rows = append(rows, row{
			label: "Scan details",
			hint:  summary,
			open: func() tea.Cmd {
				m.show("Scan details · "+agentName(m.workspace.Tool), m.diagnostics)
				return nil
			},
		})
	}
	return rows
}

func (m *Model) scanEnter() tea.Cmd {
	rows := m.rows()
	if m.pos < len(rows) && rows[m.pos].open != nil {
		return rows[m.pos].open()
	}
	m.inspectRow()
	return nil
}

func (m *Model) hiddenSelections() int {
	if m.query == "" || len(m.selected) == 0 {
		return 0
	}
	hidden := len(m.selected)
	for _, r := range m.rows() {
		if r.open == nil && m.selected[m.items[r.index].ID] {
			hidden--
		}
	}
	return hidden
}

func (src *noteSource) writeBody(b *strings.Builder, data []byte) {
	start := b.Len()
	b.Write(data)
	if src.path != "" {
		src.bodies = append(src.bodies, noteBody{start, b.Len()})
	}
}

func (m *Model) noteReviewDetail(plan cli.GroupReview, items []models.Artifact) string {
	m.sourceNote.bodies = nil
	var detail strings.Builder
	fmt.Fprintf(
		&detail,
		"%s · %s · Private Memories\n%d new · %d unchanged · %d skipped\n",
		agentName(m.workspace.Tool),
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
	if notice := plan.SyncNoticeWithNames(agentNames); notice != "" {
		fmt.Fprintln(&detail, notice)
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
		fmt.Fprintf(&detail, "\n── %s · %s ──\n", label, action)
		m.sourceNote.writeBody(&detail, item.Files[0].Data)
		detail.WriteByte('\n')
	}
	return detail.String()
}
