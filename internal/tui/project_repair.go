package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
)

const projectConnections = "Project connections"

func (m *Model) openProjectRepair() tea.Cmd {
	return m.run("Checking project connections", false, func(ctx context.Context) result {
		project, err := cli.InspectProject(ctx)
		return result{err: err, apply: func(ui *Model) {
			ui.repair = project
			if project.Attention() == "" {
				ui.goTo(home)
				ui.status = "No project repairs needed"
				return
			}
			ui.goTo(projectConnections)
		}}
	})
}

func (m *Model) repairRows() []row {
	project := m.repair
	var rows []row
	if !project.Access {
		rows = append(rows, row{label: switchAgent, hint: "Review access for this checkout", open: m.chooseAgent})
	}
	for _, agent := range project.Agents {
		if agent.Attention == "" {
			continue
		}
		rows = append(rows, row{
			label: "Review " + agentName(agent.Tool) + " repair",
			hint:  agent.Attention,
			open:  func() tea.Cmd { return m.previewRepair(agent) },
		})
	}
	rows = append(rows,
		row{label: "Check again", open: m.openProjectRepair},
		row{label: currentCheckout, hint: "Files and approvals", open: func() tea.Cmd {
			m.show(currentCheckout, project.Summary())
			return nil
		}},
	)
	if project.Access {
		rows = append(rows, row{label: "Disconnect checkout", hint: "All project agents", open: func() tea.Cmd {
			return m.reviewConnection(
				"Disconnect checkout?",
				"Revoke project access for all agents in "+project.Project+
					". This leaves private memories, skill and hook files, and user-level sync unchanged.",
				"Checkout disconnected",
				func(_ context.Context) error { return project.Disconnect() },
			)
		}})
	}
	return rows
}

func (m *Model) previewRepair(agent cli.AgentSetup) tea.Cmd {
	project := m.repair
	return m.run("Reviewing project files", false, func(ctx context.Context) result {
		plan, err := project.PrepareRepair(ctx, agent.Tool)
		return result{apply: func(ui *Model) {
			if err != nil {
				ui.show("Check project files", err.Error())
				return
			}
			message := "Skill repaired · Start a fresh session"
			if agent.Startup {
				message = "Files repaired · Check trust in /hooks and start a fresh session"
			}
			ui.reviewConnection("Repair "+agentName(agent.Tool)+"?", plan.Summary(), message, plan.Apply)
		}}
	})
}

func (m *Model) reviewConnection(title, detail, message string, apply func(context.Context) error) tea.Cmd {
	return m.ask(title, detail, func() tea.Cmd {
		return m.run("Updating project connection", true, func(ctx context.Context) result {
			if err := ctx.Err(); err != nil {
				return result{err: err}
			}
			if err := apply(ctx); err != nil {
				return result{apply: func(ui *Model) {
					ui.cancelPrompt()
					ui.show("Check project connections", err.Error()+"\n\nChoose Check again to refresh this checkout.")
				}}
			}
			next := refreshed(ctx, message, cli.SyncReport{})
			if next.err != nil {
				return result{apply: func(ui *Model) {
					ui.goTo(home)
					ui.status = "Saved · Reopen Cairn to refresh"
				}}
			}
			return next
		})
	})
}
