package tui

import (
	"context"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/internal/cli"
)

type gitMenu struct {
	state     cli.GitStatus
	err       error
	conflicts *cli.GitPlan
	selected  string
}

const (
	gitSetup      = "Connect a repository"
	gitReview     = "Review changes"
	gitResume     = "Review and resume"
	gitRun        = "Sync now"
	gitPause      = "Pause Git sync"
	gitDisconnect = "Disconnect Git sync"
	gitConflicts  = "Compare conflicting edits"
	gitDiff       = "View differences"
	gitLocal      = "Keep local version"
	gitRemote     = "Keep remote version"
)

func (m *Model) openGitSync() {
	state, err := cli.GitSyncStatus(m.prefs)
	m.pos = 0
	m.automationState.git = &gitMenu{state: state, err: err}
}

func (g *gitMenu) rows() []string {
	switch {
	case g.err != nil:
		return []string{gitDisconnect}
	case g.selected != "" && slices.Contains(g.conflicts.PathConflicts, g.selected):
		return []string{gitDiff}
	case g.selected != "":
		return []string{gitDiff, gitLocal, gitRemote}
	case g.conflicts != nil:
		return g.conflicts.Pending
	case !g.state.Enabled:
		return []string{gitSetup}
	case g.state.Paused:
		return []string{gitResume, gitDisconnect}
	default:
		return []string{gitReview, gitConflicts, gitRun, gitPause, gitDisconnect}
	}
}

func (g *gitMenu) view(pos, height int) string {
	var b strings.Builder
	state := "Off"
	if g.err != nil {
		state = "Unavailable"
	} else if g.state.Enabled {
		state = "On"
		if g.state.Paused {
			state = "Paused"
		}
		state += fmt.Sprintf(
			" · %s · %s · %d pending",
			g.state.Binding.Branch,
			g.state.Binding.Folder,
			len(g.state.Pending),
		)
		if g.state.Retry {
			state += " · retry needed"
		}
	}
	fmt.Fprintf(&b, "Two-way Git sync · %s\n", clean(state))
	switch {
	case g.err != nil:
		fmt.Fprintln(&b, clean(g.err.Error()))
	case g.selected != "" && slices.Contains(g.conflicts.PathConflicts, g.selected):
		fmt.Fprintf(&b, "%s · Path conflict. Move or retire an entry first.\n", clean(g.selected))
	case g.selected != "":
		fmt.Fprintf(&b, "%s · Review before replacing either copy\n", clean(g.selected))
	case g.conflicts != nil:
		b.WriteString("Select a conflict to compare both copies\n")
	default:
		b.WriteString("Sync portable files on open, manual sync and scheduled refresh\n")
	}
	height = max(1, height-2)
	rows := g.rows()
	start := max(0, pos-height+1)
	for i := start; i < min(len(rows), start+height); i++ {
		mark := " "
		if i == pos {
			mark = "›"
		}
		fmt.Fprintf(&b, "%s %s\n", mark, clean(rows[i]))
	}
	return strings.TrimSuffix(b.String(), "\n")
}

func (m *Model) gitKey(key string, g *gitMenu) tea.Cmd {
	rows := g.rows()
	switch key {
	case keyEsc, keyLeft:
		m.pos, m.status = 0, ""
		switch {
		case g.selected != "":
			g.selected = ""
		case g.conflicts != nil:
			g.conflicts = nil
		default:
			m.automationState.git = nil
			for i, a := range m.automationState.actions() {
				if a.key == "d" {
					m.pos = i
				}
			}
		}
	case keyUp, "k":
		m.pos = max(0, m.pos-1)
	case keyDown, "j":
		m.pos = min(len(rows)-1, m.pos+1)
	case keyEnter, keyRight:
		if g.conflicts != nil && g.selected == "" {
			g.selected = rows[m.pos]
			m.pos = 0
			return nil
		}
		return m.gitAction(rows[m.pos], g)
	}
	return nil
}

