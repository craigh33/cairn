package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/discovery"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const finishImports = "Finish selected imports first"
const reviewImportsFirst = "b Review imports · Esc clears selections before changing scope"

const claudeName = "claude"
const manualSource = "manual"
const codexName = "codex"
const scanPrompt = "Scan configuration files?"
const projectAction = "Project"

type discoveryState struct {
	groups           []importSelection
	completedImports map[string]importCounts

	groupPreview cli.GroupReview
	sources      []discovery.Provider
	results      map[string]inventoryResult
	estimates    map[string]service.PortableDecision
	sourcePos    int
	directScan   bool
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
	return m.run("Finding providers", false, func(ctx context.Context) result {
		state, err := providerInventory(ctx, w, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			ui.openSources(state)
		}}
	})
}

func (m *Model) openSources(state discoveryState) {
	m.goTo(providers)
	m.discoveryState = state
	sources := state.sources
	first := slices.IndexFunc(sources, func(p discovery.Provider) bool { return p.Configured })
	if first < 0 {
		first = slices.IndexFunc(sources, func(p discovery.Provider) bool { return p.Installed })
	}
	if first < 0 {
		first = slices.IndexFunc(sources, func(p discovery.Provider) bool {
			return p.Tool != manualSource && p.Tool != topicKey
		})
	}
	m.pos = max(0, first)
	if m.pos >= m.rowsPerPage() {
		m.pos = 0
	}
}

func (m *Model) returnToProviders() {
	if m.directScan && len(m.groups) == 0 {
		m.returnPage()
		return
	}
	m.goTo(providers)
	m.pos = m.sourcePos
	m.sourceNote = noteSource{}
}

type sourcePrompt struct {
	hint, status, action string
}

func (m *Model) topicSource() sourcePrompt {
	if !slices.Contains(m.prefs.Enabled(), claudeName) {
		if !m.prefs.Portable.ImportsClaudeTopics() {
			return sourcePrompt{status: "Enable Claude Code in Settings"}
		}
		if m.pendingImports() || len(m.selected) > 0 {
			return sourcePrompt{hint: "Automatic", status: finishImports}
		}
		return sourcePrompt{hint: "Automatic", status: "Automatic · Every refresh", action: "Providers"}
	}
	if m.project == "" {
		if len(m.groups) > 0 {
			return sourcePrompt{hint: "Choose a project", status: reviewImportsFirst}
		}
		return sourcePrompt{hint: "Choose a project", status: "Choose a project to see topics", action: projectAction}
	}
	return sourcePrompt{
		hint:   "Review project topics",
		status: "Select individual project topics",
		action: "Review topics",
	}
}

func (m *Model) sourceRows() []row {
	rows := make([]row, 0, len(m.sources))
	for i, p := range m.sources {
		switch p.Tool {
		case manualSource:
			rows = append(rows, row{label: "Markdown file…", hint: "One file · Manual import", section: "Memories"})
			continue
		case topicKey:
			hint := m.topicSource().hint
			rows = append(rows, row{label: "Claude Code topics…", hint: hint})
			continue
		}
		name, hint := m.configSource(p)
		section := ""
		if i > 0 && (m.sources[i-1].Tool == manualSource || m.sources[i-1].Tool == topicKey) {
			section = "Configuration scans"
		}
		rows = append(rows, row{label: name, hint: hint, index: i, section: section})
	}
	return rows
}

func (m *Model) configSource(p discovery.Provider) (string, string) {
	name := mark(m.selected[p.Tool]) + agentName(p.Tool)
	label := name + " · " + p.Status
	hint := "Not scanned"
	if p.NeedsProject {
		hint = "Needs project"
	}
	if r, ok := m.results[p.Tool]; ok {
		hint = r.summary()
		if m.width < narrow && r.err == nil {
			hint = countLabel(len(r.items), "file")
		}
		if p.Tool == claudeName && r.err == nil && r.warnings != "" {
			label = name + " · Partial scan"
			if m.width < narrow {
				hint = "Partial scan"
			}
		}
	}
	if m.width < narrow {
		label = name + " · " + hint
	}
	return label, hint
}

