package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const (
	reviewSetup = "Set up project memory?"
	switchHelp  = `Switch agent
a      Set up multiple agents
p      Cycle through projects
i      Inspect current setup

Enter previews compatible skills for one agent. Use m to include project memory, s for startup refresh and c to suggest rules from prompts. Start with all options unchecked to review skills only.

Use a to set up project memory for several agents in one review. This leaves other project skills out.`
	setupHelp = `Space  Cycle through levels
m      Memory and Cairn skill
s      Memory + startup refresh
c      Startup + prompt checks
p      Cycle through projects
i      Inspect current setup

Press the same letter again to skip an agent. Skipping an agent leaves its hooks alone. It can still use shared access. Other project skills stay out of this review.

Memory access applies to the whole checkout. Any local process here can read and edit eligible project notes. Some agents share skill files. Check hook trust in each client.

Enter  Review before saving
Esc    Go back without saving`
)

type memoryLevel int

const (
	skipSetup memoryLevel = iota
	setupMemory
	setupStartup
	setupCapture
)

func (l memoryLevel) label() string {
	return [...]string{"Skip", "Memory", "Startup", "Capture"}[l]
}

func (l memoryLevel) choose(key string) memoryLevel {
	var choice memoryLevel
	switch key {
	case keySpace, " ":
		return (l + 1) % (setupCapture + 1)
	case "m":
		choice = setupMemory
	case "s":
		choice = setupStartup
	case "c":
		choice = setupCapture
	default:
		return l
	}
	if l == choice {
		return skipSetup
	}
	return choice
}

func (m *Model) switchFooter() string {
	if m.switcher.levels != nil {
		if m.width < narrow {
			return "Space Cycle  Enter Review  ? Esc"
		}
		return "↑↓ Agent  Space Cycle  i Status  p Project  Enter Review  ? Esc Back"
	}
	if m.width < narrow {
		return "a Agents i Status  Enter Preview"
	}
	return "↑↓ Agent  a Multiple agents  i Status  p Project  Enter Preview  Esc"
}

func (m *Model) setupDetails(lines []string) []string {
	s := m.switcher
	lines = append(lines, "m Memory   s Startup   c Capture")
	lines = s.projectLines(lines, m.bodyHeight()-len(lines))
	if m.width < narrow {
		return append(lines, "i Status · ? Help", "Access covers this checkout.", "Only the Cairn skill and hooks.")
	}
	return append(lines,
		"Choose a level for each agent. Press its letter again to skip.",
		"Only the Cairn skill and selected hooks are included.",
		"Any process in this checkout can use approved memory access.",
		"Other agents can share the same skill file.",
	)
}

func (m *Model) setupStatus() string {
	switch m.switcher.levels[m.pos] {
	case setupMemory:
		return "Cairn skill · Keep hook files"
	case setupStartup:
		if m.switcher.index == 0 && m.switcher.setup.Agents[m.pos].Capture {
			return "Startup replaces capture"
		}
		return "Memory + refresh at startup"
	case setupCapture:
		return "Startup + check prompts locally"
	case skipSetup:
		return "Skip · No setup for this agent"
	}
	return ""
}

// Keep the shared-access warning visible on short screens, even after a resize.
func (m *Model) setupWarning() string {
	text := "Any process in this checkout\ncan read and edit project notes.\nHosted agents may share results.\n"
	for _, level := range m.switcher.levels {
		if level >= setupStartup {
			return text + "Check hook trust in each client.\n\n"
		}
	}
	return text + "Includes future project notes.\n\n"
}

func (m *Model) previewProjectSetup() tea.Cmd {
	s, open := m.switcher, m.open
	var choices []cli.SwitchOptions
	for i, level := range s.levels {
		if level != skipSetup {
			o := s.selection(i)
			o.Recall, o.OnStart, o.Capture = true, level >= setupStartup, level == setupCapture
			choices = append(choices, o)
		}
	}
	if len(choices) == 0 {
		m.status = "Select a level with Space"
		return nil
	}
	return m.run("Reviewing project memory", false, func(ctx context.Context) result {
		plan, err := cli.PrepareProjectSetup(ctx, choices, open)
		if err != nil {
			return result{apply: func(ui *Model) { ui.show("Check project setup", err.Error()) }}
		}
		return result{apply: func(ui *Model) {
			detail := plan.Summary()
			if plan.Synced != "" {
				detail = syncedHint(plan.Synced, s.projects) + detail
			}
			if !plan.Changed() {
				ui.show("Project status", detail+"\n"+plan.MemoryHelp())
				return
			}
			ui.ask(reviewSetup, detail, func() tea.Cmd {
				return ui.run("Setting up project memory", true, func(ctx context.Context) result {
					return applyProjectSetup(ctx, plan)
				})
			})
			ui.status = countLabel(len(choices), "agent") + " · " + countLabel(plan.Memories, "searchable note")
		}}
	})
}

func applyProjectSetup(ctx context.Context, plan cli.ProjectPlan) result {
	if err := plan.Apply(); err != nil {
		return result{apply: func(ui *Model) {
			ui.cancelPrompt()
			ui.show("Review setup again", err.Error())
		}}
	}
	const title = "Project memory ready"
	next := refreshed(ctx, title, cli.SyncReport{})
	if next.err != nil {
		return result{apply: func(ui *Model) {
			ui.goTo(home)
			ui.status = "Saved · Reopen Cairn to refresh"
		}}
	}
	return result{apply: func(ui *Model) {
		next.apply(ui)
		ui.status = ""
		ui.show(title, fmt.Sprintf("Searchable project memories · %d\n%s", plan.Memories, plan.MemoryHelp()))
	}}
}
