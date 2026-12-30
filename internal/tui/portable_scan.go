package tui

import (
	"fmt"
	"path"
	"strings"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Selectors and warnings can contain source text. Hide them along with
// file bodies in the list, filter and preview, leaving the scan intact.
func (m *Model) displayItem(item models.Artifact) models.Artifact {
	if m.page == scan && m.estimates[item.ID].Action == cli.PortableBlocked {
		item.Activation = ""
		item.Warnings = nil
		item.Files = nil
	}
	return item
}

func (m *Model) portableRows() []row {
	var rows []row
	for i, item := range m.items {
		item = m.displayItem(item)
		d := m.estimates[item.ID]
		name := artifactLabel(item)
		scope := scopeLabel(item.Scope)
		fields := []string{d.Action, name, string(item.Kind), scope, item.Source.Tool, item.Activation}
		if !m.matches(strings.Join(fields, " ")) {
			continue
		}
		prefix := mark(m.selected[item.ID])
		if d.Action == cli.PortableBlocked {
			prefix = ""
		}
		label := fmt.Sprintf("%s%s  %s", prefix, item.Kind, name)
		hint := d.Action + " · " + scope
		if item.Activation != "" {
			hint += " · " + item.Activation
		}
		if m.width < narrow {
			label = prefix + d.Action + "  " + path.Base(name)
		}
		rows = append(rows, row{label: label, hint: hint, index: i})
	}
	return m.scanActions(rows)
}

func (m *Model) scanTitle() string {
	label := "Configuration files"
	if m.privateScan() {
		label = "Private Memories"
	} else if m.width < narrow {
		label = "Files"
	}
	title := agentName(m.workspace.Tool) + " · " + label
	if m.query != "" {
		return title + " / " + m.query
	}
	if m.workspace.Tool == manualSource {
		return title
	}
	return title + fmt.Sprintf(" (%d)", len(m.items))
}

func (m *Model) blockedImport(id string) string {
	if m.privateScan() {
		return m.sourceNote.blockedReason(id)
	}
	if d := m.estimates[id]; m.page == scan && d.Action == cli.PortableBlocked {
		return d.Reason
	}
	return ""
}

func appendPortableReview(body *strings.Builder, plan cli.Review, labels map[string]string) {
	if plan.HasDuplicates() {
		if plan.KeepDuplicates {
			body.WriteString("Possible duplicates included · d to skip\n")
		} else {
			body.WriteString("Press d to include possible duplicates.\n")
		}
	}
	decisions := plan.PortableDecisions()
	fmt.Fprintf(body, "\nSelected for review · %d\n", len(decisions))
	for _, d := range decisions {
		action := d.Action
		if action == service.PortableDuplicate {
			action = "skip duplicate"
			if plan.KeepDuplicates {
				action = "keep duplicate"
			}
		}
		fmt.Fprintf(body, "%s · %s · %s\n", action, scopeLabel(d.Scope), clean(labels[d.ID]))
	}
	appendLibraryDiff(body, plan)
}
