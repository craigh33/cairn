package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const vaultPage = "Obsidian"

type vaultState struct {
	changes                []cli.VaultChange
	plan                   cli.VaultPlan
	project                string
	here, agents, reviewed bool
	fromOverview           bool
}

func (m *Model) openVault() tea.Cmd {
	p, err := cli.OpenVault()
	if err != nil {
		m.status = failedPrefix + err.Error()
		return nil
	}
	m.goTo(vaultPage)
	m.vault = vaultState{plan: p}
	if !p.Connected() {
		return m.pickFolder()
	}
	return nil
}

func (m *Model) pickFolder() tea.Cmd {
	p := m.vault.plan
	return m.input("Obsidian folder · preview", p.Folder(), func(dir string) tea.Cmd {
		m.page = vaultPage
		return m.run("Checking Obsidian notes", false, func(ctx context.Context) result {
			preview, err := p.Browse(ctx, dir)
			return result{err: err, apply: func(ui *Model) {
				ui.goTo(vaultPage)
				ui.vault = vaultState{plan: preview, reviewed: true}
				if len(preview.Files) == 0 {
					ui.status = "No notes to import · r Review publishing only"
				}
			}}
		})
	})
}

func (m *Model) vaultRows() []row {
	if m.vault.changes != nil {
		var rows []row
		for _, c := range m.vault.changes {
			rows = append(rows, row{label: c.Path + " · " + c.State})
		}
		return rows
	}
	p := m.vault.plan
	if len(p.Files) == 0 && m.vault.reviewed {
		return []row{{label: "Use for publishing only"}}
	}
	if len(p.Files) == 0 {
		if p.Connected() {
			return []row{
				{label: "Check saved selection"},
				{label: "Replace folder or scope"},
				{label: "Disconnect"},
				{label: "Review changes"},
			}
		}
		return []row{{label: "Choose folder"}}
	}
	rows := make([]row, 0, len(p.Files))
	for _, f := range p.Files {
		rows = append(rows, row{label: mark(m.selected[f.Path]) + p.Label(f.Path)})
	}
	return rows
}

func (m *Model) vaultEnter() tea.Cmd {
	p := m.vault.plan
	switch {
	case m.vault.changes != nil:
		c := m.vault.changes[m.pos]
		m.show(c.Path, c.Diff())
	case len(p.Files) > 0:
		f := p.Files[m.pos]
		m.show(f.Path, string(f.Data))
	case m.vault.reviewed:
		return m.reviewVault()
	case !p.Connected() || m.pos == 1:
		return m.pickFolder()
	case m.pos == 3:
		return m.vaultChanges()
	case m.pos == 0:
		return m.run("Checking Obsidian selection", false, func(ctx context.Context) result {
			status := p.Status(ctx)
			return result{apply: func(ui *Model) { ui.show("Obsidian selection", status) }}
		})
	default:
		return m.ask("Disconnect Obsidian?", cli.DisconnectVault, func() tea.Cmd {
			return m.run("Disconnecting Obsidian", true, func(ctx context.Context) result {
				if err := p.Disconnect(); err != nil {
					return result{err: err}
				}
				return vaultOverview(ctx, "Disconnected · private copies retained", cli.SyncReport{}, nil)
			})
		})
	}
	return nil
}

func (m *Model) vaultKey(key string) tea.Cmd {
	v := &m.vault
	if v.changes != nil {
		return m.resolveVault(key)
	}
	files := v.plan.Files
	if !v.reviewed || len(files) == 0 && key != "p" && key != "r" {
		return nil
	}
	m.status = ""
	switch key {
	case keySpace, " ":
		name := files[m.pos].Path
		if m.selected[name] {
			delete(m.selected, name)
		} else {
			m.selected[name] = true
		}
	case "a":
		if len(m.selected) == len(files) {
			clear(m.selected)
			return nil
		}
		for _, f := range files {
			m.selected[f.Path] = true
		}
	case "p":
		return m.input("Project · . for this repo, empty for personal", v.project, func(value string) tea.Cmd {
			m.page = vaultPage
			v.project = strings.TrimSpace(value)
			v.here = v.project == "."
			v.agents = false
			return nil
		})
	case "g":
		if v.project == "" {
			m.status = "Choose a project with p first"
			return nil
		}
		v.agents = !v.agents
	case "r":
		return m.reviewVault()
	}
	return nil
}

