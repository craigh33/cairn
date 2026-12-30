package tui

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/discovery"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	welcome       = "Welcome to Cairn"
	firstRun      = "Review sharing"
	privateReview = "Import privately?"
	adopt         = "Adopt configuration"
)

func firstChoice(ctx context.Context, prefs config.Settings) result {
	providers, err := (cli.Workspace{}).Detect(ctx, config.Providers())
	if err != nil {
		return result{err: err}
	}
	w := cli.Workspace{Root: prefs.Config.Root, Project: prefs.Machine.Project, Repo: prefs.Machine.Repository}
	var project []discovery.Provider
	if scope, scopeErr := w.AdoptionScope(); scopeErr == nil && scope.Repo != "" {
		project, err = scope.Detect(ctx, config.Providers())
		if err != nil {
			return result{err: err}
		}
	}
	_, filters, _ := cli.SyncSettings(prefs)
	return result{apply: func(ui *Model) {
		ui.savedFilters = filters
		ui.prefs = prefs
		ui.loadArtwork()
		ui.goTo(welcome)
		ui.choices = nil
		ui.sources = providers
		for i, p := range providers {
			if len(project) > i && project[i].Configured {
				ui.sources[i].Status = "project config"
				ui.sources[i].Configured = true
			}
			if p.Installed || ui.sources[i].Configured {
				ui.choices = append(ui.choices, p.Tool)
			}
		}
		ui.topicsSet = prefs.Portable.ClaudeTopics != nil
		ui.importTopics = slices.Contains(ui.choices, claudeName)
		if ui.topicsSet {
			ui.importTopics = prefs.Portable.ImportsClaudeTopics()
		}
		ui.status = ""
	}}
}

func (m *Model) welcomeRows() []row {
	return []row{
		{label: "Start empty", hint: "No agent imports or sharing", open: m.startEmpty},
		{label: "Import privately", hint: "Review sources · No sharing", open: m.reviewPrivate},
		{label: firstRun, hint: "Choose agents and sources", open: m.chooseSharing},
	}
}

func (m *Model) startEmpty() tea.Cmd {
	prefs := cli.InitialPreferences(m.prefs, nil, false, true)
	// An existing portable library still participates in local refresh.
	if filesystem.NewPlan(prefs.Config.Root).Exists("cairn.json") {
		return m.ask(
			"Open existing library?",
			"Read existing .cairn notes\nnow and on every refresh.\nNo agent imports or sharing.\nExisting notes stay in place.",
			func() tea.Cmd { return m.startSync(prefs, nil) },
		)
	}
	return m.startSync(prefs, nil)
}

func (m *Model) chooseSharing() tea.Cmd {
	m.goTo(choose)
	m.source = firstRun
	return nil
}

func topicSummary(enabled bool) string {
	if enabled {
		return "Claude Code topics every refresh"
	}
	return "Claude Code topic import off"
}

func (m *Model) reviewPrivate() tea.Cmd {
	prefs := cli.InitialPreferences(m.prefs, m.choices, m.importTopics, true)
	detail := "Read .cairn · Claude Code off"
	if prefs.Portable.ImportsClaudeTopics() {
		detail = "Claude Code topics + .cairn"
	}
	detail += "\nNow and on every refresh\nNo agent receives notes."
	if tools := prefs.Enabled(); len(tools) > 0 {
		detail += "\nScan " + countLabel(len(tools), "profile") + " for review\n" + agentNames(tools)
	}
	detail += "\nNo startup hooks or new copies."
	detail += "\n\nImport individual Markdown files later in Local → Import files."
	return m.ask(privateReview, detail, func() tea.Cmd { return m.startSync(prefs, nil) })
}

func (m *Model) initialSync() tea.Cmd {
	if len(m.choices) == 0 {
		return m.reviewPrivate()
	}
	prefs := cli.InitialPreferences(m.prefs, m.choices, m.importTopics, m.topicsSet)
	open, filters := m.open, maps.Clone(m.filters)
	recipients := slices.Clone(m.choices)
	return m.run("Reviewing local sources and startup hooks", false, func(ctx context.Context) result {
		plan, err := cli.PrepareProviderSync(ctx, prefs, open, recipients)
		if err != nil {
			return result{err: err}
		}
		if err = plan.Customise(filters); err != nil {
			return result{err: err}
		}
		summary := "Read .cairn now and each refresh\n" + topicSummary(prefs.Portable.ImportsClaudeTopics()) +
			"\n" + plan.SummaryWithNames(agentNames)
		return result{apply: func(ui *Model) {
			ui.ask(autoSync, summary, func() tea.Cmd { return ui.startSync(prefs, &plan) })
			ui.status = "Copy to .cairn · All projects"
			ui.privateSetup = func() tea.Cmd {
				ui.cancelPrompt()
				return ui.reviewPrivate()
			}
		}}
	})
}

func (m *Model) startSync(prefs config.Settings, review *cli.ProviderPlan) tea.Cmd {
	open := m.open
	return m.run("Setting up and syncing memories", true, func(ctx context.Context) result {
		setup, err := cli.StartProviders(ctx, prefs, open, review)
		if err != nil {
			return result{err: err}
		}
		out := syncView(ctx, setup.Report, setup.Menu, setup.Offline)
		if review == nil && len(prefs.Enabled()) == 0 {
			return out
		}
		hint := configurationHint(setup.Adoption, setup.ScanError)
		return result{apply: func(ui *Model) {
			out.apply(ui)
			ui.reviewHint = hint
			switch {
			case setup.ConnectionError != nil:
				ui.status = "g Review sync · " + setup.ConnectionError.Error()
			case review != nil:
				ui.status = "Sync configured · Review hook trust and start a new session"
			default:
				ui.status += " · Private only"
			}
		}}
	})
}

