package tui

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func (m *Model) moduleMenu() []row {
	item := m.modules.current
	memoryHint := memoryCount(item.Memories - item.Archived)
	unavailable := item.Status == moduleDisabled || item.Status == moduleNeedsReview
	recipients := cmp.Or(strings.Join(item.Providers, ", "), "Private")
	if item.Writable {
		memoryHint += fmt.Sprintf(" · %d in .cairn", item.Portable)
		if item.Automatic {
			memoryHint += " · Auto"
		} else {
			memoryHint += " · Manual"
		}
		if item.Status == moduleOffline {
			memoryHint = fmt.Sprintf("Offline · %d in .cairn", item.Portable)
		}
	} else if unavailable {
		recipients = item.Status
	}
	rows := []row{
		{section: "Contents", label: notes, hint: memoryHint, open: func() tea.Cmd {
			if unavailable {
				m.goTo(moduleUpdates)
				m.status = "Review this source to view memories"
				return nil
			}
			return m.moduleMemories(item.Key)
		}},
		{label: moduleSkills, hint: countLabel(item.SkillCount, "skill"), open: m.openSkills},
	}
	if item.Writable {
		rows = append(rows, row{label: moduleRules, hint: "All projects and personal", open: m.openRules})
	} else if len(item.Excluded) > 0 && !unavailable {
		rows = append(
			rows,
			row{label: excludedPage, hint: countLabel(len(item.Excluded), "item"), open: func() tea.Cmd {
				m.goTo(excludedPage)
				return nil
			}},
		)
	}
	rows = append(rows, row{section: manageSection, label: moduleSharing, hint: recipients, open: func() tea.Cmd {
		if unavailable {
			m.goTo(moduleUpdates)
			m.status = "Review this source before sharing"
			return nil
		}
		m.goTo(moduleSharing)
		m.choices = slices.Clone(item.Providers)
		return nil
	}})
	if item.Writable {
		archiveHint := "Expired or held memories"
		if item.Status != moduleOffline {
			archiveHint = fmt.Sprintf("%d expired or held", item.Archived)
		}
		rows = append(rows, row{label: importFiles, hint: "Review before adding", open: m.detect})
		rows = append(
			rows,
			row{label: pinnedSourcesPage, hint: "Pinned modules from a checkout", open: m.reviewSources},
			row{
				label: archivePage,
				hint:  archiveHint,
				open:  func() tea.Cmd { return m.readNotes(cli.LocalModule, "", true) },
			},
			row{
				section: "This checkout",
				label:   threadsPage,
				hint:    "Private project conversations",
				open:    func() tea.Cmd { return m.openThreads("") },
			},
		)
		if m.repair.Access {
			rows = append(rows, row{label: handoffPage, hint: "Wrap up or resume work", open: m.openHandoff})
		}
	} else {
		hint := item.Status
		if len(item.Pending) > 0 {
			hint += " · " + countLabel(len(item.Pending), "pending change")
		}
		rows = append(rows, row{label: moduleUpdates, hint: hint, open: func() tea.Cmd {
			m.goTo(moduleUpdates)
			return nil
		}})
	}
	return rows
}

func (m *Model) openSkills() tea.Cmd {
	key, prefs, open := m.modules.current.Key, m.prefs, m.open
	return m.run("Checking skill installations", false, func(ctx context.Context) result {
		items, err := cli.ModuleSkills(ctx, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			ui.modules.skills = slices.DeleteFunc(items, func(skill cli.ModuleSkill) bool { return skill.Key != key })
			ui.goTo(moduleSkills)
			if len(ui.modules.skills) == 0 {
				ui.status = "No saved skills"
			}
		}}
	})
}

func (m *Model) openRules() tea.Cmd {
	w := m.workspaceFor("")
	return m.run("Reading rules and instructions", false, func(ctx context.Context) result {
		items, err := w.Inventory(ctx)
		return result{err: err, apply: func(ui *Model) {
			ui.modules.rules = slices.DeleteFunc(
				items,
				func(a models.Artifact) bool { return a.Kind != models.Guidance && a.Kind != models.Conditional },
			)
			ui.goTo(moduleRules)
			if len(ui.modules.rules) == 0 {
				ui.status = "No saved rules or instructions"
			}
		}}
	})
}

