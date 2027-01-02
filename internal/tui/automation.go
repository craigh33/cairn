package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/cli"
)

type automationState struct {
	choices       []cli.ExportChoice
	git           *gitMenu
	working, base string
	returnPos     int
	publish       bool
}

const runSchedule = "run"

type automationAction struct {
	key, title, section string
}

func (s automationState) actions() []automationAction {
	if s.working != "" {
		return []automationAction{
			{"w", "Working branch · " + clean(s.working), ""},
			{"b", "Base branch · " + clean(s.base), ""},
		}
	}
	return []automationAction{
		{"e", "Export → New config", "Publish"},
		{"m", "Export → Publish module", ""},
		{"f", "Refresh shared pins", ""},
		{"g", "Set direct Git destination", "Back up"},
		{"h", "Set GitHub pull request destination", ""},
		{"u", "Preview Git backup", ""},
		{"d", "Two-way Git sync", ""},
		{"b", "Restore Git backup", "Restore"},
		{"s", "Background sync status", "Schedule"},
		{"t", "Set refresh interval", ""},
		{"p", "Pause background sync", ""},
		{"r", "Resume background sync", ""},
		{"n", "Run background sync now", ""},
		{"x", "Disable background sync", ""},
	}
}

func (m *Model) automationFooter() string {
	s := m.automationState
	switch {
	case s.git != nil, s.working != "":
		return "Enter Choose  ↑↓ Move  Esc Back"
	case s.publish && len(s.choices) == 0:
		return "Enter Next  Esc Back"
	case s.publish:
		return "Space Pick  Enter Next  x Clear  Esc Back"
	case s.choices != nil:
		return "Space Pick  Enter Review  l Local  a Portable  x Clear  Esc Back"
	}
	return "Enter Choose  l Last push  ↑↓ Move  Esc Back"
}

func (s automationState) size(height int) (int, int) {
	switch {
	case s.git != nil:
		return len(s.git.rows()), height - 2
	case s.choices != nil:
		return len(s.choices), height - 1
	case s.working != "":
		return len(s.actions()), height - 1
	default:
		return len(s.actions()), height
	}
}

func (m *Model) automationProgress() string {
	s := m.automationState
	n, _ := s.size(m.bodyHeight())
	if n == 0 {
		return ""
	}
	prefix := ""
	if s.git == nil && s.choices == nil && s.working == "" {
		for _, a := range s.actions()[:m.pos+1] {
			if a.section != "" {
				prefix = a.section + " · "
			}
		}
	}
	return fmt.Sprintf("%s%d of %d · PgUp/PgDn", prefix, m.pos+1, n)
}

func (m *Model) automationView(p palette) string {
	s := m.automationState
	var rows []row
	var heading string
	switch {
	case s.git != nil:
		heading = s.git.heading()
		for _, label := range s.git.rows() {
			rows = append(rows, row{label: label})
		}
	case s.choices != nil:
		switch {
		case !s.publish:
			heading = "New config\n"
		case len(s.choices) == 0:
			return "Publish module · No local entries\nEnter to start an empty module"
		default:
			heading = "Publish module · ID " + clean(s.choices[m.pos].EntryID) + "\n"
		}
		for _, c := range s.choices {
			rows = append(rows, row{label: mark(c.Selected) + c.Label})
		}
	default:
		if s.working != "" {
			heading = "Restore Git backup · Choose the base after merging\n"
		}
		for _, a := range s.actions() {
			rows = append(rows, row{label: a.key + "   " + a.title, section: a.section})
		}
	}
	_, height := s.size(m.bodyHeight())
	return heading + strings.Join(m.listLines(rows, height, m.contentWidth(), p), "\n")
}

