package tui

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/craigh33/cairn/internal/cli"
)

const failedPrefix = "Failed · "

type vaultIssue uint8

const (
	noVaultIssue vaultIssue = iota
	vaultSelectionIssue
	vaultPreviewIssue
)

type syncIssue struct {
	summary, remedy string
	vault           vaultIssue
	// Only a full refresh can confirm a deletion or a batch import without an individual ID.
	savedIDs []string
}

func refreshIssues(report cli.SyncReport) []syncIssue {
	var issues []syncIssue
	add := func(summary, remedy string) {
		issues = append(issues, syncIssue{summary: summary, remedy: remedy})
	}
	if report.GitUnavailable {
		add("Failed · Git sync unavailable",
			"Check the Git destination and connection. Press r on Overview to retry.")
	}
	if n := report.GitPending; n > 0 {
		add(fmt.Sprintf("Pending · Git · %d need review", n),
			"Run cairn repo sync review to inspect pending changes.")
	}
	if n := report.HookReview; n > 0 {
		add("Pending · "+countLabel(n, "startup hook")+" missing or changed",
			"Open Agents to review the affected connections and hook trust.")
	}
	if report.SkillCleanup {
		add("Failed · Module skills may still be active",
			"Check the affected provider directories for skills that need manual cleanup.")
	}
	if n := report.SkillSkipped; n > 0 {
		add("Pending · "+countLabel(n, "module skill")+" skipped",
			"Review skills in each affected module. Press r on Overview to retry.")
	}
	if n := report.ModuleErrors; n > 0 {
		add(failedPrefix+countLabel(n, "module error"),
			"Check access to the source folder or repository, then press r on Overview.")
	}
	if n := report.ModuleReview; n > 0 {
		add("Pending · "+countLabel(n, "module update")+" to review",
			"Open the affected module and review Source & updates.")
	}
	if n := report.ModuleWarnings; n > 0 {
		add("Pending · "+countLabel(n, "module validation warning"),
			"Run cairn source check DIRECTORY on the source folder.")
	}
	// VaultPending counts both conflicts and skipped selections. Only the
	// latter and missing paths are part of Skipped. Report them with the vault.
	vaultSkipped := report.VaultMissing + report.VaultPending - report.VaultConflicts
	skipped := report.Skipped - report.SkillSkipped - vaultSkipped
	if report.VaultUnavailable {
		skipped--
		issues = append(issues, syncIssue{
			summary: "Failed · Obsidian unavailable",
			remedy:  "Check the vault location and read permissions. Press r on Overview to retry.",
			vault:   vaultSelectionIssue,
		})
	}
	if n := len(report.Conflicts) - report.VaultConflicts; n > 0 {
		add("Pending · "+countLabel(n, "conflict")+" · x Review",
			"Press x on Overview to compare the private and incoming versions.")
	}
	if n := report.VaultMissing + report.VaultPending; n > 0 {
		issues = append(issues, vaultChangeIssue(n))
	}
	if n := report.Withheld; n > 0 {
		add(fmt.Sprintf("Pending · %d withheld from .cairn", n),
			"Check Memory details for missing or changed copies. Review conflicts with x on Overview. "+
				"Restore missing files and their manifest entries from backup before retrying with r. "+
				"Some notes stay private by design.")
	}
	if skipped > 0 {
		add(fmt.Sprintf("Pending · %d skipped", skipped),
			"Check source files for unreadable or unsupported content and remove any secrets before retrying.")
	}
	return issues
}

func vaultChangeIssue(n int) syncIssue {
	return syncIssue{
		summary: "Pending · Obsidian · " + countLabel(n, "change") + " · x Review",
		remedy:  "Press x on Overview to check changed, moved or missing vault notes.",
		vault:   vaultSelectionIssue,
	}
}

func (m *Model) savedSyncIssue(err error, deleted bool, id string) {
	// A successful write can still leave an older copy withheld. Only a freshly
	// loaded memory list can confirm those specific revisions were published.
	i := slices.IndexFunc(m.issues, func(issue syncIssue) bool { return len(issue.savedIDs) > 0 })
	var pending []string
	if i >= 0 {
		pending = m.issues[i].savedIDs
		m.issues = slices.Delete(m.issues, i, i+1)
		if m.page == notes {
			pending = slices.DeleteFunc(pending, func(key string) bool {
				return key != "" && m.delivery[key].Copy == cli.CopyCurrent
			})
		}
	}
	if err == nil {
		if len(pending) > 0 {
			m.issues = append(m.issues, syncIssue{
				summary:  "Pending · Earlier sync",
				remedy:   "An earlier change was saved locally and may still need sync. Press r on Overview to check its current status.",
				savedIDs: pending,
			})
		}
		return
	}
	if !slices.Contains(pending, id) {
		pending = append(pending, id)
	}
	summary := "Saved locally · Sync failed"
	if deleted {
		summary = "Deleted locally · Sync failed"
	}
	remedy := "On Overview, press r. This retries sync only. Your change is already saved."
	if !errors.Is(err, cli.ErrImportSync) {
		remedy += " " + clean(err.Error())
	}
	issue := syncIssue{summary: summary, savedIDs: pending, remedy: remedy}
	m.status = issue.summary + "\n" + issue.remedy
	m.issues = append([]syncIssue{issue}, m.issues...)
}

