package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const switchAgent = "Switch agent"

type switchState struct {
	projects []string
	index    int
	recall   bool
	tools    []string
}

func (m *Model) chooseAgent() tea.Cmd {
	var tools []string
	for _, tool := range []string{codexName, claudeName} {
		if slices.Contains(m.prefs.Portable.Providers, tool) {
			tools = append(tools, tool)
		}
	}
	if len(tools) == 0 {
		m.status = "Enable Claude or Codex in Settings"
		return nil
	}
	return m.run("Finding project memories and skills", false, func(_ context.Context) result {
		projects, err := cli.SwitchProjects()
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(switchAgent)
			ui.switcher = switchState{projects: projects, tools: tools}
		}}
	})
}

func switchLabel(tool string) string {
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
	lines = append(lines, "Project · "+s.projects[s.index], mark(s.recall)+"Cairn memory skill")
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
	case "m", keySpace, " ":
		m.switcher.recall = !m.switcher.recall
	}
	return nil
}

func (m *Model) previewSwitch() tea.Cmd {
	s, open := m.switcher, m.open
	opts := cli.SwitchOptions{Tool: s.tools[m.pos], Project: s.projects[s.index], Recall: s.recall}
	return m.run("Comparing project skills", false, func(ctx context.Context) result {
		plan, err := cli.PrepareSwitch(ctx, opts, open)
		if err != nil {
			return result{err: err}
		}
		var b strings.Builder
		b.WriteString(plan.Summary())
		for _, file := range plan.Files() {
			appendChange(&b, plan.Review, file)
		}
		for _, file := range plan.Library.Files() {
			if file.Path != "cairn.json" {
				appendChange(&b, plan.Library, file)
			}
		}
		return result{apply: func(ui *Model) {
			if !plan.Changed() {
				ui.show("Project status", b.String())
				return
			}
			ui.ask("Use with "+switchLabel(opts.Tool)+"?", b.String(), func() tea.Cmd {
				return ui.run("Setting up project skills", true, func(ctx context.Context) result {
					if err := plan.Apply(); err != nil {
						return result{err: err}
					}
					return refreshed(
						ctx,
						"Ready for "+switchLabel(opts.Tool)+" · Start a new session",
						cli.SyncReport{},
					)
				})
			})
		}}
	})
}