func (m *Model) automation(key string) (tea.Model, tea.Cmd) {
	count, height := m.automationState.size(m.bodyHeight())
	switch key {
	case keyPgUp:
		m.pos = max(0, m.pos-height+1)
		return m, nil
	case keyPgDown:
		m.pos = max(0, min(count-1, m.pos+height-1))
		return m, nil
	case keyHome:
		m.pos = 0
		return m, nil
	case keyEnd:
		m.pos = max(0, count-1)
		return m, nil
	}
	if g := m.automationState.git; g != nil {
		return m, m.gitKey(key, g)
	}
	choices := m.automationState.choices
	actions := m.automationState.actions()
	switch key {
	case keyEsc, keyLeft:
		if m.automationState.working != "" {
			m.pos, m.status = m.automationState.returnPos, ""
			m.automationState = automationState{}
			return m, nil
		}
		m.automationState = automationState{}
		if choices != nil {
			m.goTo(automationScreen)
		} else {
			m.returnPage()
		}
	case keyUp, "k":
		m.pos = max(0, m.pos-1)
	case keyDown, "j":
		m.pos = max(0, min(count-1, m.pos+1))
	default:
		if choices != nil {
			return m, m.exportKey(key)
		}
		if key == keyEnter || key == keyRight {
			key = actions[m.pos].key
		}
		if m.automationState.working != "" {
			return m, m.restoreBackup(key)
		}
		return m, m.automationAction(key)
	}
	return m, nil
}

