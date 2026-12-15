package tui

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const vaultPage = "Obsidian"

type vaultState struct {
	plan                   cli.VaultPlan
	project                string
	here, agents, reviewed bool
}

func (m *Model) openVault() tea.Cmd {
	p, err := cli.OpenVault()
	if err != nil {
		m.status = err.Error()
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
	p := m.vault.plan
	if len(p.Files) == 0 && m.vault.reviewed {
		return []row{{label: "Use for publishing only"}}
	}
	if len(p.Files) == 0 {
		if p.Connected() {
			return []row{{label: "Check saved selection"}, {label: "Replace folder or scope"}, {label: "Disconnect"}}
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
	case len(p.Files) > 0:
		f := p.Files[m.pos]
		m.show(f.Path, string(f.Data))
	case m.vault.reviewed:
		return m.reviewVault()
	case !p.Connected() || m.pos == 1:
		return m.pickFolder()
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
				return refreshed(ctx, "Disconnected · private copies retained", cli.SyncReport{})
			})
		})
	}
	return nil
}

func (m *Model) vaultKey(key string) tea.Cmd {
	v := &m.vault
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
		m.status = err.Error()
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
				return refreshed(ctx, "Connected for publishing only", report)
			}
			return refreshed(ctx, refreshStatus(report), report)
		})
	})
}