func (m *Model) issueRow() row {
	return row{
		label: countLabel(len(m.issues), "issue") + " · Enter to review",
		open: func() tea.Cmd {
			m.statusReview = &statusReview{title: "Sync issues", text: m.issueDetails()}
			return nil
		},
	}
}

func (m *Model) issueDetails() string {
	var entries []string
	for _, issue := range m.issues {
		entries = append(entries, issue.summary+"\n"+issue.remedy)
	}
	return strings.Join(entries, "\n\n")
}

func (p palette) status(message string, width int, expand bool) (string, string) {
	style := p.quiet
	switch {
	case strings.HasPrefix(message, "Failed"), strings.Contains(message, " · Sync failed"):
		style = p.failed
	case strings.HasPrefix(message, "Pending"), strings.HasPrefix(message, "Sharing changed"):
		style = p.alert
	case strings.HasPrefix(message, "Saved"),
		strings.HasPrefix(message, "Memory saved"),
		strings.HasPrefix(message, "Settings saved"):
		style = p.saved
	}
	var first string
	if title, detail, ok := strings.Cut(message, "\n"); expand && ok && ansi.StringWidth(clean(title)) <= width {
		first, message = clean(title), clean(detail)
	} else {
		message = clean(message)
		if expand && ansi.StringWidth(message) > width {
			first, message, _ = strings.Cut(ansi.Wrap(message, width, ""), "\n")
			message = clean(message)
		}
	}
	if ansi.StringWidth(message) > width {
		const more = " · F2 More"
		label, _, _ := strings.Cut(ansi.Wrap(message, width-ansi.StringWidth(more), ""), "\n")
		message = strings.TrimRight(label, " ·") + more
	}
	// Styling an empty line can add escape codes that displace the approval choices.
	if first == "" {
		return "", style.Render(message)
	}
	if local, _, ok := strings.Cut(first, " · Sync failed"); ok {
		return p.saved.Render(local) + " · " + p.failed.Render("Sync failed"), p.quiet.Render(message)
	}
	return style.Render(first), style.Render(message)
}

// A status review never replaces the current editor, approval or navigation stack.
type statusReview struct {
	title, text string
	offset      int
}

const statusChrome = 6

func (r *statusReview) lines(width int) []string {
	return strings.Split(ansi.Hardwrap(ansi.Wrap(r.text, width, ""), width, true), "\n")
}

func (m *Model) reviewStatusKey(key string) tea.Cmd {
	r := m.statusReview
	if r == nil {
		if status := m.importStatus(m.pageStatus()); status != "" {
			m.statusReview = &statusReview{title: "Status details", text: clean(status)}
		}
		return nil
	}
	count := m.height - statusChrome
	last := max(0, len(r.lines(m.contentWidth()))-count)
	r.offset = min(r.offset, last)
	switch key {
	case keyEsc, "f2", keyEnter:
		m.statusReview = nil
		return m.resumeInput()
	case keyUp, "k":
		r.offset = max(0, r.offset-1)
	case keyDown, "j":
		r.offset = min(last, r.offset+1)
	case keyPgUp:
		r.offset = max(0, r.offset-count+1)
	case keyPgDown:
		r.offset = min(last, r.offset+count-1)
	case keyHome:
		r.offset = 0
	case keyEnd:
		r.offset = last
	}
	return nil
}

// Restart the cursor after a reader has intercepted input and blink messages.
func (m *Model) resumeInput() tea.Cmd {
	switch m.page {
	case entry:
		return m.field.Focus()
	case edit:
		return m.area.Focus()
	default:
		return nil
	}
}

func (r *statusReview) view(p palette, width, height int, footer string) tea.View {
	lines := r.lines(width)
	count := height - statusChrome
	start := min(r.offset, max(0, len(lines)-count))
	end := min(len(lines), start+count)
	rule := p.quiet.Render(strings.Repeat("─", width))
	progress := fmt.Sprintf("Lines %d–%d of %d", start+1, end, len(lines))
	rows := []string{p.accent.Render(r.title), rule, p.quiet.Render(progress)}
	rows = append(rows, lines[start:end]...)
	for len(rows) < count+3 {
		rows = append(rows, "")
	}
	rows = append(rows, rule, p.quiet.Render(footer))
	screen := tea.NewView("  " + strings.Join(rows, "\n  "))
	screen.AltScreen = true
	return screen
}
