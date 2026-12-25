package tui

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const (
	handoffPage   = "Branch handoff"
	handoffDraft  = "Draft handoff"
	legacyHandoff = "Review earlier handoff"
)

func (m *Model) openHandoff() tea.Cmd {
	open, prefs := m.open, m.prefs
	draft, prior := m.page == handoffDraft, m.handoff
	return m.run("Checking branch handoff", false, func(ctx context.Context) result {
		view, err := cli.ReadHandoff(ctx, open)
		if err != nil {
			return result{apply: func(ui *Model) { ui.show(handoffPage, err.Error()) }}
		}
		if draft && (prior.Key() == "" || view.Key() != prior.Key() || view.Project != prior.Project) {
			return result{
				apply: func(ui *Model) { ui.status = "Return to the original checkout and branch to refresh this draft" },
			}
		}
		reminder := cli.HandoffReminder(ctx, prefs)
		return result{apply: func(ui *Model) {
			ui.handoff, ui.handoffReminder = view, reminder
			if draft {
				if !view.CanSave {
					ui.status = "Draft kept · " + view.Warning
					return
				}
				ui.pos = max(0, ui.pos-1)
				ui.status = "Draft kept · Review and save to confirm"
				return
			}
			ui.goTo(handoffPage)
		}}
	})
}

func (m *Model) handoffStatus() string {
	v := m.handoff
	switch {
	case !v.CanSave:
		return cmp.Or(v.Warning, "Check out a branch with a commit to write a handoff")
	case v.Stale:
		return "Stale · Verify the current branch and files before resuming"
	case v.Uncertain:
		return "Comparison unavailable · Check the current files first"
	case m.page == handoffDraft:
		return "Unsaved · Esc discards this draft"
	case m.handoffReminder:
		return "A session ended · Review or dismiss the reminder"
	case v.Text == "":
		return "No handoff saved on this branch"
	default:
		return "Private to this branch and checkout"
	}
}

func (m *Model) handoffRows() []row {
	if m.page == handoffDraft {
		return m.draftRows()
	}
	v := m.handoff
	var rows []row
	if v.Text != "" {
		rows = append(
			rows,
			row{
				label: "View handoff",
				hint:  "Check the saved commit and next step",
				open:  m.inspectHandoff,
			},
		)
	}
	if v.CanSave {
		label := "Write a handoff"
		if v.Text != "" {
			label = "Replace handoff"
		}
		rows = append(rows, row{label: label, hint: "Start a new draft", open: func() tea.Cmd {
			m.draft = cli.HandoffDraft{}
			m.goTo(handoffDraft)
			return nil
		}})
		if v.Text != "" {
			rows = append(
				rows,
				row{
					label: "Clear handoff",
					hint:  "Only this branch",
					open:  func() tea.Cmd { return m.reviewHandoff(true) },
				},
			)
		}
	}
	for _, item := range v.Earlier {
		rows = append(
			rows,
			row{label: legacyHandoff, hint: item.Label, open: func() tea.Cmd { return m.earlierHandoff(item, false) }},
			row{
				label: "Clear earlier handoff",
				hint:  item.Label,
				open:  func() tea.Cmd { return m.earlierHandoff(item, true) },
			},
		)
	}
	if m.handoffReminder && v.Key() != "" {
		rows = append(rows, row{label: "Dismiss reminder", hint: "Keep the saved handoff", open: m.dismissReminder})
	}
	rows = append(rows, row{label: "Refresh branch", hint: "Check the current files", open: m.openHandoff})
	return rows
}

