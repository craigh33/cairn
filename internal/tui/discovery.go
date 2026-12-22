package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/discovery"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const claudeName = "claude"
const codexName = "codex"

type discoveryState struct {
	groups           []importSelection
	completedImports map[string]importCounts

	groupPreview cli.GroupReview
	sources      []discovery.Provider
	results      map[string]inventoryResult
	estimates    map[string]service.PortableDecision
	sourcePos    int
	sourceNote   noteSource
	saved        map[string]int
}

type inventoryResult struct {
	estimates map[string]service.PortableDecision
	items     []models.Artifact
	warnings  string
	err       error
}

func (m *Model) detect() tea.Cmd {
	w, prefs, open := m.workspaceFor(""), m.prefs, m.open
	if len(prefs.Enabled()) == 0 {
		m.providerPicker(settings)
		m.status = "Connect a provider to import"
		return nil
	}
	return m.run("Finding providers", false, func(ctx context.Context) result {
		state, err := providerInventory(ctx, w, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(providers)
			ui.discoveryState = state
			sources := state.sources
			first := slices.IndexFunc(sources, func(p discovery.Provider) bool { return p.Configured })
			if first < 0 {
				first = slices.IndexFunc(sources, func(p discovery.Provider) bool { return p.Installed })
			}
			ui.pos = max(0, first)
		}}
	})
}

func (m *Model) returnToProviders() {
	m.goTo(providers)
	m.pos = m.sourcePos
	m.sourceNote = noteSource{}
}

func (m *Model) sourceRows() []row {
	rows := make([]row, 0, len(m.sources))
	for i, p := range m.sources {
		saved := "store unavailable"
		if m.saved != nil {
			saved = fmt.Sprintf("%d saved", m.saved[p.Tool])
		}
		name := mark(m.selected[p.Tool]) + p.Tool + " · " + saved
		label := name + " · " + p.Status
		hint := "Not scanned"
		if p.NeedsProject {
			hint = "Needs project"
		}
		if r, ok := m.results[p.Tool]; ok {
			hint = r.summary()
			if m.width < narrow {
				label = name + " · " + fmt.Sprintf("%d found", len(r.items))
				if r.err != nil {
					label = name + " · Context error"
				}
			}
		}
		rows = append(rows, row{label: label, hint: hint, index: i})
	}
	return rows
}

func (r inventoryResult) summary() string {
	if r.err != nil {
		return "Context error"
	}
	counts := make(map[models.Kind]int)
	for _, item := range r.items {
		counts[item.Kind]++
	}
	return strings.Join(
		[]string{
			countLabel(counts[models.Guidance], "instruction"),
			countLabel(counts[models.Conditional], "rule"),
			countLabel(counts[models.Bundle], "skill"),
		},
		" · ",
	)
}

func countLabel(count int, noun string) string {
	if count != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", count, noun)
}

func (m *Model) providerStatus() string {
	if len(m.groups) > 0 {
		return fmt.Sprintf("b Review imports (%d) · Esc clears selections", len(m.groups))
	}
	p := m.sources[m.pos]
	if r, ok := m.results[p.Tool]; ok && r.err != nil {
		return r.err.Error()
	}
	if p.NeedsProject {
		return "Press p to select a project"
	}
	if p.Reason != "" {
		return p.Reason
	}
	return "Space to select multiple sources · Esc to go back"
}

