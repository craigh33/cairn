package tui

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func (m *Model) openPage() tea.Cmd {
	switch m.rows()[m.pos].label {
	case advanced:
		m.goTo(advanced)
	case notes:
		return m.searchNotes("")
	case modulesPage:
		return m.openModules()
	case automationScreen:
		m.goTo(automationScreen)
	case library:
		return m.inventory()
	case providers:
		return m.detect()
	case preferences:
		return m.openPreferences()
	case switchAgent:
		return m.chooseAgent()
	case providerSync:
		return m.openSync()
	case managed:
		return m.managedFiles()
	case adopt:
		return m.discoverConfig()
	case settings:
		m.goTo(settings)
	case "Project":
		return m.scope()
	}
	return nil
}

func (m *Model) workspaceFor(tool string) cli.Workspace {
	w := cli.Workspace{Root: m.prefs.Config.Root, Project: m.project, Repo: m.repo, Tool: tool}
	switch tool {
	case kiroName:
		w.Client = "v3"
	case "antigravity":
		w.Client = "cli"
	}
	return w
}

func (m *Model) inventory() tea.Cmd {
	w := m.workspaceFor("")
	return m.run("Reading your library", false, func(ctx context.Context) result {
		items, err := w.Inventory(ctx)
		scoped := make([]models.Artifact, 0, len(items))
		for _, item := range items {
			if item.Scope.Project == w.Project {
				scoped = append(scoped, item)
			}
		}
		return result{err: err, apply: func(ui *Model) {
			ui.items = scoped
			ui.workspace = w
			ui.diagnostics = ""
			ui.goTo(library)
			ui.discoveryState = discoveryState{}
		}}
	})
}

func (m *Model) toggleItem() {
	rows := m.rows()
	if len(rows) == 0 {
		return
	}
	id := m.items[rows[m.pos].index].ID
	if reason := m.blockedImport(id); reason != "" {
		m.status = reason
		return
	}
	if m.selected[id] {
		delete(m.selected, id)
	} else {
		m.selected[id] = true
	}
	m.status = ""
	if m.page != scan {
		m.status = fmt.Sprintf("%d selected", len(m.selected))
	}
}

func (m *Model) transfer() tea.Cmd {
	if len(m.selected) == 0 {
		m.status = "Select items with Space first"
		return nil
	}
	if m.page == scan {
		if m.sourceNote.path != "" {
			return m.previewNotes()
		}
		return m.prepare(m.workspace, "", scan)
	}
	if len(m.prefs.Enabled()) == 0 {
		m.status = "Connect a provider in Settings"
		return nil
	}
	m.page, m.back, m.pos = targets, library, 0
	return nil
}

func (m *Model) stage() tea.Cmd {
	w := m.workspaceFor(m.prefs.Enabled()[m.pos])
	return m.input("Stage for "+w.Tool+" in a separate directory", "", func(path string) tea.Cmd {
		abs, err := filepath.Abs(path)
		if err != nil || strings.TrimSpace(path) == "" {
			m.status = "Choose a staging directory"
			return nil
		}
		return m.prepare(w, abs, library)
	})
}

func (m *Model) prepare(w cli.Workspace, output, from string) tea.Cmd {
	var ids []string
	labels := make(map[string]string, len(m.selected))
	items := m.items
	var diagnostics strings.Builder
	diagnostics.WriteString(m.diagnostics)
	for _, item := range items {
		if !m.selected[item.ID] {
			continue
		}
		ids = append(ids, item.ID)
		labels[item.ID] = artifactLabel(item)
		if len(item.Warnings) > 0 {
			fmt.Fprintf(&diagnostics, "%s  %s\n", item.Path, strings.Join(item.Warnings, "\n"))
		}
	}
	return m.run("Preparing changes", false, func(ctx context.Context) result {
		var warnings strings.Builder
		plan, err := w.Prepare(ctx, items, ids, output, &warnings)
		if err != nil {
			return result{err: err}
		}
		var body strings.Builder
		destination := plan.Destination
		if destination == w.Root && filepath.Base(destination) == portable {
			destination = portable
		}
		fmt.Fprintf(&body, "Destination   %s\n%s", destination, diagnostics.String()+warnings.String())
		if from == scan {
			appendPortableReview(&body, plan, labels)
		} else {
			for _, file := range plan.Files() {
				appendChange(&body, plan, file)
			}
		}
		count := plan.FileCount()
		if count == 0 && !plan.HasDuplicates() {
			body.WriteString("\nAlready up to date. No files to write.")
		}
		return result{discard: plan.Release, apply: func(ui *Model) {
			ui.plan.Release()
			ui.plan = plan
			ui.fileCount = count
			ui.page, ui.back, ui.prompt, ui.detail = review, from, review, body.String()
			ui.offset, ui.pos = 0, 0
		}}
	})
}