func (m *Model) inspectHandoff() tea.Cmd {
	open, prior := m.open, m.handoff
	return m.run("Reading private handoff", false, func(ctx context.Context) result {
		v, err := cli.ReadHandoff(ctx, open)
		if err != nil {
			return result{err: err}
		}
		if v.Key() != prior.Key() || v.Project != prior.Project {
			return result{apply: func(ui *Model) { ui.status = "Checkout or branch changed · Choose Refresh branch" }}
		}
		body := fmt.Sprintf(
			"Branch · %s\nSaved commit · %s\nCurrent commit · %s\n%s\n\n%s",
			v.Branch,
			cmp.Or(v.Base, "Unknown"),
			cmp.Or(v.Commit, "Unknown"),
			v.Warning,
			cmp.Or(v.Text, "No handoff saved"),
		)
		return result{apply: func(ui *Model) {
			ui.handoff = v
			ui.show(handoffPage, body)
		}}
	})
}

func (m *Model) earlierHandoff(item cli.EarlierHandoff, remove bool) tea.Cmd {
	open := m.open
	return m.run("Reading earlier handoff", false, func(ctx context.Context) result {
		text, err := item.Read(ctx, open)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			body := item.Label + " · This summary has no confirmed branch.\n\n" + text
			if !remove {
				ui.show(legacyHandoff, body)
				return
			}
			ui.ask("Clear earlier handoff?", "Keep all branch handoffs and other summaries.\n\n"+body, func() tea.Cmd {
				ui.cancelPrompt()
				return ui.run("Clearing earlier handoff", true, func(ctx context.Context) result {
					if clearErr := item.Clear(ctx, open); clearErr != nil {
						return result{err: clearErr}
					}
					return refreshed(ctx, "Earlier handoff cleared", cli.SyncReport{})
				})
			})
		}}
	})
}

func (m *Model) draftRows() []row {
	var rows []row
	for _, field := range []struct {
		label, hint string
		value       *string
	}{
		{"Last decision", "Optional", &m.draft.Decision},
		{"Remaining work", "Optional", &m.draft.Remaining},
		{"Next step", "Required", &m.draft.Next},
	} {
		rows = append(rows, row{label: field.label, hint: cmp.Or(*field.value, field.hint), open: func() tea.Cmd {
			return m.input(field.label, *field.value, func(value string) tea.Cmd {
				*field.value = strings.TrimSpace(value)
				m.cancelInput()
				m.pos++
				return nil
			})
		}})
	}
	return append(
		rows,
		row{label: "Review and save", hint: "This branch only", open: func() tea.Cmd { return m.reviewHandoff(false) }},
		row{label: "Refresh branch", hint: "Keep this draft and check the current files", open: m.openHandoff},
	)
}

func (m *Model) reviewHandoff(clearHandoff bool) tea.Cmd {
	var change cli.HandoffChange
	var err error
	title, message := "Save branch handoff?", "Branch handoff saved"
	if clearHandoff {
		title, message = "Clear branch handoff?", "Branch handoff cleared"
		change, err = m.handoff.PrepareClear()
	} else {
		change, err = m.handoff.Prepare(m.draft)
	}
	if err != nil {
		m.status = err.Error()
		return nil
	}
	open := m.open
	summary := change.Summary()
	if m.handoff.Text != "" {
		summary += "\n\nCurrent handoff\n" + m.handoff.Text
	}
	return m.ask(title, summary, func() tea.Cmd {
		m.cancelPrompt()
		return m.run("Updating branch handoff", true, func(ctx context.Context) result {
			saved, applyErr := change.Apply(ctx, open)
			if applyErr != nil {
				return result{err: applyErr}
			}
			if saved.Warning != "" {
				message += " · " + saved.Warning
			}
			return refreshed(ctx, message, cli.SyncReport{})
		})
	})
}

func (m *Model) dismissReminder() tea.Cmd {
	prefs, v := m.prefs, m.handoff
	return m.ask("Dismiss wrap-up reminder?", "Branch · "+v.Branch+"\nKeep the saved handoff.", func() tea.Cmd {
		m.cancelPrompt()
		return m.run("Dismissing reminder", true, func(ctx context.Context) result {
			if err := cli.DismissHandoffReminder(ctx, prefs, v); err != nil {
				return result{err: err}
			}
			return refreshed(ctx, "Wrap-up reminder dismissed", cli.SyncReport{})
		})
	})
}
