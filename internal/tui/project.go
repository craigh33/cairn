package tui

import (
	"context"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const projectRecognition = "Project recognition"

func (m *Model) openProjectBinding() tea.Cmd {
	return m.run("Checking this checkout", false, func(ctx context.Context) result {
		binding, err := cli.PrepareProjectBinding(ctx, "status", "")
		return result{apply: func(ui *Model) {
			if err != nil {
				ui.show(projectRecognition, err.Error())
				return
			}
			ui.binding = binding
			ui.goTo(projectRecognition)
		}}
	})
}

func (m *Model) projectStatus() string {
	if m.page == projectConnections {
		if !m.repair.Access {
			return m.repair.Attention()
		}
		if m.width < narrow {
			return m.repairRows()[m.pos].hint
		}
		return "Repairs keep the existing access level"
	}
	switch {
	case m.binding.Bound:
		return "Confirmed on this checkout"
	case m.binding.Skipped:
		return "Suggestions skipped here"
	default:
		return m.binding.Reason
	}
}

func (m *Model) projectRows() []row {
	p := m.binding
	var rows []row
	if p.Bound {
		rows = append(rows, row{label: switchAgent, hint: "Review access for " + p.Project, open: m.chooseAgent})
	}
	if p.Suggested != "" {
		rows = append(rows, row{
			label: "Use " + p.Suggested, hint: "Suggested by Git remote",
			open: func() tea.Cmd { return m.reviewProject("bind", p.Suggested) },
		})
	}
	if p.Bound || p.Skipped {
		rows = append(rows, row{
			label: "Undo project choice", hint: "This checkout only",
			open: func() tea.Cmd { return m.reviewProject("undo", "") },
		})
	} else {
		rows = append(rows,
			row{label: "Enter project name", hint: "Existing or new", open: func() tea.Cmd {
				return m.input("Project name", "", func(value string) tea.Cmd {
					name := strings.TrimSpace(value)
					if name == "" {
						m.status = "Enter a project name"
						return nil
					}
					m.page = projectRecognition
					return m.reviewProject("bind", name)
				})
			}},
			row{label: "Keep separate", hint: "Use a new local project", open: func() tea.Cmd {
				return m.reviewProject("separate", "")
			}},
			row{label: "Skip suggestions", hint: "This checkout only", open: func() tea.Cmd {
				return m.reviewProject("skip", "")
			}},
		)
	}
	rows = append(rows, row{label: "Project details", hint: "Why this match?", open: func() tea.Cmd {
		m.show(projectRecognition, p.Summary())
		return nil
	}})
	if p.Bound || p.Skipped {
		return rows
	}
	for _, name := range p.Candidates {
		if name == p.Suggested {
			continue
		}
		hint := "From the library"
		if slices.Contains(p.Matches, name) {
			hint = "Matching remote"
		}
		rows = append(rows, row{label: "Use " + name, hint: hint, open: func() tea.Cmd {
			return m.reviewProject("bind", name)
		}})
	}
	return rows
}

func (m *Model) reviewProject(action, name string) tea.Cmd {
	return m.run("Reviewing project choice", false, func(ctx context.Context) result {
		plan, err := cli.PrepareProjectBinding(ctx, action, name)
		return result{err: err, apply: func(ui *Model) {
			ui.ask("Save project choice?", plan.Summary(), func() tea.Cmd {
				return ui.run("Saving project choice", true, func(ctx context.Context) result {
					if err := plan.Apply(ctx); err != nil {
						return result{apply: func(next *Model) {
							next.goTo(home)
							next.show(projectRecognition, err.Error())
						}}
					}
					message := "Project saved · " + plan.Project + " · Review access in Switch agent"
					switch action {
					case "skip":
						message = "Project suggestions skipped for this checkout"
					case "undo":
						message = "Project choice removed from this checkout"
					}
					return refreshed(ctx, message, cli.SyncReport{})
				})
			})
		}}
	})
}