func (m *Model) providerDetails(lines []string, count int) []string {
	p := m.sources[m.pos]
	memory := "Memories  ·  f Choose reviewed Markdown"
	if p.Tool == claudeName && m.project == "" {
		memory = "Memories  ·  Sync checks all projects. Press f for reviewed Markdown."
	}
	if p.Tool == claudeName && m.project != "" {
		memory = "Memories  ·  m Find Claude topics or f Choose Markdown"
		if r, ok := m.results[topicKey]; ok && r.err == nil {
			memory = "Memories  ·  " + countLabel(len(r.items), "Claude topic") + "   m Open   f Choose Markdown"
		}
	}
	features := []string{}
	if p.Instructions {
		features = append(features, "instructions")
	}
	if p.Rules {
		features = append(features, "rules")
	}
	if p.Skills {
		features = append(features, "skills")
	}
	if len(lines) < count {
		saved := "Private store unavailable · r Retry"
		if m.saved != nil {
			saved = "In Cairn  ·  " + countLabel(m.saved[p.Tool], "private note") + " in this scope"
			if m.saved[p.Tool] > 0 {
				saved += "   n Open"
			}
		}
		lines = append(lines, "", "g  Sync memories with providers", saved, memory)
	}
	if !p.NeedsProject {
		lines = append(
			lines,
			"Scan  ·  "+strings.Join(features, ", "),
			"Space selects multiple providers. Press s to review the scan.",
		)
	}
	if m.width < narrow {
		if r, ok := m.results[p.Tool]; ok {
			lines = append(lines, r.summary())
		}
		lines = append(lines, "p Project   m Topics   r Refresh")
	}
	return lines
}

func (m *Model) providerKey(key string) tea.Cmd {
	if key == "g" {
		if m.pendingImports() || len(m.selected) > 0 {
			m.status = "Finish imports or clear selections before sharing"
			return nil
		}
		return m.openSync()
	}
	if m.pendingImports() && key == "n" {
		m.status = "b Review imports before opening saved notes"
		return nil
	}
	if len(m.groups) > 0 && (key == "r" || key == "p") {
		m.status = "b Review imports · Esc clears selections before changing scope"
		return nil
	}
	tool := m.sources[m.pos].Tool
	switch key {
	case "n":
		return m.providerNotes(tool)
	case "b":
		m.openGroups()
	case keySpace, " ":
		if m.selected[tool] {
			delete(m.selected, tool)
		} else {
			m.selected[tool] = true
		}
		m.status = ""
	case "s":
		return m.scanSelected()
	case "p":
		return m.scope()
	case "f":
		return m.reviewedFile()
	case "m":
		return m.findTopics()
	case "r":
		return m.detect()
	}
	return nil
}

func (m *Model) openSource() tea.Cmd {
	p := m.sources[m.pos]
	if r, ok := m.results[p.Tool]; ok {
		if r.err != nil {
			m.show(
				"Context scan · "+p.Tool,
				r.err.Error()+"\n\nMemory sync runs separately. Press s to retry the context scan.",
			)
			return nil
		}
		m.openInventory(m.workspaceFor(p.Tool), r, noteSource{})
		return nil
	}
	return m.askScan([]discovery.Provider{p})
}

func (m *Model) scanSelected() tea.Cmd {
	var list []discovery.Provider
	for _, p := range m.sources {
		if m.selected[p.Tool] {
			list = append(list, p)
		}
	}
	if len(list) == 0 {
		list = append(list, m.sources[m.pos])
	}
	return m.askScan(list)
}

func scanRoot(w cli.Workspace) string {
	if w.Repo != "" {
		return w.Repo
	}
	home, _ := os.UserHomeDir()
	switch w.Tool {
	case claudeName:
		if custom := os.Getenv("CLAUDE_CONFIG_DIR"); custom != "" {
			return custom
		}
		return filepath.Join(home, ".claude")
	case codexName:
		dir := os.Getenv("CODEX_HOME")
		if dir == "" {
			dir = filepath.Join(home, ".codex")
		}
		return dir + " + " + filepath.Join(home, ".agents", "skills")
	}
	return home
}

