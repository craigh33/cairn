package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/cli"
)

type automationState struct {
	choices []cli.ExportChoice
	git     *gitMenu
}

const runSchedule = "run"

func automationActions() []struct{ key, title string } {
	return []struct{ key, title string }{
		{"e", "Export → New config"},
		{"g", "Set direct Git destination"},
		{"h", "Set GitHub pull request destination"},
		{"u", "Preview Git backup"},
		{"d", "Two-way Git sync"},
		{"s", "Background sync status"},
		{"t", "Set refresh interval"},
		{"p", "Pause background sync"},
		{"r", "Resume background sync"},
		{"n", "Run background sync now"},
		{"x", "Disable background sync"},
		{"f", "Refresh shared pins"},
	}
}

func (m *Model) automationView() string {
	if g := m.automationState.git; g != nil {
		return g.view(m.pos, m.bodyHeight())
	}
	var b strings.Builder
	choices := m.automationState.choices
	actions := automationActions()
	rows := len(actions)
	height := m.bodyHeight()
	if choices != nil {
		b.WriteString("New config · Space toggle · l local · a portable · x clear · Enter review\n")
		height--
		rows = len(choices)
	}
	start := max(0, m.pos-height+1)
	for i := start; i < min(rows, start+height); i++ {
		marker := " "
		if i == m.pos {
			marker = "›"
		}
		if choices == nil {
			a := actions[i]
			fmt.Fprintf(&b, "%s %s   %s\n", marker, a.key, a.title)
			continue
		}
		c := choices[i]
		check := " "
		if c.Selected {
			check = "x"
		}
		fmt.Fprintf(&b, "%s [%s] %s\n", marker, check, clean(c.Label))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (m *Model) automation(key string) (tea.Model, tea.Cmd) {
	if g := m.automationState.git; g != nil {
		return m, m.gitKey(key, g)
	}
	choices := m.automationState.choices
	actions := automationActions()
	count := len(actions)
	if choices != nil {
		count = len(choices)
	}
	switch key {
	case keyEsc, keyLeft:
		m.automationState = automationState{}
		if choices != nil {
			m.goTo(automationScreen)
		} else {
			m.returnPage()
		}
	case keyUp, "k":
		m.pos = max(0, m.pos-1)
	case keyDown, "j":
		m.pos = min(count-1, m.pos+1)
	default:
		if choices != nil {
			return m, m.exportKey(key)
		}
		if key == keyEnter || key == keyRight {
			key = actions[m.pos].key
		}
		return m, m.automationAction(key)
	}
	return m, nil
}

func (m *Model) automationAction(key string) tea.Cmd {
	open := m.open
	switch key {
	case "e":
		return m.run("Reading export choices", false, func(ctx context.Context) result {
			choices, err := cli.ConfigChoices(ctx, open)
			return result{err: err, apply: func(ui *Model) {
				ui.pos = 0
				ui.automationState.choices = choices
			}}
		})
	case "f":
		return m.input("Shared configuration directory", "", func(path string) tea.Cmd {
			m.cancelInput()
			return m.run("Checking accepted commits", false, func(ctx context.Context) result {
				p, err := cli.PreparePinRefresh(ctx, open, path)
				return result{err: err, apply: func(ui *Model) {
					if p.Code == "" {
						ui.show("Refresh shared pins", p.Summary)
						return
					}
					ui.ask("Refresh shared pins?", p.Summary, func() tea.Cmd {
						return ui.applyAutomation(
							"Pins refreshed · Review the Git diff",
							func(ctx context.Context) error { return p.Apply(ctx, open) },
						)
					})
				}}
			})
		})
	case "g", "h":
		return m.backupAddress(key == "h")
	case "d":
		m.openGitSync()
	case "u":
		return m.run("Checking backup branch", false, func(ctx context.Context) result {
			p, err := cli.PrepareRepoPush(ctx)
			return result{err: err, apply: func(ui *Model) { ui.reviewBackup(p) }}
		})
	case "s":
		state, err := cli.ScheduleStatus()
		if err != nil {
			m.status = err.Error()
			return nil
		}
		m.show("Background sync", state.Summary())
	case "t":
		return m.input("Refresh interval · 1m to 24h", "15m", func(text string) tea.Cmd {
			interval, err := time.ParseDuration(text)
			if err != nil {
				m.status = "Use minutes or hours, e.g. 15m"
				return nil
			}
			m.cancelInput()
			return m.reviewSchedule("enable", interval)
		})
	case "p", "r", "n", "x":
		const pauseSchedule = "pause"
		return m.reviewSchedule(
			map[string]string{"p": pauseSchedule, "r": "resume", "n": runSchedule, "x": disableAction}[key],
			0,
		)
	}
	return nil
}

func (m *Model) reviewSchedule(action string, every time.Duration) tea.Cmd {
	p, err := cli.PrepareSchedule(action, every)
	if err != nil {
		m.status = err.Error()
		return nil
	}
	open := m.open
	title := "Change background sync?"
	if action == runSchedule {
		title = "Sync now?"
	}
	return m.ask(title, p.Summary(), func() tea.Cmd {
		m.cancelPrompt()
		return m.run("Applying your choices", true, func(ctx context.Context) result {
			state, err := p.Apply(ctx, open)
			return result{err: err, apply: func(ui *Model) {
				ui.automationState = automationState{}
				ui.goTo(automationScreen)
				ui.status = "Schedule updated"
				if state.Result.Coalesced {
					ui.status = state.Summary()
				} else if action == runSchedule {
					ui.status = "Sync finished · " + state.Outcome
				}
			}}
		})
	})
}

func (m *Model) backupAddress(github bool) tea.Cmd {
	b := backup.Binding{Base: "main", Folder: ".cairn", Review: github}
	prompt, save := "Git repository · no credentials", cli.SetRepo
	if github {
		prompt, save = "GitHub repository · owner/repo", cli.SetGitHubRepo
	}
	working := func(branch string) tea.Cmd {
		b.Branch = branch
		if err := b.Validate(); err != nil {
			m.status = err.Error()
			return nil
		}
		m.cancelInput()
		title := "Save direct Git destination?"
		if github {
			title = "Save GitHub PR destination?"
		}
		detail := fmt.Sprintf("%s\nBase %s · Working branch %s · .cairn/\n", b.Remote, b.Base, branch) +
			"This replaces the backup destination on this machine.\nNothing will be pushed."
		return m.ask(title, detail, func() tea.Cmd {
			return m.applyAutomation(
				"Git destination saved · Choose Preview Git backup",
				func(ctx context.Context) error {
					return save(ctx, b.Remote, b.Base, branch, b.Folder)
				},
			)
		})
	}
	return m.input(prompt, "", func(remote string) tea.Cmd {
		m.cancelInput()
		b.Remote = remote
		if !github {
			return m.input("Working branch · base main", "cairn", working)
		}
		return m.input("Base branch", b.Base, func(base string) tea.Cmd {
			m.cancelInput()
			b.Base = base
			return m.input("Working branch", "cairn", working)
		})
	})
}

func (m *Model) reviewBackup(p cli.RepoPush) {
	if !p.NeedsApproval() {
		m.show("Git backup", p.Summary())
		return
	}
	remove := p.NeedsDelete()
	if p.Route == "github" {
		title, action := "GitHub pull request", "Open GitHub pull request"
		switch {
		case p.Diff != nil && p.Diff.Empty():
			title, action = "GitHub backup", "Update GitHub working branch"
		case p.PullRequest != nil && p.PullRequest.State == "OPEN":
			action = "Update GitHub pull request"
		}
		if remove {
			action += " with deletions"
		}
		m.ask(action+"?", p.Summary(), func() tea.Cmd {
			m.cancelPrompt()
			return m.run("Publishing GitHub backup", true, func(ctx context.Context) result {
				return result{err: p.Apply(ctx, remove), apply: func(ui *Model) {
					ui.show(title, p.Summary())
				}}
			})
		})
		return
	}
	label := "Push directly to the working branch?"
	if remove {
		label = "Push and remove the listed files?"
	}
	m.ask(label, p.Summary(), func() tea.Cmd {
		return m.applyAutomation("Backup pushed", func(ctx context.Context) error { return p.Apply(ctx, remove) })
	})
}

func (m *Model) exportKey(key string) tea.Cmd {
	choices := m.automationState.choices
	switch key {
	case keySpace, " ":
		choice := &choices[m.pos]
		choice.Selected = !choice.Selected
		if choice.Selected && choice.EntryID != "" {
			for i := range choices {
				if i != m.pos && choices[i].EntryID == choice.EntryID {
					choices[i].Selected = false
				}
			}
		}
	case "a", "l", "x":
		for i, c := range choices {
			choices[i].Selected = !c.Explicit && (key == "a" || key == "l" && c.EntryID != "")
		}
	case keyEnter, keyRight:
		return m.input("New configuration directory", "", func(path string) tea.Cmd {
			m.cancelInput()
			open := m.open
			selection := cli.SelectedConfig(choices)
			return m.run("Preparing new config", false, func(ctx context.Context) result {
				p, err := cli.PrepareConfigExport(ctx, open, path, selection)
				return result{err: err, apply: func(ui *Model) {
					ui.ask("Write new configuration?", p.Summary(), func() tea.Cmd {
						return ui.applyAutomation("Configuration saved", p.Apply)
					})
				}}
			})
		})
	}
	return nil
}

func (m *Model) applyAutomation(message string, apply func(context.Context) error) tea.Cmd {
	m.cancelPrompt()
	return m.run("Applying your choices", true, func(ctx context.Context) result {
		return result{err: apply(ctx), apply: func(ui *Model) {
			ui.automationState = automationState{}
			ui.goTo(automationScreen)
			ui.status = message
		}}
	})
}
