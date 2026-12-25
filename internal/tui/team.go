package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const (
	teamPage   = "Team suggestions"
	teamItems  = "Project suggestions"
	teamReview = "Review suggestion"
)

type teamState struct {
	folders, selected []string
	items             []cli.TeamSuggestion
	item              cli.TeamSuggestion
}

func (m *Model) teamRows() []row {
	switch m.page {
	case teamItems:
		return m.suggestionRows()
	case teamReview:
		return m.decisionRows()
	}
	rows := []row{
		{
			label: "Review a folder",
			hint:  "Compare inactive suggestions",
			open:  func() tea.Cmd { return m.teamFolder(nil) },
		},
		{
			label: "Offer project items",
			hint:  "Choose portable copies to share",
			open:  func() tea.Cmd { return m.loadTeam(nil) },
		},
		{label: preferences, hint: "Choose recipients for saved preferences", open: m.openPreferences},
	}
	for _, tool := range []string{claudeName, codexName} {
		rows = append(
			rows,
			row{label: "Remove from " + agentName(tool), hint: "Only an unchanged team file", open: func() tea.Cmd {
				return m.input("Project-relative file to remove", "", func(name string) tea.Cmd {
					m.cancelInput()
					return m.reviewTeam(cli.TeamRequest{Action: cli.TeamRemove, To: tool, Keys: []string{name}})
				})
			}},
		)
	}
	return rows
}

func (m *Model) teamFolder(current []string) tea.Cmd {
	return m.input("Local suggestions folder", "", func(folder string) tea.Cmd {
		m.cancelInput()
		return m.loadTeam(append(slices.Clone(current), folder))
	})
}

func (m *Model) loadTeam(folders []string) tea.Cmd {
	return m.run("Reading project suggestions", false, func(ctx context.Context) result {
		items, err := cli.TeamSuggestions(ctx, folders)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			if len(items) == 0 {
				ui.status = "No supported items for this project"
				if len(folders) == 0 {
					ui.status = "Export a project preference or import a supported project file first"
				}
				return
			}
			ui.team = teamState{folders: folders, items: items}
			ui.goTo(teamItems)
		}}
	})
}

func (m *Model) suggestionRows() []row {
	var rows []row
	for _, s := range m.team.items {
		if len(m.team.folders) > 0 {
			alias, _, _ := strings.Cut(s.Key, "/")
			rows = append(rows, row{label: alias + " · " + s.Title(), hint: s.State, open: func() tea.Cmd {
				m.team.item = s
				m.goTo(teamReview)
				return nil
			}})
			continue
		}
		label := mark(slices.Contains(m.team.selected, s.Key)) + s.Title()
		hint := s.Kind
		if s.Kind == "preference" {
			hint = s.Label
		}
		rows = append(rows, row{label: label, hint: hint, open: func() tea.Cmd {
			i := slices.Index(m.team.selected, s.Key)
			if i < 0 {
				m.team.selected = append(m.team.selected, s.Key)
			} else {
				m.team.selected = slices.Delete(m.team.selected, i, i+1)
			}
			return nil
		}})
	}
	if len(m.team.folders) > 0 {
		return append(rows, row{label: "Compare another folder", hint: "Keep existing sources", open: func() tea.Cmd {
			return m.teamFolder(m.team.folders)
		}})
	}
	return append(
		rows,
		row{label: "Review selected items", hint: countLabel(len(m.team.selected), "item"), open: func() tea.Cmd {
			if len(m.team.selected) == 0 {
				m.status = "Select at least one item first"
				return nil
			}
			return m.input("New suggestions folder", "", func(folder string) tea.Cmd {
				m.cancelInput()
				return m.reviewTeam(
					cli.TeamRequest{Action: cli.TeamOffer, Output: folder, Keys: slices.Clone(m.team.selected)},
				)
			})
		}},
	)
}

func (m *Model) decisionRows() []row {
	item := m.team.item
	request := cli.TeamRequest{Action: cli.TeamAccept, Folders: m.team.folders, Keys: []string{item.Key}}
	var rows []row
	if item.Kind == "preference" {
		rows = append(
			rows,
			row{
				label: "Review private copy",
				hint:  "Choose recipients later",
				open:  func() tea.Cmd { return m.reviewTeam(request) },
			},
		)
	} else {
		for _, tool := range []string{claudeName, codexName} {
			rows = append(
				rows,
				row{label: "Review for " + agentName(tool), hint: "Compare project file", open: func() tea.Cmd {
					request.To = tool
					return m.reviewTeam(request)
				}},
			)
		}
	}
	return append(rows, row{label: "Keep local", hint: "This revision only", open: func() tea.Cmd {
		request.Action = cli.TeamKeep
		return m.reviewTeam(request)
	}}, row{label: "Leave pending", hint: "Return without changes", open: func() tea.Cmd { m.returnPage(); return nil }})
}

func (m *Model) reviewTeam(request cli.TeamRequest) tea.Cmd {
	open := m.open
	return m.run("Comparing project suggestions", false, func(ctx context.Context) result {
		plan, err := request.Review(ctx, open)
		if err != nil {
			return result{err: err}
		}
		return result{apply: func(ui *Model) {
			if plan.Blocked {
				ui.show("Cannot apply suggestion", plan.Details())
				return
			}
			ui.ask("Apply this team decision?", plan.Details(), func() tea.Cmd {
				return ui.applyTeam(plan, request.Action == cli.TeamAccept && request.To == "")
			})
		}}
	})
}

func (m *Model) applyTeam(plan cli.TeamPlan, preference bool) tea.Cmd {
	m.cancelPrompt()
	open := m.open
	return m.run("Saving team decision", true, func(ctx context.Context) result {
		if err := plan.Apply(ctx, open); err != nil {
			return result{err: err}
		}
		return result{apply: func(done *Model) {
			for done.page != teamPage && done.page != home {
				done.returnPage()
			}
			done.team = teamState{}
			done.status = "Team decision saved"
			if preference {
				done.status = "Saved inactive · Choose recipients in Project preferences"
			}
		}}
	})
}