func (r inventoryResult) summary() string {
	if r.err != nil {
		return "Scan failed"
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
	p := m.sources[m.pos]
	switch p.Tool {
	case manualSource:
		if m.pendingImports() || len(m.selected) > 0 {
			return finishImports
		}
		return "One file · No automatic rereads"
	case topicKey:
		return m.topicSource().status
	}
	if len(m.groups) > 0 {
		return fmt.Sprintf("b Review imports (%d) · Esc clears selections", len(m.groups))
	}
	if m.selectionNeedsProject() {
		return "Press p to choose a project or deselect Cursor"
	}
	if len(m.selected) > 0 {
		return fmt.Sprintf("Enter to scan %d selected", len(m.selected))
	}
	if r, ok := m.results[p.Tool]; ok {
		if r.err != nil {
			return "Enter for details and retry"
		}
		return "Enter to review configuration files"
	}
	if p.NeedsProject {
		return "Choose a project before scanning"
	}
	if m.width < narrow && m.saved[p.Tool] > 0 {
		return "n Notes · " + countLabel(m.saved[p.Tool], "private note")
	}
	return "Scan configuration files only"
}

func (m *Model) providerFooter() string {
	p := m.sources[m.pos]
	topics := m.topicSource()
	free := !m.pendingImports() && len(m.selected) == 0
	footer := "↑↓ Move"
	switch p.Tool {
	case manualSource:
		if free {
			footer = "Enter Choose file  f Markdown file"
		}
	case topicKey:
		if topics.action != "" {
			footer = "Enter " + topics.action
		}
		if slices.Contains(m.prefs.Enabled(), claudeName) {
			footer += "  f Markdown file"
		}
	default:
		footer = m.configurationActions(p)
		if !m.pendingImports() {
			footer += "  n Notes"
		}
	}
	if topics.action != "" {
		footer += "  m Claude Code topics"
	}
	if len(m.groups) > 0 {
		footer += "  b Review imports"
	} else {
		footer += "  p Project  r Refresh"
	}
	if free {
		footer += "  g Sharing"
	}
	return footer + "  Esc Back"
}

func (m *Model) selectionNeedsProject() bool {
	return slices.ContainsFunc(m.sources, func(source discovery.Provider) bool {
		return source.NeedsProject && m.selected[source.Tool]
	})
}

func (m *Model) configurationActions(p discovery.Provider) string {
	if m.selectionNeedsProject() {
		if p.NeedsProject {
			return "Space Unpick"
		}
		return "Space Pick  f Markdown file"
	}
	if p.NeedsProject && len(m.selected) == 0 {
		if len(m.groups) > 0 {
			return "Space Pick"
		}
		return "Enter Project  Space Pick"
	}
	action := "Enter Scan"
	if _, ok := m.results[p.Tool]; ok && len(m.selected) == 0 {
		action = "Enter Open"
	}
	action += "  Space Pick"
	if !p.NeedsProject {
		action += "  f Markdown file"
	}
	return action + "  s Scan"
}

func (m *Model) providerDetails(lines []string, count int) []string {
	p := m.sources[m.pos]
	if p.NeedsProject || p.Tool == manualSource || p.Tool == topicKey || len(lines) >= count {
		return lines
	}
	var features []string
	if p.Instructions {
		features = append(features, "instructions")
	}
	if p.Rules {
		features = append(features, "rules")
	}
	if p.Skills {
		features = append(features, "skills")
	}
	lines = append(lines, "", "Configuration  ·  "+strings.Join(features, ", "))
	if m.width < narrow {
		if r, ok := m.results[p.Tool]; ok {
			lines = append(lines, r.summary())
		}
	}
	if m.saved == nil {
		lines = append(lines, "Private store unavailable · File scans still work")
	} else if m.saved[p.Tool] > 0 {
		lines = append(lines, "n Notes  ·  "+countLabel(m.saved[p.Tool], "private note")+" in this scope")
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
		m.status = reviewImportsFirst
		return nil
	}
	tool := m.sources[m.pos].Tool
	if tool == manualSource || tool == topicKey {
		switch key {
		case keySpace, " ", "s", "n":
			m.status = "Use Enter to review this source"
			return nil
		}
	}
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
	switch p.Tool {
	case manualSource:
		if m.pendingImports() || len(m.selected) > 0 {
			m.status = finishImports
			return nil
		}
		return m.chooseFile(manualSource)
	case topicKey:
		return m.findTopics()
	}
	if len(m.selected) > 0 {
		return m.scanSelected()
	}
	if p.NeedsProject {
		return m.providerKey("p")
	}
	if r, ok := m.results[p.Tool]; ok {
		m.openInventory(m.workspaceFor(p.Tool), r, noteSource{})
		return nil
	}
	return m.askScan([]discovery.Provider{p})
}

func (m *Model) scanProvider(tool string) tea.Cmd {
	m.discoveryState = discoveryState{
		sources: []discovery.Provider{{Tool: tool, NeedsProject: tool == cursorName && m.repo == ""}},
		results: map[string]inventoryResult{}, directScan: true,
	}
	return m.askScan(m.sources)
}

func (m *Model) importReviewed(tool string) tea.Cmd {
	m.discoveryState = discoveryState{
		sources: []discovery.Provider{{Tool: tool}},
		results: map[string]inventoryResult{}, directScan: true,
	}
	return m.chooseFile(tool)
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
			if len(m.groups) > 0 {
				m.status = "Deselect Cursor or review imports with b before choosing a project"
				return nil
			}
			m.status = "Cursor needs a project. Press p or deselect Cursor."
			return nil
		}
		w := m.workspaceFor(p.Tool)
		work = append(work, w)
		fmt.Fprintf(&detail, "%s  ·  %s\n", agentName(p.Tool), scanRoot(w))
	}
	detail.WriteString(
		"\nCompare instructions, rules and skills with your Portable Library. " +
			"Memory sync runs separately. No files will change.",
	)
	return m.ask(scanPrompt, detail.String(), func() tea.Cmd {
		return m.scanFiles(work)
	})
}

