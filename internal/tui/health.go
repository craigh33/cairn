package tui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
)

const (
	healthPage        = "Library health"
	healthItems       = "Findings"
	healthReview      = "Review finding"
	duplicates        = "Exact duplicates"
	possibleConflicts = "Possible conflicts"
	staleMemories     = "Stale memories"
	reviewedFindings  = "Reviewed"
)

type healthState struct {
	groups   map[string][]cli.HealthFinding
	category string
	current  cli.HealthFinding
}

func (m *Model) openHealth() tea.Cmd {
	return m.scanHealth(nil, "")
}

func (m *Model) healthStatus() string {
	switch m.page {
	case healthPage:
		if len(m.health.groups) == 0 {
			return "No findings"
		}
		return "Review only · Scanning leaves sharing unchanged"
	case healthReview:
		return m.health.current.Reason
	default:
		return ""
	}
}

func (m *Model) scanHealth(change *cli.HealthFinding, decision string) tea.Cmd {
	prefs, open := m.prefs, m.open
	return m.run("Checking library health", change != nil, func(ctx context.Context) result {
		var status string
		if change != nil {
			if err := change.Decide(ctx, prefs, open, decision); err != nil {
				return result{err: err}
			}
			status = "Decision saved on this machine"
			if decision == "" {
				status = "Reopened for review"
			}
		}
		findings, err := cli.LibraryHealth(ctx, prefs, open)
		if err != nil {
			return result{err: err}
		}
		groups := make(map[string][]cli.HealthFinding)
		labels := map[string]string{
			cli.HealthDuplicate: duplicates,
			cli.HealthConflict:  possibleConflicts,
			cli.HealthStale:     staleMemories,
		}
		for _, f := range findings {
			label := labels[f.Kind]
			if f.Decision != "" {
				label = reviewedFindings
			}
			groups[label] = append(groups[label], f)
		}
		return result{apply: func(ui *Model) {
			for ui.page != home && ui.page != healthPage {
				ui.returnPage()
			}
			ui.goTo(healthPage)
			ui.health = healthState{groups: groups}
			ui.status = status
		}}
	})
}

func (m *Model) healthRows() []row {
	var rows []row
	switch m.page {
	case healthPage:
		for _, label := range []string{duplicates, possibleConflicts, staleMemories, reviewedFindings} {
			count := len(m.health.groups[label])
			if label == reviewedFindings && count == 0 {
				continue
			}
			rows = append(rows, row{label: label, hint: countLabel(count, "finding"), open: func() tea.Cmd {
				if count == 0 {
					m.status = "No findings in this group"
					return nil
				}
				m.health.category = label
				m.goTo(healthItems)
				return nil
			}})
		}
		return append(rows, row{label: "Check again", hint: "Read local changes", open: m.openHealth})
	case healthItems:
		for _, f := range m.health.groups[m.health.category] {
			note := f.Items[0].Note
			hint := scopeLabel(note.Scope)
			switch f.Decision {
			case cli.HealthDismiss:
				hint = "Dismissed · " + hint
			case cli.HealthKeep:
				hint = "Kept · " + hint
			default:
				if len(f.Items) > 1 {
					hint = memoryCount(len(f.Items)) + " · " + hint
				}
			}
			rows = append(rows, row{label: memoryTitle(note), hint: hint, open: func() tea.Cmd {
				m.health.current = f
				m.goTo(healthReview)
				return nil
			}})
		}
		return rows
	default:
		return m.findingRows()
	}
}

func (m *Model) findingRows() []row {
	f := m.health.current
	rows := []row{{label: "View comparison", hint: "Reasons, agents and text", open: func() tea.Cmd {
		var b strings.Builder
		for _, item := range f.Items {
			fmt.Fprintf(&b, "%s · %s · revision %d\nSource %s · Agents %s\n\n", item.Module,
				scopeLabel(item.Note.Scope), item.Note.Revision, agentName(item.Note.Source.Tool),
				cmp.Or(strings.Join(item.Agents, ", "), "None"))
		}
		m.show("Private comparison", b.String()+f.Diff())
		return nil
	}}}
	for i, item := range f.Items {
		label := fmt.Sprintf("Open %d · %s", i+1, memoryTitle(item.Note))
		hint := item.Module + " · " + scopeLabel(item.Note.Scope)
		rows = append(rows, row{label: label, hint: hint, open: func() tea.Cmd { return m.openHealthMemory(item) }})
	}
	choices := []struct{ label, decision string }{{"Keep both", cli.HealthKeep}, {"Dismiss", cli.HealthDismiss}}
	if len(f.Items) == 1 {
		choices = choices[1:]
	}
	if f.Decision != "" {
		choices = []struct{ label, decision string }{{"Reopen", ""}}
	}
	for _, choice := range choices {
		rows = append(rows, row{label: choice.label, hint: "These revisions only", open: func() tea.Cmd {
			return m.ask(
				choice.label+"?",
				f.Reason+"\n\nThis decision stays on this machine. Memories and sharing stay unchanged.",
				func() tea.Cmd {
					return m.scanHealth(&f, choice.decision)
				},
			)
		}})
	}
	return rows
}

func (m *Model) openHealthMemory(item cli.HealthItem) tea.Cmd {
	prefs, open := m.prefs, m.open
	return m.run("Checking memory revision", false, func(ctx context.Context) result {
		current, err := config.ReadSettings("")
		if err != nil || current.StorageID() != prefs.StorageID() {
			return result{err: errors.New("storage changed, reopen Cairn")}
		}
		cfg := prefs.Config
		cfg.ReadOnly = true
		db, err := open(ctx, cfg)
		if err != nil {
			return result{err: err}
		}
		defer db.DB.Close()
		list, err := db.ListAll(ctx)
		if err != nil {
			return result{err: err}
		}
		return loadedMemories(ctx, prefs, db, list, func(ui *Model) {
			ui.expanded, ui.noteModule = true, item.Module
			ui.pos = slices.IndexFunc(ui.noteRows(), func(r row) bool {
				return reflect.DeepEqual(ui.memories[r.index], item.Note)
			})
			if ui.pos < 0 {
				ui.memoryList = memoryList{}
				ui.returnPage()
				ui.status = "Memory changed. Check the library again."
				return
			}
			ui.actionGroup, ui.actionExternal = false, item.Module != cli.LocalModule
			ui.actionOwned = !ui.actionExternal && item.Note.Source.Tool != obsidian.Tool
			var b strings.Builder
			fmt.Fprintln(&b, scopeLabel(item.Note.Scope))
			describeSources(&b, []models.Memory{item.Note}, ui.delivery)
			ui.show(memoryDetails, b.String()+"\n"+item.Note.Content)
		})
	})
}