func (m *Model) contentRows() []row {
	var rows []row
	if m.page == moduleRules {
		for i, item := range m.modules.rules {
			hint := string(item.Kind) + " · " + item.Source.Tool + " · " + scopeLabel(item.Scope)
			rows = append(rows, row{label: artifactLabel(item), hint: hint, index: i, open: func() tea.Cmd {
				m.items = m.modules.rules
				m.inspectRow()
				return nil
			}})
		}
	} else {
		for _, skill := range m.modules.skills {
			hint := cmp.Or(strings.Join(skill.Installed, ", "), "No verified install")
			if len(skill.Stale) > 0 {
				hint += " · Older copy " + strings.Join(skill.Stale, ", ")
			}
			if len(skill.Blocked) > 0 {
				hint += " · Blocked " + strings.Join(skill.Blocked, ", ")
			}
			rows = append(rows, row{label: path.Base(skill.Entry.Path), hint: hint, open: func() tea.Cmd {
				m.showSkill(skill)
				return nil
			}})
		}
	}
	item := m.modules.current
	if item.Writable {
		return append(
			rows,
			row{section: manageSection, label: importFiles, hint: "Review before adding", open: m.detect},
		)
	}
	if item.Status == moduleDisabled || item.Status == moduleNeedsReview {
		return append(
			rows,
			row{label: moduleUpdates, hint: item.Status, open: func() tea.Cmd { m.goTo(moduleUpdates); return nil }},
		)
	}
	if item.Skills {
		return append(
			rows,
			row{
				section: manageSection,
				label:   "Stop including skills",
				hint:    "Keep memory access",
				open: func() tea.Cmd {
					return m.reviewModule(cli.ModuleChange{Action: "disable-skills", Key: item.Key})
				},
			},
		)
	}
	return append(
		rows,
		row{
			section: manageSection,
			label:   "Review skills from source",
			hint:    "Check source revision",
			open:    m.reviewSkills,
		},
	)
}

func (m *Model) showSkill(skill cli.ModuleSkill) {
	entry := skill.Entry
	detail := fmt.Sprintf(
		"Module  %s\nSource  %s\nScope  %s\nPath  %s\nRevision  %d\nVerified installations  %s",
		skill.Key,
		entry.Source.Tool,
		scopeLabel(entry.Scope),
		entry.Path,
		entry.Revision,
		cmp.Or(strings.Join(skill.Installed, ", "), "None"),
	)
	if len(skill.Stale) > 0 {
		detail += "\nOlder copy  " + strings.Join(skill.Stale, ", ") + " · Check the backup directory and retry sync"
	}
	if len(skill.Blocked) > 0 {
		detail += "\nBlocked  " + strings.Join(skill.Blocked, ", ") + " · Check for a name collision or local edits"
	}
	if entry.Activation != "" {
		detail += "\nActivation  " + entry.Activation
	}
	if len(entry.Targets) > 0 {
		detail += "\nTargets  " + strings.Join(entry.Targets, ", ")
	}
	m.show(path.Base(entry.Path), detail)
}

func (m *Model) reviewSkills() tea.Cmd {
	item, prefs, open := m.modules.current, m.prefs, m.open
	return m.run("Reviewing source and skills", false, func(ctx context.Context) result {
		plan, err := cli.PrepareModuleSkills(ctx, prefs, open, item.Key, true)
		return result{err: err, apply: func(ui *Model) {
			summary, _, _ := strings.Cut(plan.Summary(), "\nConfirm this review")
			ui.ask(
				"Update module and skills?",
				"Include eligible skills for approved agents.\nReview the source revision and memories too.\n\n"+summary,
				func() tea.Cmd { return ui.applyModule(plan.Apply) },
			)
		}}
	})
}

func (m *Model) sharingRows() []row {
	item := m.modules.current
	if m.page == moduleSharing && item.Writable {
		rows := []row{
			{
				label: "Agent access · All modules",
				hint:  cmp.Or(strings.Join(m.receivers, ", "), "No connected agents"),
				open:  m.openSync,
			},
			{label: "How sharing works", open: func() tea.Cmd {
				m.show(
					"Local sharing",
					"Agent access applies across modules. Use source, project and memory filters to narrow each agent’s access. External modules also need their own recipients.\n\nOnly eligible synced memories are sent at startup.",
				)
				return nil
			}},
		}
		if !m.syncEnabled && len(m.receivers) == 0 {
			rows = append(
				rows,
				row{
					label: "Sync to .cairn only",
					hint:  "Keep agents disconnected",
					open:  func() tea.Cmd { return m.syncKey("l") },
				},
			)
		}
		return rows
	}
	var connected []string
	var rows []row
	for _, tool := range config.Providers() {
		hint := "Needs sync approval"
		if slices.Contains(m.receivers, tool) {
			if m.savedFilters[tool].Paused {
				hint = "Memory delivery paused"
			} else {
				hint = "Connected"
				connected = append(connected, tool)
			}
		}
		rows = append(rows, row{label: mark(slices.Contains(m.choices, tool)) + tool, hint: hint, open: func() tea.Cmd {
			m.toggleChoice(tool)
			return nil
		}})
	}
	selected := cmp.Or(strings.Join(m.choices, ", "), "Private")
	if m.page == moduleRecipients {
		if len(connected) > 0 {
			rows = append(rows, row{
				label: "Use connected agents", hint: strings.Join(connected, ", "),
				open: func() tea.Cmd {
					m.choices = slices.Clone(connected)
					return nil
				},
			})
		}
		return append(rows, row{section: nextSection, label: "Done", hint: selected, open: func() tea.Cmd {
			m.modules.draft.Providers = slices.Clone(m.choices)
			m.returnPage()
			if m.page == cataloguePage {
				m.modules.selections[m.modules.draft.ID] = m.modules.draft
			}
			return nil
		}})
	}
	return append(rows, row{section: nextSection, label: review, hint: selected, open: func() tea.Cmd {
		if slices.Equal(item.Providers, m.choices) {
			m.status = "No changes"
			return nil
		}
		return m.reviewModule(cli.ModuleChange{Action: "share", Key: item.Key, Providers: slices.Clone(m.choices)})
	}})
}

