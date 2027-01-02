package tui

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	disableAction     = "disable"
	moduleOffline     = "offline"
	moduleDisabled    = "disabled"
	moduleNeedsReview = "review source"
	manageSection     = "Manage"
	nextSection       = "Next"
	modulesPage       = "Modules"
	connectModules    = "Connect these modules?"
	cataloguePage     = "Choose modules"
	pinnedSourcesPage = "Review sources"
	moduleRecipients  = "Module recipients"
	pendingPage       = "Module changes"
	excludedPage      = "Excluded entries"
	moduleOptions     = "Module options"
	moduleSharing     = "Sharing"
	moduleRules       = "Rules & instructions"
	moduleSkills      = "Skills"
	moduleUpdates     = "Source & updates"
	reviewRevisions   = "Review each memory revision"
	importFiles       = "Import files"
)

type moduleState struct {
	pins         []cli.SourceReview
	descriptions map[string]string
	saved        map[string]models.ModuleSelection
	selections   map[string]models.ModuleSelection
	items        []cli.ModuleInfo
	available    []string
	source       cli.SourceOptions
	current      cli.ModuleInfo
	skills       []cli.ModuleSkill
	rules        []models.Artifact
	draft        models.ModuleSelection
	checked      bool
}

func (m *Model) openModule(item cli.ModuleInfo) {
	m.modules.current = item
	m.goTo(modulesPage)
}

func (m *Model) moduleTitle() string {
	name := m.modules.current.Key
	if m.modules.current.Writable {
		name = localLabel
	}
	switch m.page {
	case cataloguePage, pinnedSourcesPage:
		return m.page
	case moduleRecipients, moduleOptions:
		return m.page + " · " + m.modules.draft.ID
	case modulesPage:
		return name
	default:
		return m.page + " · " + name
	}
}

func (m *Model) moduleFooter() string {
	const toggle = "Space Toggle  Enter Toggle  Esc"
	switch m.page {
	case modulesPage:
		actions := "Enter Open  g Sharing  a Add source  ↑↓ Move  Esc Back"
		if m.modules.current.Writable && len(m.receivers) == 0 && !m.syncEnabled {
			actions += "  l Dotfiles only"
		}
		return actions
	case threadsPage:
		return "Enter Open  / Search  Esc Back"
	case threadMessages:
		if len(m.selected) > 0 {
			return "Enter Actions  Space Pick  / Search  Esc"
		}
		return "Enter Read  Space Pick  / Search  Esc Back"
	case cataloguePage:
		if m.pos < len(m.modules.available) {
			return "Space Pick  Enter Options  s Skills  t Recipients  f Git ref  Esc"
		}
		if m.pos == len(m.modules.available) {
			return toggle + "  f Git ref"
		}
		return "Enter Open  f Git ref  Esc Back"
	case moduleOptions:
		if m.pos < 2 {
			return toggle
		}
	case moduleUpdates:
		if m.modules.current.Status == moduleNeedsReview && m.pos == 1 {
			return toggle
		}
	case excludedPage:
		return "↑↓ Move  Enter Review  Esc Back"
	case moduleRecipients, moduleSharing:
		if (m.page == moduleRecipients || !m.modules.current.Writable) && m.pos < len(config.Providers()) {
			return "Space Pick  Enter Toggle  Esc"
		}
	}
	return openActions
}

func (m *Model) moduleRows() []row {
	switch m.page {
	case threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat:
		return m.threadRows()
	case pinnedSourcesPage:
		return m.pinRows()
	case cataloguePage, moduleOptions:
		return m.catalogueRows()
	case moduleRecipients, moduleSharing:
		return m.sharingRows()
	case excludedPage:
		item := m.modules.current
		var rows []row
		for _, id := range item.Excluded {
			rows = append(rows, row{label: "Include · " + id, open: func() tea.Cmd {
				return m.reviewModule(cli.ModuleChange{Action: "include", Key: item.Key + "/" + id})
			}})
		}
		return rows
	case moduleUpdates, pendingPage:
		return m.updateRows()
	case moduleSkills, moduleRules:
		return m.contentRows()
	default:
		return m.moduleMenu()
	}
}

func (m *Model) moduleKey(key string) tea.Cmd {
	space := key == " " || key == keySpace
	switch m.page {
	case cataloguePage:
		return m.catalogueKey(key)
	case moduleRecipients, moduleSharing:
		if space && (m.page == moduleRecipients || !m.modules.current.Writable) && m.pos < len(config.Providers()) {
			return m.openPage()
		}
	case moduleOptions:
		if space && m.pos < 2 {
			return m.openPage()
		}
	case moduleUpdates:
		if space && m.modules.current.Status == moduleNeedsReview && m.pos == 1 {
			return m.openPage()
		}
	case modulesPage:
		if key == "g" {
			return m.openSync()
		}
		if key == "l" && m.modules.current.Writable && len(m.receivers) == 0 && !m.syncEnabled {
			return m.syncKey("l")
		}
		if key == "a" {
			return m.addSource()
		}
	}
	return nil
}