func (m *Model) scanFiles(work []cli.Workspace) tea.Cmd {
	return m.run("Scanning configuration files", false, func(ctx context.Context) result {
		results := make(map[string]inventoryResult, len(work))
		for _, w := range work {
			if err := ctx.Err(); err != nil {
				return result{err: err}
			}
			var warnings strings.Builder
			var r inventoryResult
			r.items, r.err = w.Discover(ctx, &warnings)
			r.warnings = strings.TrimSpace(warnings.String())
			if r.err == nil && len(r.items) > 0 {
				r.estimates, r.err = w.InspectPortable(ctx, r.items)
			}
			if r.err != nil {
				r.items = nil
			}
			results[w.Tool] = r
		}
		return result{err: ctx.Err(), apply: func(ui *Model) { ui.finishScan(work, results) }}
	})
}

func (m *Model) finishScan(work []cli.Workspace, results map[string]inventoryResult) {
	if m.cancelPrompt != nil {
		m.cancelPrompt()
	}
	failed := 0
	for tool, r := range results {
		m.results[tool] = r
		if tool == claudeName {
			m.claudeSkipped = r.err != nil || r.warnings != ""
		}
		if r.err != nil {
			failed++
		}
	}
	if len(work) == 1 {
		w := work[0]
		if m.page == providers {
			m.pos = slices.IndexFunc(m.sources, func(p discovery.Provider) bool { return p.Tool == w.Tool })
		}
		m.openInventory(w, results[w.Tool], noteSource{})
		return
	}
	clear(m.selected)
	detail := "Enter opens results"
	if r := results[claudeName]; r.err == nil && r.warnings != "" {
		detail, _, _ = strings.Cut(r.warnings, "\n")
	}
	m.status = fmt.Sprintf("%d scanned · %d failed · %s", len(work)-failed, failed, detail)
}

func (m *Model) openInventory(w cli.Workspace, r inventoryResult, src noteSource) {
	var previous map[string]models.Artifact
	if m.page == scan && !m.privateScan() && src.path == "" && m.workspace == w {
		previous = make(map[string]models.Artifact, len(m.selected))
		for _, item := range m.items {
			if m.selected[item.ID] {
				previous[item.ID] = item
			}
		}
	}
	tool := w.Tool
	if src.topics {
		tool = topicKey
	}
	m.sourcePos = max(0, slices.IndexFunc(m.sources, func(p discovery.Provider) bool { return p.Tool == tool }))
	m.goTo(scan)
	m.workspace, m.items, m.diagnostics, m.sourceNote = w, r.items, r.warnings, src
	m.estimates = r.estimates
	for _, item := range r.items {
		if old, ok := previous[item.ID]; ok && m.blockedImport(item.ID) == "" && reflect.DeepEqual(item, old) {
			m.selected[item.ID] = true
		}
	}
	m.status, _, _ = strings.Cut(r.warnings, "\n")
	if r.err != nil {
		m.status = "Scan failed · " + r.err.Error()
		m.diagnostics = m.status
	} else if len(r.items) == 0 && m.status == "" {
		m.status = "No configuration files found"
		if m.privateScan() {
			m.status = "No memories found"
		}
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
		return append(lines, "i Import a Markdown file")
	}
	for _, p := range sources {
		if p.Tool == claudeName && report.ClaudeTopics > 0 {
			lines = append(lines, "Claude Code  ·  "+countLabel(report.ClaudeTopics, "topic")+" across projects")
			continue
		}
		if !p.Installed && !p.Configured {
			continue
		}
		switch p.Tool {
		case claudeName:
			lines = append(lines, "Claude Code  ·  Project topics")
		case codexName:
			lines = append(lines, "Codex  ·  Generated memory stays private")
		default:
			manual = append(manual, agentName(p.Tool))
		}
	}
	if len(manual) > 0 {
		lines = append(lines, strings.Join(manual, " · ")+"  ·  Markdown")
	}
	if len(lines) == 0 {
		return []string{"Open Memories to add a note.", "Press i to check agent profiles."}
	}
	return append(lines, "i Import files  →  Markdown file…")
}