func (m *Model) vaultStatus() string {
	v := m.vault
	if v.changes != nil {
		return fmt.Sprintf("Change %d of %d · %s", m.pos+1, len(v.changes), v.changes[m.pos].State)
	}
	if !v.reviewed {
		return "Optional · local Markdown only"
	}
	scope := v.project
	if scope == "" {
		scope = "Personal notes"
	} else if v.here {
		scope = "Current project"
	}
	access := "agents off"
	if v.agents {
		access = "agents on"
	}
	return fmt.Sprintf("%d/%d selected · %s · %s", len(m.selected), len(v.plan.Files), scope, access)
}

func (m *Model) reviewVault() tea.Cmd {
	v, open := m.vault, m.open
	names := make([]string, 0, len(m.selected))
	for name := range m.selected {
		names = append(names, name)
	}
	p, err := v.plan.Select(names, v.project, v.here, v.agents)
	if err != nil {
		m.status = failedPrefix + err.Error()
		return nil
	}
	detail := "Refresh selected paths on launch and sync.\n"
	if len(names) == 0 {
		detail = ""
	}
	if p.Connected() {
		detail += "Replaces the previous connection. Private copies remain.\n"
	}
	return m.ask("Connect Obsidian?", detail+p.Details(), func() tea.Cmd {
		return m.run("Importing Obsidian notes", true, func(ctx context.Context) result {
			report, err := p.Apply(ctx, open)
			if err != nil {
				return result{err: err}
			}
			if len(names) == 0 {
				return vaultOverview(ctx, "Connected for publishing only", report, nil)
			}
			issues := vaultImportIssues(report, p.Skipped)
			return vaultOverview(ctx, refreshStatus(report, issues), report, issues)
		})
	})
}

func vaultOverview(ctx context.Context, message string, report cli.SyncReport, issues []syncIssue) result {
	next := refreshed(ctx, message, report)
	if next.err != nil {
		return next
	}
	return result{apply: func(ui *Model) {
		next.apply(ui)
		// A vault check supersedes only the previous vault findings, even when clean.
		ui.issues = slices.DeleteFunc(ui.issues, func(issue syncIssue) bool { return issue.vault })
		ui.issues = append(ui.issues, issues...)
	}}
}

func vaultImportIssues(report cli.SyncReport, skipped map[string]int) []syncIssue {
	var issues []syncIssue
	// The preview knows why files were skipped. Keep the reasons without retaining paths.
	for _, reason := range slices.Sorted(maps.Keys(skipped)) {
		n := skipped[reason]
		report.Skipped -= n
		issues = append(issues, syncIssue{
			summary: fmt.Sprintf("Pending · Obsidian · %d skipped · %s", n, reason),
			remedy:  "Check the Markdown files, then choose Replace folder or scope in Obsidian to review them again.",
		})
	}
	issues = append(issues, refreshIssues(report)...)
	for i := range issues {
		issues[i].vault = true
	}
	return issues
}

func reviewVaultSelection(ctx context.Context, open cli.OpenStore) (vaultState, error) {
	p, err := cli.OpenVault()
	if err != nil || !p.HasSelection() {
		return vaultState{}, err
	}
	pending, err := pendingVaultChanges(ctx, p, open)
	return vaultState{plan: p, changes: pending}, err
}

func pendingVaultChanges(ctx context.Context, p cli.VaultPlan, open cli.OpenStore) ([]cli.VaultChange, error) {
	changes, err := p.Changes(ctx, open)
	if err != nil {
		return nil, err
	}
	var pending []cli.VaultChange
	for _, c := range changes {
		if c.Pending() {
			pending = append(pending, c)
		}
	}
	return pending, nil
}