func (m *Model) updateRows() []row {
	item := m.modules.current
	type choice struct{ label, action string }
	var rows []row
	if m.page == pendingPage {
		for _, id := range item.Pending {
			choices := []choice{{"Use incoming", "accept"}}
			switch item.PendingBase[id] {
			case models.Note:
				choices = append(choices, choice{"Keep mine", "keep"}, choice{"Copy memory to Local", "copy"})
			case "":
				choices = append(choices, choice{"Reject new entry", "keep"})
			case models.Bundle:
				choices[0].label = "Review skill change"
			case models.Conditional, models.Guidance:
				continue
			}
			for _, choice := range choices {
				rows = append(rows, row{label: choice.label + " · " + id, open: func() tea.Cmd {
					return m.reviewModule(cli.ModuleChange{Action: choice.action, Key: item.Key + "/" + id})
				}})
			}
		}
		return rows
	}
	rows = append(rows, row{label: "Current revision", hint: item.Status, open: func() tea.Cmd {
		m.show(
			"Current revision",
			item.Summary()+"\n"+item.Ref+"\n"+cmp.Or(item.Commit, "No verified revision available"),
		)
		return nil
	}})
	if len(item.Pending) > 0 {
		rows = append(
			rows,
			row{
				label: review,
				hint:  countLabel(len(item.Pending), "item"),
				open:  func() tea.Cmd { m.goTo(pendingPage); return nil },
			},
		)
	}
	if item.Status == moduleNeedsReview {
		rows = append(rows, row{
			label: mark(item.ReviewRevisions) + reviewRevisions, hint: "This machine only",
			open: func() tea.Cmd {
				m.modules.current.ReviewRevisions = !item.ReviewRevisions
				return nil
			},
		})
		rows = append(rows, row{label: "Review source", hint: "Check host and saved choices", open: m.reviewSource})
	}
	actions := []choice{{"Disable module", disableAction}, {"Remove module", "remove"}}
	if item.Status == moduleDisabled {
		actions[0].label, actions[0].action = "Enable module", "enable"
	} else if item.Status != moduleNeedsReview {
		label, action := "Pause refresh", "pause"
		if item.Status == "paused" {
			label, action = "Resume refresh", "resume"
		}
		rows = append(
			rows,
			row{
				label: label,
				hint:  "Keep approved content",
				open:  func() tea.Cmd { return m.reviewModule(cli.ModuleChange{Action: action, Key: item.Key}) },
			},
		)
		if item.CanRollback {
			rows = append(rows, row{
				label: "Roll back",
				hint:  "Previous revision",
				open:  func() tea.Cmd { return m.reviewModule(cli.ModuleChange{Action: "rollback", Key: item.Key}) },
			})
		}
	}
	if item.Memories > 0 && item.Commit != "" && item.Status != moduleDisabled {
		mode := map[bool]choice{
			false: {reviewRevisions, "review-revisions"},
			true:  {"Allow automatic memory updates", "auto-update"},
		}[item.ReviewRevisions]
		rows = append(rows, row{
			label: mode.label, hint: "This machine only",
			open: func() tea.Cmd { return m.reviewModule(cli.ModuleChange{Action: mode.action, Key: item.Key}) },
		})
	}
	for _, choice := range actions {
		rows = append(
			rows,
			row{
				label: choice.label,
				open:  func() tea.Cmd { return m.reviewModule(cli.ModuleChange{Action: choice.action, Key: item.Key}) },
			},
		)
	}
	return rows
}