func (m *Model) gitAction(action string, g *gitMenu) tea.Cmd {
	var binding backup.Binding
	switch action {
	case gitSetup:
		return m.input("Git repository · no credentials", "", m.gitAddress)
	case gitDiff:
		diff, err := g.conflicts.Diff(g.selected)
		if err != nil {
			m.status = failedPrefix + err.Error()
			return nil
		}
		m.show("Local and remote · "+g.selected, diff)
	case gitReview, gitResume, gitConflicts:
		return m.previewGit(action, binding, nil)
	case gitLocal, gitRemote:
		side := "local"
		if action == gitRemote {
			side = "remote"
		}
		return m.previewGit(action, binding, map[string]string{g.selected: side})
	case gitRun, gitPause, gitDisconnect:
		detail := map[string]string{
			gitRun:        "Receive and publish approved changes. Conflicts stay pending.",
			gitPause:      "Keep the connection and stop automatic transfers on this machine.",
			gitDisconnect: "Forget the connection and its agreement on this machine. Keep the remote and local files.",
		}
		return m.ask(action+"?", detail[action], func() tea.Cmd { return m.changeGit(action, nil) })
	}
	return nil
}

func (m *Model) gitAddress(remote string) tea.Cmd {
	m.cancelInput()
	b := backup.Binding{Remote: remote}
	return m.input("Base branch", "main", func(base string) tea.Cmd {
		m.cancelInput()
		b.Base = base
		return m.input("Sync branch", "cairn", func(branch string) tea.Cmd {
			m.cancelInput()
			b.Branch = branch
			return m.input("Library folder on the sync branch", ".cairn", func(folder string) tea.Cmd {
				b.Folder = folder
				if err := b.Validate(); err != nil {
					m.status = failedPrefix + err.Error()
					return nil
				}
				m.cancelInput()
				return m.previewGit(gitSetup, b, nil)
			})
		})
	})
}

func (m *Model) previewGit(action string, b backup.Binding, choices map[string]string) tea.Cmd {
	open := m.open
	return m.run("Comparing Git copies", false, func(ctx context.Context) result {
		plan, err := cli.PrepareGitSync(ctx, open, b, choices)
		if err != nil {
			return result{err: err}
		}
		if action == gitConflicts {
			return result{apply: func(ui *Model) {
				if len(plan.Pending) == 0 {
					ui.status = "No conflicting edits · choose Review changes for pending approvals"
					return
				}
				ui.automationState.git.conflicts = &plan
				ui.pos = 0
			}}
		}
		var detail strings.Builder
		detail.WriteString(plan.Summary())
		for key := range choices {
			diff, err := plan.Diff(key)
			if err != nil {
				return result{err: err}
			}
			detail.WriteString("\n\n")
			detail.WriteString(diff)
		}
		title := "Apply Git sync changes?"
		if action == gitSetup {
			title = "Enable two-way Git sync?"
		}
		if action == gitResume {
			title = "Resume two-way Git sync?"
		}
		return result{apply: func(ui *Model) {
			ui.ask(title, detail.String(), func() tea.Cmd { return ui.changeGit(action, &plan) })
		}}
	})
}

func (m *Model) changeGit(action string, plan *cli.GitPlan) tea.Cmd {
	m.cancelPrompt()
	prefs, open := m.prefs, m.open
	return m.run("Updating Git sync", true, func(ctx context.Context) result {
		var err error
		switch action {
		case gitPause:
			err = cli.PauseGitSync(ctx, prefs)
		case gitDisconnect:
			err = cli.DisconnectGitSync(ctx, prefs)
		case gitRun:
			_, err = cli.RunGitSync(ctx, prefs, open)
		default:
			err = plan.Apply(ctx, open)
		}
		if err != nil {
			return result{err: err}
		}
		if action == gitPause || action == gitDisconnect {
			return result{apply: func(ui *Model) { ui.openGitSync() }}
		}
		next := refreshed(ctx, "Git sync finished", cli.SyncReport{})
		return result{err: next.err, apply: func(ui *Model) {
			next.apply(ui)
			ui.goTo(automationScreen)
			ui.openGitSync()
		}}
	})
}