func (m *Model) catalogueKey(key string) tea.Cmd {
	s := &m.modules
	if m.pos == len(s.available) && (key == keySpace || key == " ") {
		return m.openPage()
	}
	if key == "f" {
		return m.selectRef()
	}
	if m.pos < len(s.available) {
		id := s.available[m.pos]
		choice := s.selections[id]
		switch key {
		case keySpace, " ":
			m.selected[id] = !m.selected[id]
			m.status = ""
		case "s":
			choice.Skills = !choice.Skills
			s.selections[id] = choice
		case "t":
			s.draft = choice
			m.goTo(moduleRecipients)
			m.choices = slices.Clone(choice.Providers)
		}
	}
	return nil
}

func (m *Model) addSource() tea.Cmd {
	return m.sourceInput(nil)
}

func (m *Model) sourceInput(saved *cli.SourceReview) tea.Cmd {
	label := "Git repository or local folder"
	if saved != nil {
		label = "Local source folder for " + saved.Key
	}
	return m.input(label, "", func(repo string) tea.Cmd {
		repo = strings.TrimSpace(repo)
		if repo == "" {
			m.status = "Enter a Git address or folder"
			return nil
		}
		if strings.HasPrefix(repo, "~/") {
			dir, err := os.UserHomeDir()
			if err != nil {
				m.status = "Enter an absolute path to the source folder"
				return nil
			}
			repo = filepath.Join(dir, repo[2:])
		}
		if saved != nil {
			if !filepath.IsAbs(repo) {
				m.status = "Enter an absolute path to the source folder"
				return nil
			}
			m.cancelInput()
			options := saved.Options(repo)
			options.ReviewRevisions = m.modules.current.ReviewRevisions
			return m.readSource(options)
		}
		return m.readSource(cli.SourceOptions{Repo: repo})
	})
}

func (m *Model) catalogueRows() []row {
	s := &m.modules
	if m.page == moduleOptions {
		return []row{
			{
				label: mark(s.checked) + "Include module",
				hint:  s.descriptions[s.draft.ID],
				open:  func() tea.Cmd { s.checked = !s.checked; return nil },
			},
			{
				label: mark(s.draft.Skills) + "Include skills",
				hint:  "Review eligible installations",
				open:  func() tea.Cmd { s.draft.Skills = !s.draft.Skills; return nil },
			},
			{label: "Recipients", hint: cmp.Or(agentNames(s.draft.Providers), "Private"), open: func() tea.Cmd {
				m.goTo(moduleRecipients)
				m.choices = slices.Clone(s.draft.Providers)
				return nil
			}},
			{label: "Done", open: func() tea.Cmd {
				m.returnPage()
				s.selections[s.draft.ID] = s.draft
				m.selected[s.draft.ID] = s.checked
				return nil
			}},
		}
	}
	var rows []row
	for _, id := range s.available {
		choice := s.selections[id]
		hint := s.descriptions[id]
		if m.selected[id] || choice.Skills || len(choice.Providers) > 0 {
			hint = cmp.Or(
				agentNames(choice.Providers),
				"Private",
			) + " · " + map[bool]string{false: "skills off", true: "skills on"}[choice.Skills]
		}
		rows = append(rows, row{label: mark(m.selected[id]) + id, hint: hint, open: func() tea.Cmd {
			s.draft, s.checked = choice, m.selected[id]
			m.goTo(moduleOptions)
			return nil
		}})
	}
	return append(rows,
		row{
			section: nextSection, label: mark(s.source.ReviewRevisions) + reviewRevisions,
			hint: "Require review on this machine for all selected modules",
			open: func() tea.Cmd {
				s.source.ReviewRevisions = !s.source.ReviewRevisions
				return nil
			},
		},
		row{label: "Review selection", open: m.reviewSelection},
		row{label: "Branch, tag or commit", hint: cmp.Or(s.source.Ref, "Source default"), open: m.selectRef},
	)
}

func (m *Model) selectRef() tea.Cmd {
	return m.input("Follow a branch or pin a tag or commit", m.modules.source.Ref, func(value string) tea.Cmd {
		source := m.modules.source
		source.Ref = strings.TrimSpace(value)
		return m.readSource(source)
	})
}

func (m *Model) reviewSelection() tea.Cmd {
	s := &m.modules
	opts := s.source
	opts.Selections = make(map[string]models.ModuleSelection)
	for _, name := range s.available {
		if m.selected[name] {
			opts.Modules = append(opts.Modules, name)
			opts.Selections[name] = s.selections[name]
		}
	}
	if len(opts.Modules) == 0 {
		m.status = "Select modules with Space"
		return nil
	}
	return m.readSource(opts)
}

