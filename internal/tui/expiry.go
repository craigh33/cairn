package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	archivePage = "Archive"
	expiryPage  = "Memory expiry"
)

func expiryLabel(e models.Expiry) string {
	switch {
	case e.At != "":
		return "End time · " + e.At
	case e.Release != "":
		return "Release tag · " + e.Release
	default:
		return "Merge · " + e.Branch + " into " + e.Target
	}
}

func (m *Model) openExpiry() tea.Cmd {
	m.returnPage()
	n, ok := m.singleNote()
	if !ok {
		return nil
	}
	m.expiryNote = n
	m.goTo(expiryPage)
	return nil
}

func (m *Model) expiryRows() []row {
	n := m.expiryNote
	label := "Permanent"
	if n.Expiry != nil {
		label = expiryLabel(*n.Expiry)
	}
	rows := []row{
		{label: label, hint: scopeLabel(n.Scope), open: func() tea.Cmd {
			m.show("Current expiry", label+"\n"+m.delivery[n.ID].Expiry.Reason+"\n\n"+n.Content)
			return nil
		}},
		{label: "Set end date", hint: "Choose a time and zone", open: func() tea.Cmd {
			return m.input("End time · e.g. 2030-04-01T09:00:00+01:00", "", func(v string) tea.Cmd {
				m.cancelInput()
				return m.reviewExpiry(&models.Expiry{At: strings.TrimSpace(v)})
			})
		}},
	}
	if n.Scope.Project != "" {
		rows = append(rows,
			row{label: "Expire on release", hint: "Local Git tag", open: func() tea.Cmd {
				return m.input("Release tag", "", func(v string) tea.Cmd {
					m.cancelInput()
					return m.reviewExpiry(&models.Expiry{Release: strings.TrimSpace(v)})
				})
			}},
			row{label: "Expire on merge", hint: "Source and target branches", open: func() tea.Cmd {
				return m.input("Source branch", "", func(branch string) tea.Cmd {
					m.cancelInput()
					return m.input("Target branch", "", func(target string) tea.Cmd {
						m.cancelInput()
						return m.reviewExpiry(
							&models.Expiry{Branch: strings.TrimSpace(branch), Target: strings.TrimSpace(target)},
						)
					})
				})
			}})
	}
	if n.Expiry != nil {
		if n.Expiry.At == "" && m.delivery[n.ID].Expiry.Unresolved {
			rows = append(
				rows,
				row{label: "Review this checkout", hint: "Verify Git evidence here", open: func() tea.Cmd {
					event := *n.Expiry
					event.Generation = ""
					return m.reviewExpiry(&event)
				}},
			)
		}
		rows = append(
			rows,
			row{label: "Make permanent", hint: "Remove expiry", open: func() tea.Cmd { return m.reviewExpiry(nil) }},
		)
	}
	return rows
}

func (m *Model) reviewExpiry(event *models.Expiry) tea.Cmd {
	var condition models.Expiry
	if event != nil {
		if !event.Valid(m.expiryNote.Scope.Project) {
			m.status = "Enter an end time with its zone or a valid Git event"
			return nil
		}
		condition = *event
	}
	n, prefs, open := m.expiryNote, m.prefs, m.open
	return m.run("Checking expiry", false, func(ctx context.Context) result {
		plan, err := cli.PrepareExpiry(ctx, prefs, open, n.ID, n.Revision, condition)
		return result{err: err, apply: func(ui *Model) {
			ui.ask("Change memory expiry?", plan.Summary(), func() tea.Cmd {
				ui.cancelPrompt()
				ui.returnPage()
				return ui.applyMemoryChange("Memory expiry updated", plan.Apply)
			})
		}}
	})
}