func (m *Model) applyReview() tea.Cmd {
	if m.plan.PreviewOnly || m.fileCount == 0 {
		return nil
	}
	plan := m.plan
	return m.ask(
		"Write the reviewed files?",
		fmt.Sprintf("%d files → %s", m.fileCount, plan.Destination),
		func() tea.Cmd {
			return m.run("Writing reviewed files", true, func(ctx context.Context) result {
				return result{err: plan.ApplyContext(ctx), apply: func(ui *Model) {
					ui.goTo(home)
					ui.status = "Saved to " + plan.Destination
				}}
			})
		},
	)
}

func appendFile(b *strings.Builder, file models.File) {
	fmt.Fprintf(b, "\n\n── %s ──\n", file.Path)
	if !utf8.Valid(file.Data) {
		fmt.Fprintf(b, "Binary asset · %d bytes", len(file.Data))
		return
	}
	b.Write(file.Data)
}

func (m *Model) inspectRow() {
	rows := m.rows()
	if len(rows) == 0 {
		return
	}
	i := rows[m.pos].index
	item := m.displayItem(m.items[i])
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"%s · %s · %s\n%s\n%s",
		item.Source.Tool,
		item.Kind,
		item.Activation,
		artifactLabel(item),
		strings.Join(item.Warnings, "\n"),
	)
	if m.page == managed {
		fmt.Fprintf(&b, "\nPortable source · %s\n", item.Path)
	}
	if item.Kind == models.Note {
		b.WriteString("\nInactive note")
	}
	if m.page == scan && !m.privateScan() {
		d := m.estimates[item.ID]
		fmt.Fprintf(
			&b,
			"\n%s · Portable Library\nScan estimate · %s · %s\n",
			scopeLabel(item.Scope),
			d.Action,
			d.Reason,
		)
		if d.Action == cli.PortableBlocked {
			m.show("Source preview", b.String())
			return
		}
		b.WriteString("Review recalculates the result for your selection.")
	}
	if m.privateScan() {
		fmt.Fprintf(&b, " · %s · %s · Private Memories", scopeLabel(item.Scope), m.sourceNote.states[item.ID])
		if reason := m.sourceNote.blockedReason(item.ID); reason != "" {
			b.WriteString("\n" + reason)
		}
		if m.sourceNote.states[item.ID] == service.NoteBlocked {
			m.show("Source preview", b.String())
			return
		}
	}
	for _, file := range item.Files {
		if service.Sensitive(file) {
			b.WriteString("\nPotentially sensitive file hidden. Review the original.")
			continue
		}
		appendFile(&b, file)
	}
	m.show("Source preview", b.String())
}

// Show text as a unified diff. Binary files need an identity even when they cannot be rendered.
func appendChange(b *strings.Builder, plan cli.Review, file models.File) {
	old, exists := plan.Baseline(file.Path)
	label := "/dev/null"
	if exists {
		label = "a/" + file.Path
	}
	b.WriteString("\n")
	if file.Executable {
		b.WriteString("Executable file\n")
	}
	if !utf8.Valid(file.Data) || !utf8.Valid(old) || bytes.IndexByte(file.Data, 0) >= 0 ||
		len(file.Data) == 0 {
		fmt.Fprintf(b, "%s  ·  %d bytes  ·  SHA-256 %x\n", file.Path, len(file.Data), sha256.Sum256(file.Data))
		return
	}
	b.WriteString(udiff.Unified(label, "b/"+file.Path, string(old), string(file.Data)))
}