func (m *Model) reviewSource() tea.Cmd {
	key := m.modules.current.Key
	return m.run("Reading saved source", false, func(ctx context.Context) result {
		saved, err := cli.InspectSource(ctx, key)
		return result{err: err, apply: func(ui *Model) {
			ui.confirmSource(saved)
		}}
	})
}

func (m *Model) confirmSource(saved cli.SourceReview) tea.Cmd {
	if saved.Blocked != "" {
		m.show(saved.Key, saved.Summary())
		return nil
	}
	title := "Fetch this source for review?"
	if saved.Local {
		title = "Choose a local folder for this source?"
	}
	return m.ask(title, saved.Summary(), func() tea.Cmd {
		m.cancelPrompt()
		if !saved.Local {
			options := saved.Options("")
			options.ReviewRevisions = m.modules.current.ReviewRevisions
			return m.readSource(options)
		}
		return m.sourceInput(&saved)
	})
}

func (m *Model) reviewSources() tea.Cmd {
	return m.input("Checkout or configuration directory · Enter for current folder", "", func(dir string) tea.Cmd {
		m.cancelInput()
		return m.run("Reading declarations", false, func(ctx context.Context) result {
			reviews, err := cli.InspectSources(ctx, cmp.Or(dir, "."))
			return result{err: err, apply: func(ui *Model) {
				ui.modules.pins = reviews
				ui.goTo(pinnedSourcesPage)
				ui.status = "No hosts contacted · Enter to review one source"
			}}
		})
	})
}

func (m *Model) pinRows() []row {
	var rows []row
	for _, review := range m.modules.pins {
		rows = append(rows, row{label: review.Key, hint: cmp.Or(review.Blocked, review.Host+" · "+review.Ref),
			open: func() tea.Cmd { return m.confirmSource(review) }})
	}
	return rows
}

func (m *Model) readSource(options cli.SourceOptions) tea.Cmd {
	open := m.open
	previous := m.modules.saved
	return m.run("Reviewing catalogue", false, func(ctx context.Context) result {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return result{err: err}
		}
		plan, err := cli.PrepareSource(ctx, prefs, open, options)
		if err != nil {
			return result{err: err}
		}
		for id := range options.Selections {
			old, current := previous[id], plan.Saved[id]
			if old.Skills != current.Skills || !slices.Equal(old.Providers, current.Providers) {
				return result{err: errors.New("module permissions changed, press f then Enter to reload")}
			}
		}
		return result{apply: func(ui *Model) {
			if len(options.Modules) > 0 {
				summary, _, _ := strings.Cut(plan.Summary(), "\nConfirm this review")
				ui.ask(connectModules, summary, func() tea.Cmd { return ui.applyModule(plan.Apply) })
				return
			}
			ui.showCatalogue(options, plan)
		}}
	})
}

func (m *Model) showCatalogue(options cli.SourceOptions, plan cli.SourcePlan) {
	previous := m.modules.saved
	var drafts map[string]models.ModuleSelection
	if m.page == entry && m.back == cataloguePage {
		drafts = m.modules.selections
	}
	selected := m.selected
	m.goTo(cataloguePage)
	m.modules.available = plan.Available
	m.modules.descriptions = plan.Descriptions
	m.modules.source = options
	m.modules.saved = plan.Saved
	m.modules.selections = make(map[string]models.ModuleSelection, len(plan.Available))
	for _, id := range plan.Available {
		choice, saved := plan.Saved[id]
		if !saved {
			choice = models.ModuleSelection{ID: id, Enabled: true}
		}
		if draft, ok := drafts[id]; ok {
			if slices.Equal(previous[id].Providers, choice.Providers) {
				choice.Providers = draft.Providers
			}
			if previous[id].Skills == choice.Skills {
				choice.Skills = draft.Skills
			}
			m.selected[id] = selected[id]
		}
		m.modules.selections[id] = choice
	}
	m.status = "New modules start private · Enter for skills and sharing"
}

func (m *Model) reviewModule(change cli.ModuleChange) tea.Cmd {
	prefs, open := m.prefs, m.open
	return m.run("Reviewing module", false, func(ctx context.Context) result {
		plan, err := change.Review(ctx, prefs, open)
		return result{err: err, apply: func(ui *Model) {
			summary, _, _ := strings.Cut(plan.Summary(), "\nConfirm with")
			ui.ask("Apply this module change?", summary, func() tea.Cmd { return ui.applyModule(plan.Apply) })
		}}
	})
}

func (m *Model) applyModule(apply func(context.Context, cli.OpenStore) error) tea.Cmd {
	open := m.open
	return m.run("Updating modules", true, func(ctx context.Context) result {
		if err := apply(ctx, open); err != nil {
			if errors.Is(err, cli.ErrSkillCleanup) {
				return refreshed(
					ctx,
					"Modules updated · Some skills may still be active · Manual cleanup needed",
					cli.SyncReport{SkillCleanup: true},
				)
			}
			return result{err: err}
		}
		return refreshed(ctx, "Modules updated", cli.SyncReport{})
	})
}