// Keep only counts on Overview. A later review always reads the latest files.
func configurationHint(a cli.Adoption, err error) string {
	if err != nil {
		return "a  Retry scan"
	}
	skills := 0
	for _, item := range a.Items {
		if item.Kind == models.Bundle {
			skills++
		}
	}
	var parts []string
	if skills > 0 {
		parts = append(parts, countLabel(skills, "skill"))
	}
	if other := len(a.Items) - skills; other > 0 {
		parts = append(parts, countLabel(other, "file"))
	}
	if len(a.Notices) > 0 {
		parts = append(parts, countLabel(len(a.Notices), "notice"))
	}
	if len(parts) == 0 {
		return ""
	}
	return "a  " + strings.Join(parts, " · ")
}

func (m *Model) discoverConfig() tea.Cmd {
	w, enabled := m.workspaceFor(""), m.prefs.Enabled()
	if len(enabled) == 0 {
		m.providerPicker(settings)
		m.status = "Choose providers to review configuration files"
		return nil
	}
	return m.run("Finding existing configuration", false, func(ctx context.Context) result {
		a, err := w.Adoption(ctx, enabled)
		return result{err: err, apply: func(ui *Model) { ui.openAdoption(a) }}
	})
}

func (m *Model) openAdoption(a cli.Adoption) {
	m.reviewHint = ""
	m.goTo(adopt)
	m.adoption = a
	m.items = a.Items
	for _, item := range a.Items {
		m.selected[item.ID] = true
	}
	lines := append([]string{}, m.overview...)
	if a.Repo != "" {
		lines = append(lines, "Project  ·  "+a.Project+"  "+a.Repo)
	}
	lines = append(lines, "", "Only approved copies enter .cairn. Your agent files stay untouched.")
	m.diagnostics = strings.Join(append(lines, a.Notices...), "\n")
	if len(a.Items) == 0 {
		m.goTo(home)
		m.show("No new configuration", strings.Join(append(lines, a.Notices...), "\n"))
		return
	}
	m.status = fmt.Sprintf("%d selected · %d notices", len(a.Items), len(a.Notices))
}

func (m *Model) adoptionKey(key string) tea.Cmd {
	switch key {
	case keySpace, " ":
		m.toggleItem()
	case "s":
		skills := make(map[string]bool)
		for _, item := range m.items {
			if item.Kind == models.Bundle {
				skills[item.ID] = true
			}
		}
		if len(skills) == 0 {
			m.status = "No skills found · selection unchanged"
			return nil
		}
		m.selected = skills
		m.status = countLabel(len(skills), "skill") + " selected · r Review"
	case "n":
		m.show("Discovery details", m.diagnostics)
	case "r", keySave:
		return m.reviewAdoption()
	}
	return nil
}

func (m *Model) reviewAdoption() tea.Cmd {
	if len(m.selected) == 0 {
		m.status = "Select with Space or press Esc to skip"
		return nil
	}
	a, detail, prefs := m.adoption, m.diagnostics, m.prefs
	bind := false
	var ids []string
	var info strings.Builder
	fmt.Fprintf(&info, "Save %s to %s\n\n", countLabel(len(m.selected), "item"), m.prefs.Config.Root)
	for _, item := range a.Items {
		if m.selected[item.ID] {
			ids = append(ids, item.ID)
			bind = bind || item.Scope.Project != "" && prefs.Machine.Project == ""
			fmt.Fprintf(
				&info,
				"%s · %s · %s\n",
				scopeLabel(item.Scope),
				agentName(item.Source.Tool),
				artifactLabel(item),
			)
			for _, warning := range item.Warnings {
				fmt.Fprintln(&info, warning)
			}
		}
	}
	if bind {
		fmt.Fprintf(&info, "\nRemember project %s on this machine in %s\n", a.Project, a.Repo)
	}
	return m.run("Preparing the import preview", false, func(ctx context.Context) result {
		plan, err := a.Prepare(ctx, ids)
		if err != nil {
			return result{err: err}
		}
		fmt.Fprintf(&info, "\n%s\n", detail)
		for _, file := range plan.Files() {
			appendChange(&info, plan, file)
		}
		return result{apply: func(ui *Model) {
			ui.ask("Adopt into .cairn?", info.String(), func() tea.Cmd {
				return ui.applyAdoption(plan, prefs, bind, ids)
			})
		}}
	})
}

func (m *Model) adoptionRows() []row {
	rows := make([]row, 0, len(m.items))
	for i, item := range m.items {
		label := mark(m.selected[item.ID]) + agentName(item.Source.Tool) + "  " + artifactLabel(item)
		hint := scopeLabel(item.Scope) + " · " + string(item.Kind)
		rows = append(rows, row{label: label, hint: hint, index: i})
	}
	return rows
}

func (m *Model) applyAdoption(plan cli.Review, prefs config.Settings, bind bool, ids []string) tea.Cmd {
	a := m.adoption
	return m.run("Saving approved configuration", true, func(ctx context.Context) result {
		if bind {
			if err := prefs.Change(config.ProjectKey, a.Project+"="+a.Repo); err != nil {
				return result{err: err}
			}
		}
		if err := plan.Apply(); err != nil {
			return result{err: err}
		}
		status := fmt.Sprintf("%d adopted · agent files unchanged", len(ids))
		if err := a.RecordMatches(ctx, ids); err != nil {
			status += " · review managed files to record baselines"
		}
		if bind {
			if err := prefs.Save(config.ProjectKey); err != nil {
				status += " · project binding failed, press p"
			}
		}
		return refreshed(ctx, status, cli.SyncReport{})
	})
}