func (m *Model) vaultChanges() tea.Cmd {
	p, open := m.vault.plan, m.open
	return m.run("Comparing Obsidian notes", false, func(ctx context.Context) result {
		pending, err := pendingVaultChanges(ctx, p, open)
		return result{err: err, apply: func(ui *Model) {
			if len(pending) == 0 {
				ui.status = "No pending Obsidian changes"
				return
			}
			ui.pos = 0
			ui.vault.changes = pending
			ui.status = ""
		}}
	})
}

type vaultChoice struct {
	key, label, choice string
}

func (m *Model) vaultChoices() []vaultChoice {
	c := &m.vault.changes[m.pos]
	vault := vaultChoice{"v", "Vault", cli.KeepVault}
	unselect := vaultChoice{"u", "Unselect", cli.StopTracking}
	switch {
	case c.HasVaultCopy() && c.HasPrivateCopy():
		return []vaultChoice{{"l", localLabel, cli.KeepLocal}, vault, {"b", "Both", cli.KeepBoth}, unselect}
	case c.HasVaultCopy():
		return []vaultChoice{vault, unselect}
	case c.HasPrivateCopy():
		return []vaultChoice{{"m", "Move", ""}, unselect}
	default:
		return []vaultChoice{unselect}
	}
}

func (m *Model) vaultFooter() string {
	switch {
	case m.vault.changes != nil:
		actions := []string{"Enter Compare"}
		for _, a := range m.vaultChoices() {
			actions = append(actions, a.key+" "+a.label)
		}
		return strings.Join(append(actions, "Esc Defer"), "  ")
	case m.vault.reviewed && len(m.vault.plan.Files) == 0:
		return "Enter Review  p Scope  r Review  Esc Back"
	case len(m.vault.plan.Files) == 0:
		return "Enter Open  Esc Back"
	case m.vault.project == "":
		return "Space Pick  a All  p Project  r Review  Enter View  Esc Back"
	default:
		return "Space Pick  a All  p Project  g Agents  r Review  Enter View  Esc Back"
	}
}

func (m *Model) resolveVault(key string) tea.Cmd {
	for _, a := range m.vaultChoices() {
		if a.key != key {
			continue
		}
		if key == "m" {
			return m.input("New relative Markdown path", "", func(name string) tea.Cmd {
				m.page = vaultPage
				return m.previewChoice("", name)
			})
		}
		return m.previewChoice(a.choice, "")
	}
	return nil
}

func (m *Model) previewChoice(choice, name string) tea.Cmd {
	c, open := m.vault.changes[m.pos], m.open
	overview := m.vault.fromOverview
	nextID := m.vault.changes[(m.pos+1)%len(m.vault.changes)].ID
	return m.run("Preparing Obsidian review", false, func(ctx context.Context) result {
		var r cli.VaultResolution
		var err error
		if name != "" {
			r, err = c.Relink(ctx, name)
		} else {
			r, err = c.Resolve(ctx, open, choice)
		}
		return result{err: err, apply: func(ui *Model) {
			ui.ask("Apply Obsidian choice?", r.Details(), func() tea.Cmd {
				return ui.run("Resolving Obsidian change", true, func(ctx context.Context) result {
					if err := r.Apply(ctx, open); err != nil {
						return result{err: err}
					}
					if !overview {
						return refreshed(ctx, "Obsidian change reviewed · x Check remaining changes", cli.SyncReport{})
					}
					return reviewQueue(
						ctx,
						open,
						reviewCursor{nextVaultID: nextID, saved: "Obsidian change reviewed"},
					)
				})
			})
		}}
	})
}

func (m *Model) leaveVault() {
	switch {
	case !m.vault.fromOverview:
		m.vault = vaultState{}
		m.goTo(settings)
	case len(m.conflicts) > 0:
		m.goTo(conflictPage)
		m.pos = len(m.conflicts)
	default:
		m.goTo(home)
	}
}
