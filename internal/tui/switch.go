package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const switchAgent = "Switch agent"

type switchState struct {
	projects []string
	synced   string
	index    int
	recall   bool
	onStart  bool
	capture  bool
	tools    []string
}

func (m *Model) chooseAgent() tea.Cmd {
	var tools []string
	for _, tool := range service.ProjectAgents() {
		if slices.Contains(m.prefs.Portable.Providers, tool) {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		m.status = "Enable Claude, Codex or Antigravity in Settings"
		return nil
	}
	open := m.open
	return m.run("Finding project memories and skills", false, func(ctx context.Context) result {
		choices, err := cli.SwitchProjects(ctx, open)
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(switchAgent)
			ui.switcher = switchState{projects: choices.Projects, synced: choices.Synced, tools: tools}
		}}
	})
}

func switchLabel(tool string) string {
	if tool == antigravityName {
		return "Antigravity"
	}
	if tool == codexName {
		return "Codex"
	}
	return "Claude Code"
}

func (m *Model) switchRows() []row {
	var rows []row
	for _, tool := range m.switcher.tools {
		rows = append(rows, row{label: "Use with " + switchLabel(tool), hint: "Preview project skills"})
	}
	return rows
}

func (m *Model) switchDetails(lines []string) []string {
	s := m.switcher
	lines = append(lines, "Project · "+s.projects[s.index])
	if s.synced != "" {
		if s.projects[s.index] == s.synced {
			lines = append(lines, "Synced Claude notes · m Memory")
		} else {
			lines = append(lines, "p  Cycle to synced Claude notes · "+s.synced)
		}
	}
	lines = append(lines, mark(s.recall)+"Cairn memory skill")
	lines = append(lines, mark(s.onStart)+"Refresh at session start")
	lines = append(lines, mark(s.capture)+"Suggest project preferences")
	if len(s.projects) > 1 {
		lines = append(lines, fmt.Sprintf("p  Change project (%d of %d)", s.index+1, len(s.projects)))
	}
	return append(
		lines,
		"",
		"Review all compatible skills together.",
		"The optional skill can search and save",
		"project notes through the Cairn CLI.",
	)
}

func (m *Model) switchKey(key string) tea.Cmd {
	switch key {
	case "p":
		m.switcher.index = (m.switcher.index + 1) % len(m.switcher.projects)
	case "c":
		m.switcher.capture = !m.switcher.capture
		if m.switcher.capture {
			m.switcher.recall = true
			m.switcher.onStart = true
		}
	case "s":
		m.switcher.onStart = !m.switcher.onStart
		if !m.switcher.onStart {
			m.switcher.capture = false
		}
		if m.switcher.onStart {
			m.switcher.recall = true
		}
	case "m", keySpace, " ":
		m.switcher.recall = !m.switcher.recall
		if !m.switcher.recall {
			m.switcher.onStart = false
			m.switcher.capture = false
		}
	}
	return nil
}

func (m *Model) previewSwitch() tea.Cmd {
	s, open := m.switcher, m.open
	opts := cli.SwitchOptions{
		Tool:    s.tools[m.pos],
		Project: s.projects[s.index],
		Synced:  s.projects[s.index] == s.synced,
		Recall:  s.recall,
		OnStart: s.onStart,
		Capture: s.capture,
	}
	return m.run("Comparing project skills", false, func(ctx context.Context) result {
		plan, err := cli.PrepareSwitch(ctx, opts, open)
		if err != nil {
			return result{err: err}
		}
		detail := switchDetail(plan, s.projects)
		return result{apply: func(ui *Model) {
			if !plan.Changed() {
				ui.show("Project status", detail)
				return
			}
			ui.ask("Use with "+switchLabel(plan.Tool)+"?", detail, func() tea.Cmd {
				return ui.run("Setting up project skills", true, func(ctx context.Context) result {
					if err := plan.Apply(); err != nil {
						return result{err: err}
					}
					return switchComplete(ctx, plan)
				})
			})
		}}
	})
}

func switchComplete(ctx context.Context, plan cli.SwitchPlan) result {
	title := "Ready for " + switchLabel(plan.Tool)
	next := refreshed(ctx, title+" · Start a new session", cli.SyncReport{})
	if next.err != nil || !plan.Recall {
		return next
	}
	return result{apply: func(ui *Model) {
		next.apply(ui)
		ui.status = ""
		ui.show(title, memoryHelp(plan))
	}}
}

func memoryHelp(plan cli.SwitchPlan) string {
	return fmt.Sprintf("Start a new %s session in this repository.\nSearchable project memories · %d\n\n%s",
		switchLabel(plan.Tool), plan.Memories, plan.MemoryHelp())
}

func switchDetail(plan cli.SwitchPlan, projects []string) string {
	var b strings.Builder
	if plan.Synced != "" {
		if slices.Contains(projects, plan.Synced) {
			fmt.Fprintf(&b, "Press Esc then p until the project is %s\n", plan.Synced)
		} else {
			b.WriteString("Reopen Switch agent to refresh the project list.\n")
		}
	} else if plan.Recall && !plan.Changed() {
		b.WriteString(memoryHelp(plan) + "\n\n")
	}
	b.WriteString(plan.Summary())
	for _, file := range plan.Files() {
		appendChange(&b, plan.Review, file)
	}
	for _, file := range plan.Library.Files() {
		if file.Path != "cairn.json" {
			appendChange(&b, plan.Library, file)
		}
	}

	return b.String()
}