func (m *Model) askScan(list []discovery.Provider) tea.Cmd {
	var work []cli.Workspace
	var detail strings.Builder
	fmt.Fprintf(&detail, "Scope  ·  %s\n\n", m.scopeName())
	for _, p := range list {
		if p.NeedsProject {
			m.status = "Cursor needs a project. Press p or deselect Cursor."
			return nil
		}
		w := m.workspaceFor(p.Tool)
		work = append(work, w)
		fmt.Fprintf(&detail, "%s  ·  %s\n", p.Tool, scanRoot(w))
	}
	detail.WriteString(
		"\nRead instructions, rules, skills and relevant profile settings. Compare with your Portable Library. " +
			"Memory sync runs separately. No files will change.",
	)
	return m.ask("Scan selected sources?", detail.String(), func() tea.Cmd {
		return m.run("Scanning provider files", false, func(ctx context.Context) result {
			results := make(map[string]inventoryResult, len(work))
			for _, w := range work {
				if err := ctx.Err(); err != nil {
					return result{err: err}
				}
				var warnings strings.Builder
				var r inventoryResult
				r.items, r.err = w.Discover(ctx, &warnings)
				r.warnings = warnings.String()
				if r.err == nil && len(r.items) > 0 {
					r.estimates, r.err = w.InspectPortable(ctx, r.items)
				}
				results[w.Tool] = r
			}
			return result{apply: func(ui *Model) { ui.finishScan(work, results) }}
		})
	})
}

func (m *Model) finishScan(work []cli.Workspace, results map[string]inventoryResult) {
	m.cancelPrompt()
	failed := 0
	for tool, r := range results {
		m.results[tool] = r
		if r.err != nil {
			failed++
		}
	}
	clear(m.selected)
	if len(work) == 1 {
		w := work[0]
		m.pos = slices.IndexFunc(m.sources, func(p discovery.Provider) bool { return p.Tool == w.Tool })
		if r := results[w.Tool]; r.err == nil {
			m.openInventory(w, r, noteSource{})
		} else {
			m.status = r.err.Error() + " · Enter for details"
		}
		return
	}
	detail := "Enter opens results"
	if r := results[claudeName]; r.err == nil && r.warnings != "" {
		detail = strings.TrimSpace(r.warnings)
	}
	m.status = fmt.Sprintf("%d scanned · %d failed · %s", len(work)-failed, failed, detail)
}

func (m *Model) openInventory(w cli.Workspace, r inventoryResult, src noteSource) {
	m.sourcePos = slices.IndexFunc(m.sources, func(p discovery.Provider) bool { return p.Tool == w.Tool })
	m.goTo(scan)
	m.workspace, m.items, m.diagnostics, m.sourceNote = w, r.items, r.warnings, src
	m.estimates = r.estimates
	m.status = r.warnings
	if len(r.items) == 0 && m.status == "" {
		m.status = "No results · f Choose reviewed Markdown"
	}
}

func artifactLabel(item models.Artifact) string {
	if name := item.Extensions["native.path"]; name != "" {
		return name
	}
	return item.Path
}

// Keep profile detection distinct from the number of usable memory inputs.
func overviewLines(sources []discovery.Provider, report cli.SyncReport) []string {
	var lines, manual []string
	if report.Portable > 0 {
		lines = append(lines, ".cairn  ·  "+countLabel(report.Portable, "portable note"))
	}
	if len(sources) == 0 {
		return append(lines, "No providers · i Connect")
	}
	for _, p := range sources {
		if p.Tool == claudeName && report.ClaudeTopics > 0 {
			lines = append(lines, "Claude  ·  "+countLabel(report.ClaudeTopics, "topic")+" across projects")
			continue
		}
		if !p.Installed && !p.Configured {
			continue
		}
		switch p.Tool {
		case claudeName:
			lines = append(lines, "Claude  ·  Automatic project scan")
		case codexName:
			lines = append(lines, "Codex  ·  Generated memory stays private")
		default:
			manual = append(manual, p.Tool)
		}
	}
	if len(manual) > 0 {
		lines = append(lines, strings.Join(manual, " · ")+"  ·  Markdown")
	}
	if len(lines) == 0 {
		return []string{"Open Memories to add a note.", "Press i to check agent profiles."}
	}
	return append(lines, "i Providers  →  f Import reviewed Markdown")
}