func (m *Model) automationAction(key string) tea.Cmd {
	open := m.open
	switch key {
	case "l":
		m.show("Last Git backup", m.lastPush)
	case "e", "m":
		publish := key == "m"
		return m.run("Reading export choices", false, func(ctx context.Context) result {
			var choices []cli.ExportChoice
			var err error
			if publish {
				choices, err = cli.PublishChoices(ctx, open, memoryTitle)
			} else {
				choices, err = cli.ConfigChoices(ctx, open)
			}
			return result{err: err, apply: func(ui *Model) {
				ui.automationState = automationState{choices: choices, publish: publish}
				ui.pos = 0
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
	case "b":
		working, base, err := cli.RepoBranches()
		if err != nil {
			m.status = "Check Git destination (g or h) · " + err.Error()
			return nil
		}
		m.automationState = automationState{working: working, base: base, returnPos: m.pos}
		m.pos, m.status = 0, ""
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

func (m *Model) destinationInput(label string, submit func(string) tea.Cmd) tea.Cmd {
	return m.input(label, "", func(dir string) tea.Cmd {
		if dir == "~" || strings.HasPrefix(filepath.ToSlash(dir), "~/") {
			home, err := os.UserHomeDir()
			if err != nil || !filepath.IsAbs(home) {
				m.status = "Home directory unavailable · Check HOME or USERPROFILE"
				return nil
			}
			dir = filepath.Join(home, dir[1:])
		}
		m.cancelInput()
		return submit(dir)
	})
}

func (m *Model) restoreBackup(key string) tea.Cmd {
	var branch, from string
	switch key {
	case "w":
		branch, from, m.pos = m.automationState.working, "working", 0
	case "b":
		branch, from, m.pos = m.automationState.base, "base", 1
	default:
		return nil
	}
	return m.destinationInput("New or empty directory for "+clean(branch), func(path string) tea.Cmd {
		return m.run("Checking Git backup", false, func(ctx context.Context) result {
			p, err := cli.PrepareRepoRestore(ctx, path, from)
			return result{err: err, apply: func(ui *Model) {
				if p.Branch != branch {
					ui.status = "Backup branch changed · Reopen Restore Git backup"
					return
				}
				ui.ask("Restore Git backup?", p.Summary(), func() tea.Cmd {
					return ui.applyAutomation("Backup restored · Current library unchanged", p.Apply)
				})
			}}
		})
	})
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
				"Git destination saved · Choose Preview Git backup or Restore Git backup",
				func(ctx context.Context) error {
					return save(ctx, b.Remote, b.Base, branch, b.Folder)
				},
			)
		})
	}
	return m.input(prompt, "", func(remote string) tea.Cmd {
		m.cancelInput()
		b.Remote = remote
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
				err := p.Apply(ctx, remove)
				return result{apply: func(ui *Model) {
					ui.lastPush = cli.LastRepoPush(ui.prefs)
					if err != nil {
						ui.status = err.Error()
						return
					}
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
		if len(choices) == 0 {
			return nil
		}
		choice := &choices[m.pos]
		choice.Selected = !choice.Selected
		for i := range choices {
			if choice.Selected && choice.EntryID != "" && i != m.pos && choices[i].EntryID == choice.EntryID {
				choices[i].Selected = false
			}
		}
	case "a", "l", "x":
		if m.automationState.publish && key != "x" {
			return nil
		}
		for i, c := range choices {
			choices[i].Selected = !c.Explicit && (key == "a" || key == "l" && c.EntryID != "")
		}
	case keyEnter, keyRight:
		if m.automationState.publish {
			return m.publishModule()
		}
		return m.reviewExport(choices)
	}
	return nil
}

func (m *Model) reviewExport(choices []cli.ExportChoice) tea.Cmd {
	return m.destinationInput("New configuration directory", func(path string) tea.Cmd {
		open := m.open
		selection := cli.SelectedConfig(choices)
		return m.run("Preparing new config", false, func(ctx context.Context) result {
			p, err := cli.PrepareConfigExport(ctx, open, path, selection)
			if errors.Is(err, cli.ErrExportSelectionChanged) {
				return staleExport()
			}
			return result{err: err, apply: func(ui *Model) {
				ui.ask("Write new configuration?", p.Summary(), func() tea.Cmd {
					return ui.applyAutomation("Configuration saved", p.Apply)
				})
			}}
		})
	})
}

func (m *Model) publishModule() tea.Cmd {
	return m.input("Local catalogue directory · e.g. ./team-modules", "", func(dir string) tea.Cmd {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			m.status = "Enter a local catalogue directory"
			return nil
		}
		if strings.HasPrefix(dir, "~/") {
			home, err := os.UserHomeDir()
			if err != nil {
				m.status = "Enter an absolute path to the catalogue"
				return nil
			}
			dir = filepath.Join(home, dir[2:])
		}
		m.cancelInput()
		return m.input("Module ID · new or existing", "", func(id string) tea.Cmd {
			m.cancelInput()
			return m.input("README licence · optional", "", func(licence string) tea.Cmd {
				m.cancelInput()
				return m.reviewPublication(cli.PublishOptions{Dir: dir, Module: id, Licence: licence})
			})
		})
	})
}

func (m *Model) reviewPublication(opts cli.PublishOptions) tea.Cmd {
	open, choices := m.open, slices.Clone(m.automationState.choices)
	return m.run("Checking module contents", false, func(ctx context.Context) result {
		p, err := cli.PreparePublication(ctx, open, opts, choices)
		return result{err: err, apply: func(ui *Model) {
			title := "Create local module "
			if p.Updating {
				title = "Update existing module "
			}
			ui.ask(title+opts.Module+"?", p.Preview, func() tea.Cmd {
				ui.cancelPrompt()
				return ui.run("Writing local module", true, func(ctx context.Context) result {
					return result{err: p.Apply(ctx), apply: func(done *Model) {
						done.automationState = automationState{}
						done.goTo(automationScreen)
						done.show("Module saved locally", p.Example)
					}}
				})
			})
		}}
	})
}

func staleExport() result {
	return result{apply: func(ui *Model) {
		ui.automationState = automationState{}
		ui.goTo(automationScreen)
		ui.status = "Private copy changed · Press e to select the export again"
	}}
}

func (m *Model) applyAutomation(message string, apply func(context.Context) error) tea.Cmd {
	m.cancelPrompt()
	return m.run("Applying your choices", true, func(ctx context.Context) result {
		err := apply(ctx)
		if errors.Is(err, cli.ErrExportSelectionChanged) {
			return staleExport()
		}
		return result{err: err, apply: func(ui *Model) {
			ui.automationState = automationState{}
			ui.goTo(automationScreen)
			ui.status = message
		}}
	})
}
