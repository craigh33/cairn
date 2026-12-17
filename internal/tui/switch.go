package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	switchAgent     = "Switch agent"
	currentCheckout = "Current checkout"
)

type switchState struct {
	projects    []string
	synced      string
	index       int
	recall      bool
	onStart     bool
	capture     bool
	setup       cli.ProjectSetup
	levels      []memoryLevel
	singlePos   int
	singleIndex int
}

func (m *Model) chooseAgent() tea.Cmd {
	if !slices.ContainsFunc(
		service.ProjectAgents(),
		func(tool string) bool { return slices.Contains(m.prefs.Portable.Providers, tool) },
	) {
		m.status = "Enable Claude, Codex or Antigravity in Settings"
		return nil
	}
	open := m.open
	return m.run("Finding project memories and skills", false, func(ctx context.Context) result {
		choices, err := cli.SwitchProjects(ctx, open)
		if err == nil && len(choices.Setup.Agents) == 0 {
			return result{err: errors.New("providers changed, reopen Cairn")}
		}
		return result{err: err, apply: func(ui *Model) {
			ui.goTo(switchAgent)
			ui.switcher = switchState{projects: choices.Projects, synced: choices.Synced, setup: choices.Setup}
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
	for i, agent := range m.switcher.setup.Agents {
		hint := agent.Label()
		if m.switcher.index != 0 {
			hint = "Preview a different project"
		}
		label := "Use with " + switchLabel(agent.Tool)
		if m.switcher.levels != nil {
			label = switchLabel(agent.Tool) + " · " + m.switcher.levels[i].label()
		}
		rows = append(rows, row{label: label, hint: hint})
	}
	return rows
}

// The header already identifies the project. If space is tight, prioritise
// the hint for switching to an existing set of synced notes.
func (s switchState) projectLines(lines []string, room int) []string {
	if room <= 0 {
		return lines
	}
	project := s.projects[s.index]
	if s.synced == "" || room > 1 {
		lines = append(lines, "Project · "+project)
		room--
	}
	if s.synced != "" {
		if project == s.synced {
			lines = append(lines, "Synced Claude notes · m Memory")
		} else {
			lines = append(lines, "p  Cycle to synced Claude notes · "+s.synced)
		}
		room--
	}
	if room > 0 {
		lines = append(lines, "")
	}
	return lines
}

// Even the smallest supported screen has room for one agent and all three
// choices. Keep the full list for navigation when only the current row fits.
func (m *Model) switchDetails(lines []string, p palette) []string {
	s := m.switcher
	if s.levels != nil {
		return m.setupDetails(lines)
	}
	agent := s.setup.Agents[m.pos]
	options := []string{
		"m " + mark(s.recall) + "Project memory access",
		"s " + mark(s.onStart) + "Refresh at session start",
		"c " + mark(s.capture) + "Suggest rules from prompts",
	}
	replacesCapture := s.onStart && !s.capture && agent.Capture
	count := m.bodyHeight()
	if len(lines)+len(options) > count {
		label := fmt.Sprintf("↑↓ %d/%d  %s", m.pos+1, len(lines), switchLabel(agent.Tool))
		lines = []string{p.focus.Width(m.bodyWidth()).Render(label)}
	}
	lines = s.projectLines(lines, count-len(lines)-len(options))
	compactWarning := m.width < narrow || len(lines)+len(options) == count
	if replacesCapture && compactWarning {
		options[1] = "s " + mark(true) + "Startup replaces capture"
	}
	lines = append(lines, options...)
	if replacesCapture && !compactWarning {
		lines = append(lines, "Startup alone replaces the capture hook.")
	}
	if len(s.projects) > 1 {
		lines = append(lines, fmt.Sprintf("p  Change project (%d of %d)", s.index+1, len(s.projects)))
	}
	if s.index == 0 {
		if m.width < narrow {
			lines = append(lines, agent.Label())
		} else {
			lines = append(lines, "Skill file · "+agent.Skill)
		}
	}
	if m.width < narrow {
		return append(lines, "Personal notes are excluded.")
	}
	return append(lines, "",
		"m adds the Cairn memory skill. Personal notes are excluded.",
		"Any process here can use approved project memory access.",
	)
}

func (m *Model) switchTitle() string {
	s := m.switcher
	if s.levels != nil {
		return "Set up agents · Project memory"
	}
	if s.index != 0 {
		return switchAgent + " · other project"
	}
	if s.setup.Access {
		if m.width < narrow {
			return switchAgent + " · access approved"
		}
		return switchAgent + " · memory access approved"
	}
	return switchAgent + " · memory access off"
}

func (s switchState) previewStatus() string {
	switch {
	case s.capture:
		return "Preview · memory+startup+capture"
	case s.onStart:
		return "Preview · memory+startup"
	case s.recall:
		return "Preview · skills and memory"
	default:
		return "Preview · skills only"
	}
}

func (m *Model) switchKey(key string) tea.Cmd {
	s := &m.switcher
	m.status = ""
	switch {
	case key == "i":
		m.show(currentCheckout, s.setup.Summary())
	case key == "p":
		s.index = (s.index + 1) % len(s.projects)
	case s.levels != nil:
		s.levels[m.pos] = s.levels[m.pos].choose(key)
	case key == "a":
		s.singlePos, s.singleIndex = m.pos, s.index
		s.levels = make([]memoryLevel, len(s.setup.Agents))
	default:
		m.toggleSwitchOption(key)
	}
	return nil
}

func (m *Model) toggleSwitchOption(key string) {
	switch key {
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
}

func (s switchState) selection(pos int) cli.SwitchOptions {
	project := s.projects[s.index]
	return cli.SwitchOptions{Tool: s.setup.Agents[pos].Tool, Project: project, Synced: project == s.synced}
}

func (m *Model) previewSwitch() tea.Cmd {
	s, open := m.switcher, m.open
	if s.levels != nil {
		return m.previewProjectSetup()
	}
	opts := s.selection(m.pos)
	opts.Recall, opts.OnStart, opts.Capture = s.recall, s.onStart, s.capture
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
			if plan.Recall && (ui.width < narrow || ui.bodyHeight() < 10) {
				detail = "Any process here can read and\nedit project notes.\n" + detail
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
	return fmt.Sprintf("Start a new %s session.\nSearchable project memories · %d\n\n%s",
		switchLabel(plan.Tool), plan.Memories, plan.MemoryHelp())
}

func syncedHint(synced string, projects []string) string {
	if slices.Contains(projects, synced) {
		return "Press Esc then p until the project is " + synced + "\n"
	}
	return "Reopen Switch agent to refresh the project list.\n"
}

func switchDetail(plan cli.SwitchPlan, projects []string) string {
	var b strings.Builder
	if plan.Synced != "" {
		b.WriteString(syncedHint(plan.Synced, projects))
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
