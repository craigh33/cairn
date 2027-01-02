package tui

import (
	"context"
	"fmt"
	"slices"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const conflictPage = "Needs review"

func (m *Model) openConflicts() tea.Cmd {
	open := m.open
	return m.run("Comparing memory versions", false, func(ctx context.Context) result {
		return reviewQueue(ctx, open, reviewCursor{})
	})
}

// Only Overview reviews continue across sources. A manual file or a review
// started from Settings stays scoped to that action.
type reviewCursor struct {
	key, nextVaultID string
	saved            string
	fromSettings     bool
}

// Rebuild from read-only comparisons. Sync could import an unrelated change.
func reviewQueue(ctx context.Context, open cli.OpenStore, after reviewCursor) result {
	var list []cli.MemoryConflict
	if !after.fromSettings {
		var err error
		list, err = cli.Conflicts(ctx, open, cli.ReviewedInput{})
		if err != nil {
			if after.saved != "" {
				return reviewReloadFailed()
			}
			return result{err: err}
		}
	}
	v, vaultErr := reviewVaultSelection(ctx, open)
	next := after.show(ctx, list, v, vaultErr)
	if after.nextVaultID == "" || vaultErr != nil {
		return next
	}
	return result{apply: func(ui *Model) {
		next.apply(ui)
		// Only the selected paths were rechecked. Keep warnings from the folder preview.
		ui.issues = slices.DeleteFunc(
			ui.issues,
			func(issue syncIssue) bool { return issue.vault == vaultSelectionIssue },
		)
		if n := len(v.changes); n > 0 {
			ui.issues = append(ui.issues, vaultChangeIssue(n))
		}
	}}
}

func (after reviewCursor) show(ctx context.Context, list []cli.MemoryConflict, v vaultState, vaultErr error) result {
	if after.fromSettings && len(v.changes) > 0 {
		after.saved += " · x Check remaining changes"
	}
	if after.fromSettings || len(list) == 0 && len(v.changes) == 0 {
		return after.complete(ctx, vaultErr)
	}
	return result{apply: func(ui *Model) {
		ui.vault = v
		ui.vault.fromOverview = true
		pos := after.nextMemory(list)
		if len(v.changes) > 0 && (pos < 0 || after.nextVaultID != "") {
			ui.goTo(vaultPage)
			ui.conflicts = list
			next := slices.IndexFunc(v.changes, func(c cli.VaultChange) bool { return c.ID == after.nextVaultID })
			ui.pos = max(0, next)
		} else {
			ui.showConflicts(list)
			ui.pos = max(0, pos)
		}
		if vaultErr != nil {
			ui.status = "Obsidian unavailable · check Settings"
		}
	}}
}

func (after reviewCursor) complete(ctx context.Context, vaultErr error) result {
	if after.saved == "" {
		return result{apply: func(ui *Model) {
			ui.status = "No pending memory conflicts"
			if vaultErr != nil {
				ui.status = "Obsidian unavailable · check Settings"
			}
		}}
	}
	message := after.saved
	if vaultErr != nil {
		message = "Saved · Obsidian unavailable · check Settings"
	}
	done := refreshed(ctx, message, cli.SyncReport{})
	if done.err != nil {
		return reviewReloadFailed()
	}
	return done
}

// The write succeeded. Never offer the old confirmation a second time.
func reviewReloadFailed() result {
	return result{apply: func(ui *Model) {
		ui.goTo(home)
		ui.status = "Saved · reload failed · x Retry"
	}}
}

// Conflicts are ordered by key. Continue beyond the saved item even if a
// sibling disappeared, then wrap to the first actionable row.
func (after reviewCursor) nextMemory(list []cli.MemoryConflict) int {
	if after.saved == "" && len(list) > 0 {
		return 0
	}
	first := -1
	for i, c := range list {
		if c.Blocked {
			continue
		}
		if c.Key > after.key {
			return i
		}
		if first == -1 {
			first = i
		}
	}
	return first
}

func (m *Model) showConflicts(list []cli.MemoryConflict) {
	m.goTo(conflictPage)
	m.conflicts = list
}

func (m *Model) conflictRows() []row {
	var rows []row
	for _, c := range m.conflicts {
		label := fmt.Sprintf("%.6s · %s · %s", c.ID, agentName(c.Source), scopeLabel(c.Scope()))
		rows = append(rows, row{label: label, hint: c.Reason})
	}
	if n := len(m.vault.changes); n > 0 {
		rows = append(rows, row{label: "Obsidian · " + countLabel(n, "change"), hint: "Enter Review"})
	}
	return rows
}

func (m *Model) conflictStatus() string {
	if m.page != conflictPage || m.width >= narrow || m.pos >= len(m.conflicts) {
		return ""
	}
	if m.conflicts[m.pos].Blocked {
		return m.conflicts[m.pos].Reason
	}
	if m.conflicts[m.pos].Deleted() {
		return "m Keep deleted i Restore e Merge"
	}
	return "m Mine  i Incoming  e Merge"
}

func (m *Model) conflictFooter() string {
	if m.pos >= len(m.conflicts) {
		return "Enter Review Obsidian changes  Esc Back"
	}
	if m.conflicts[m.pos].Blocked {
		return "Enter Inspect  f Full  Esc Back"
	}
	if m.conflicts[m.pos].Deleted() {
		return "Enter Inspect  f Full  m Keep deleted  i Restore  e Merge  Esc Defer"
	}
	return "Enter Diff  f Full  m Mine  i Incoming  e Merge  Esc Defer"
}

func (m *Model) conflictKey(key string) tea.Cmd {
	if m.pos >= len(m.conflicts) {
		if key == keyEnter && len(m.vault.changes) > 0 {
			m.goTo(vaultPage)
		}
		return nil
	}
	c := m.conflicts[m.pos]
	if key == keyEnter {
		m.show(conflictPage, c.Diff())
		return nil
	}
	if key == "f" {
		m.show(conflictPage, c.Details())
		return nil
	}
	if c.Blocked {
		return nil
	}
	switch key {
	case "m":
		return m.reviewDecision(c, "mine", "")
	case "i":
		return m.reviewDecision(c, "incoming", "")
	case "e":
		m.area = textarea.New()
		m.area.Prompt = "  "
		m.area.MaxHeight = 0
		m.area.ShowLineNumbers = false
		m.resize()
		m.area.SetValue(c.Mine())
		if m.area.Value() != c.Mine() {
			m.status = "Use CLI --merge for exact text"
			return nil
		}
		m.page, m.back, m.prompt = edit, conflictPage, "Merge privately"
		m.submit = func(value string) tea.Cmd { return m.reviewDecision(c, "merge", value) }
		return m.area.Focus()
	}
	return nil
}

func (m *Model) reviewDecision(c cli.MemoryConflict, choice, body string) tea.Cmd {
	d, err := c.Decide(choice, body)
	if err != nil {
		m.status = err.Error()
		return nil
	}
	open, overview := m.open, m.vault.fromOverview
	return m.ask("Resolve private memory?", d.Details(), func() tea.Cmd {
		return m.run("Saving private decision", true, func(ctx context.Context) result {
			if e := d.Apply(ctx, open); e != nil {
				return result{apply: func(ui *Model) { ui.goTo(home); ui.status = e.Error() + " · x Review" }}
			}
			if !overview {
				return refreshed(ctx, "Memory reviewed", cli.SyncReport{})
			}
			return reviewQueue(ctx, open, reviewCursor{key: c.Key, saved: "Memory reviewed"})
		})
	})
}
