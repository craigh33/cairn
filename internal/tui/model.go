// Package tui presents Cairn's local services in an interactive terminal.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"charm.land/bubbles/v2/textarea"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"golang.org/x/term"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	keyLeft           = "left"
	keyRight          = "right"
	automationScreen  = "Backup & automation"
	home              = "Overview"
	notes             = "Memories"
	memoryActions     = "Memory actions"
	memoryDetails     = "Memory details"
	library           = "Library"
	providers         = "Import files"
	settings          = "Settings"
	scan              = "Scan results"
	targets           = "Stage for"
	inspect           = "Details"
	review            = "Review changes"
	setup             = "Customise"
	share             = "Share memory"
	guidance          = "Export as instructions"
	providerSync      = "Sync memories"
	edit              = "Edit memory"
	entry             = "Input"
	choose            = "Choose providers"
	confirm           = "Confirm"
	keyEnter          = "enter"
	keyEsc            = "esc"
	keyDown           = "down"
	keyUp             = "up"
	keyEnd            = "end"
	keyPgUp           = "pgup"
	keyPgDown         = "pgdown"
	keyQuit           = "ctrl+c"
	defaultWidth      = 80
	defaultHeight     = 24
	horizontalPadding = 4
	chromeHeight      = 9
	unavailable       = "Could not load settings"
	keySave           = "ctrl+s"
	keySpace          = "space"
	narrow            = 72
	minWidth          = 36
	minHeight         = 13
)

// Launch starts an interactive session only when both ends are terminals.
func Launch(ctx context.Context, version string, open cli.OpenStore) int {
	if !term.IsTerminal(int(os.Stdin.Fd())) || !term.IsTerminal(int(os.Stdout.Fd())) || os.Getenv("TERM") == "dumb" {
		return cli.Run(nil, version, os.Stdout, os.Stderr)
	}
	m := New(ctx, version, open)
	_, err := tea.NewProgram(m, tea.WithContext(ctx)).Run()
	m.plan.Release()
	m.groupPreview.Portable.Release()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "cairn: terminal session ended unexpectedly")
		return 1
	}
	return 0
}

type result struct {
	next        tea.Cmd
	issues      []syncIssue
	modules     []cli.ModuleInfo
	moduleError error
	discard     func()
	apply       func(*Model)
	err         error
}
type task func(context.Context) result

const advanced = "Settings & tools"

type memoryList struct {
	noteResults  *memoryResults
	currentNote  models.Memory
	outside      models.Memory
	reader       memoryReader
	revisions    cli.MemoryHistory
	archive      bool
	expanded     bool
	noteProvider string
	delivery     map[string]cli.MemoryDelivery
	moduleNotes  map[string]cli.ModuleMemory
	searchSkills []cli.ModuleSkill
	noteModule   string
	memories     []models.Memory
}

// Model holds terminal navigation and selections for one session.
type Model struct {
	memoryList
	discoveryState
	appearance

	selection    syncOptions
	filters      map[string]service.DeliveryFilter
	savedFilters map[string]service.DeliveryFilter

	history                     []location
	compactNotes                bool
	revisionIndex               int
	confirmPos                  int
	askFrom                     string
	agents                      agentState
	health                      healthState
	team                        teamState
	discussions                 threadState
	moduleProblem               string
	claudeSkipped               bool
	modules                     moduleState
	automationState             automationState
	defaults                    defaultsState
	conflicts                   []cli.MemoryConflict
	rules                       cli.PreferenceReview
	pending                     cli.PendingPreferences
	foundRules                  []foundRule
	copies                      cli.PortableRules
	switcher                    switchState
	repair                      cli.ProjectSetup
	handoff                     cli.BranchHandoff
	draft                       cli.HandoffDraft
	handoffReminder             bool
	binding                     cli.ProjectBinding
	weather                     hillWeather
	issues                      []syncIssue
	statusReview                *statusReview
	adoption                    cli.Adoption
	overview                    []string
	reviewHint                  string
	shareVault                  cli.VaultPlan
	shareNote                   models.Memory
	expiryNote                  models.Memory
	syncEnabled                 bool
	actionGroup, actionExternal bool
	actionOwned                 bool
	receivers                   []string
	sharePos                    int

	ctx                       context.Context
	open                      cli.OpenStore
	version                   string
	width, height             int
	page, back, status, query string
	pos, offset               int
	vault                     vaultState
	prefs                     config.Settings
	project, repo             string
	items                     []models.Artifact
	selected                  map[string]bool
	workspace                 cli.Workspace
	plan                      cli.Review
	diagnostics               string
	prompt, detail            string
	field                     textinput.Model
	area                      textarea.Model
	submit                    func(string) tea.Cmd
	accept                    func() tea.Cmd
	toggleDuplicates          func() tea.Cmd
	choices                   []string
	importTopics, topicsSet   bool
	source                    string
	generation                int
	cancel                    context.CancelFunc
	writing                   bool
	privateSetup              func() tea.Cmd
	cancelPrompt              func()
	fileCount                 int
}

// New constructs a terminal application without opening storage.
func New(ctx context.Context, version string, open cli.OpenStore) *Model {
	open = cli.GuardDelivery(open)
	return &Model{
		ctx:     ctx,
		open:    open,
		version: version,
		width:   defaultWidth,
		height:  defaultHeight,
		page:    unavailable,
		field:   textinput.New(),
		area:    textarea.New(),
	}
}

// Init prepares defaults and refreshes private memories on every launch.
func (m *Model) Init() tea.Cmd {
	m.pending = cli.PendingPreferences{}
	open, opening := m.open, m.page == unavailable
	return m.run("Refreshing memories", true, func(ctx context.Context) result {
		return openLibrary(ctx, open, opening)
	})
}

func openLibrary(ctx context.Context, open cli.OpenStore, opening bool) result {
	prefs, err := config.ReadSettings("")
	if err != nil {
		// The opening screen already has a dedicated settings remedy and Enter to retry.
		if opening {
			return result{err: err}
		}
		return result{err: err, issues: []syncIssue{
			{
				summary: failedPrefix + clean(err.Error()),
				remedy:  "Check settings.toml and your local profile.toml for incomplete edits. Then press r on Overview to retry.",
			},
		}}
	}
	if prefs.Portable.Providers == nil && !cli.ProviderSyncEnabled(prefs) {
		return firstChoice(ctx, prefs)
	}
	report, menu, err := cli.SyncOverview(ctx, prefs, open, true)
	return syncResult(ctx, report, menu, err)
}

func synced(ctx context.Context, prefs config.Settings, open cli.OpenStore) result {
	report, menu, err := cli.LocalOverview(ctx, prefs, open, true)
	return syncResult(ctx, report, menu, err)
}

func syncResult(ctx context.Context, report cli.SyncReport, menu cli.Overview, err error) result {
	offline := errors.Is(err, repository.ErrDatabaseUnavailable)
	if err == nil || offline {
		err = menu.Detect(ctx)
	}
	if err != nil {
		// A later step can fail after the refresh has already processed sources.
		failure := syncIssue{
			summary: failedPrefix + clean(err.Error()),
			remedy:  "Check your library settings and .cairn/cairn.json for incomplete edits, then press r on Overview or the opening screen to retry.",
		}
		return result{err: err, issues: append([]syncIssue{failure}, refreshIssues(report)...)}
	}
	return syncView(ctx, report, menu, offline)
}

func syncView(ctx context.Context, report cli.SyncReport, menu cli.Overview, offline bool) result {
	issues := refreshIssues(report)
	message := refreshStatus(report, issues)
	if offline {
		message = "Failed · Database offline"
		issues = append(
			issues,
			syncIssue{
				summary: message,
				remedy:  "Check Storage in Settings, then press r on Overview. Press g to manage access while offline.",
			},
		)
	}
	next := showOverview(ctx, message, report, menu)
	return result{modules: menu.Modules, moduleError: menu.ModuleError, apply: func(ui *Model) {
		ui.pending = menu.Pending
		next.apply(ui)
		if offline {
			ui.failedRefresh(issues)
		} else if !report.Coalesced {
			ui.issues = issues
		}
	}}
}

func refreshStatus(report cli.SyncReport, issues []syncIssue) string {
	if report.Coalesced {
		return "Pending · " + report.Summary()
	}
	var parts []string
	if len(issues) > 0 {
		parts = append(parts, issues[0].summary)
	}
	if report.New > 0 {
		parts = append(parts, fmt.Sprintf("%d new", report.New))
	}
	if report.Updated > 0 {
		parts = append(parts, fmt.Sprintf("%d updated", report.Updated))
	}
	if report.Unchanged > 0 {
		parts = append(parts, fmt.Sprintf("%d unchanged", report.Unchanged))
	}
	if len(parts) == 0 {
		return "Ready · 0 new"
	}
	return strings.Join(parts, " · ")
}

type finished struct {
	result

	id int
}

func (m *Model) run(label string, write bool, job task) tea.Cmd {
	ctx, cancel := context.WithCancel(m.ctx)
	m.cancel = cancel
	m.writing = write
	m.generation++
	id := m.generation
	m.weather = hillWeather{action: label}
	open := m.open
	work := func() tea.Msg {
		defer cancel()
		done := finished{result: job(ctx), id: id}
		if write && done.err == nil && done.modules == nil && done.moduleError == nil {
			if prefs, err := config.ReadSettings(
				"",
			); err == nil &&
				(prefs.Portable.Providers != nil || cli.ProviderSyncEnabled(prefs)) {
				done.modules, done.moduleError = cli.Modules(ctx, prefs, open)
			}
		}
		return done
	}
	return tea.Batch(work, weatherTick(id, weatherDelay))
}

func (m *Model) reload() tea.Cmd {
	return m.run(
		"Reading settings",
		false,
		func(ctx context.Context) result { return refreshed(ctx, "", cli.SyncReport{}) },
	)
}

func refreshed(ctx context.Context, message string, report cli.SyncReport) result {
	var menu cli.Overview
	if err := menu.Detect(ctx); err != nil {
		return result{err: err}
	}
	return showOverview(ctx, message, report, menu)
}

func showOverview(ctx context.Context, message string, report cli.SyncReport, menu cli.Overview) result {
	prefs, sources := menu.Settings, menu.Sources
	receivers, filters, enabled := cli.SyncSettings(prefs)
	last, offline := cli.DeliveryStatus(prefs)
	if !last.IsZero() {
		message += " · Last sync " + last.Local().Format("02 Jan 15:04")
	}
	if offline {
		message += " · Last startup used offline copy"
	}
	// Outside a checkout, the portable library works without project access.
	project, projectErr := cli.InspectProject(ctx)
	scope, repo := prefs.Machine.Project, prefs.Machine.Repository
	if projectErr == nil && project.BoundRepository != "" {
		scope, repo = project.Project, project.BoundRepository
	}
	reminder := projectErr == nil && project.Access && cli.HandoffReminder(ctx, prefs)
	return result{apply: func(ui *Model) {
		ui.handoffReminder = reminder
		ui.repair = cli.ProjectSetup{}
		if projectErr == nil {
			ui.repair = project
		}
		ui.receivers, ui.savedFilters, ui.syncEnabled = receivers, filters, enabled
		ui.overview = overviewLines(sources, report)
		ui.reviewHint = ""
		if ui.project != scope || ui.repo != repo ||
			ui.prefs.Config.Root != prefs.Config.Root {
			ui.claudeSkipped = false
		}
		if ui.prefs.Config != prefs.Config {
			ui.issues = nil
		}
		ui.prefs = prefs
		ui.loadArtwork()
		ui.project, ui.repo = scope, repo
		ui.goTo(home)
		ui.status = message
	}}
}

func (m *Model) goTo(page string) {
	m.rememberPage(page)
	m.page = page
	// Keep first-run filters with their recipients when reopening Review sharing.
	if page == home || page == welcome {
		m.filters = nil
	}
	if page == home || page == providers {
		m.memoryList = memoryList{}
	}
	if page == home || page == notes {
		m.revisions = cli.MemoryHistory{}
		m.vault = vaultState{}
		m.switcher = switchState{}
		m.defaults = defaultsState{}
		m.team = teamState{}
		m.handoff, m.draft = cli.BranchHandoff{}, cli.HandoffDraft{}
		m.conflicts = nil
		m.rules = cli.PreferenceReview{}
		m.foundRules = nil
		m.copies = cli.PortableRules{}
		m.adoption = cli.Adoption{}
		m.items = nil
		m.diagnostics = ""
		m.groupPreview.Portable.Release()
		if page == home {
			m.discoveryState = discoveryState{}
			m.agents = agentState{}
			m.health = healthState{}
			m.discussions = threadState{}
		}
	}
	m.cancelPrompt = nil
	m.privateSetup = nil
	m.accept = nil
	m.toggleDuplicates = nil
	m.submit = nil
	m.plan.Release()
	m.plan = cli.Review{}
	m.detail = ""
	m.pos = 0
	m.offset = 0
	m.status = ""
	m.query = ""
	m.outside = models.Memory{}
	m.selected = make(map[string]bool)
}

func (m *Model) failedRefresh(issues []syncIssue) {
	// A failed retry cannot confirm publication of a previously committed change.
	m.issues = slices.DeleteFunc(m.issues, func(issue syncIssue) bool { return len(issue.savedIDs) == 0 })
	m.issues = append(m.issues, issues...)
	m.pos = 0
}

func (m *Model) finish(done finished) tea.Cmd {
	if done.id != m.generation {
		if done.discard != nil {
			done.discard()
		}
		return nil
	}
	m.cancel = nil
	m.writing = false
	m.status = ""
	if done.err != nil {
		m.status = failedPrefix + done.err.Error()
		if done.issues != nil || m.page == unavailable {
			m.failedRefresh(done.issues)
		}
		return nil
	}
	if done.apply != nil {
		done.apply(m)
	}
	if done.moduleError != nil {
		m.modules.items = nil
		m.moduleProblem = done.moduleError.Error()
	} else if done.modules != nil {
		m.modules.items = done.modules
		m.moduleProblem = ""
		for _, item := range done.modules {
			if item.Key == m.modules.current.Key {
				m.modules.current = item
			}
		}
	}
	return done.next
}

// Update handles window events, asynchronous service results and keyboard input.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer m.checkPending(m.page, msg)
	switch v := msg.(type) {
	case tea.ColorProfileMsg, tea.BackgroundColorMsg:
		return m, m.updateColours(v)
	case tea.WindowSizeMsg:
		m.resizeWindow(v.Width, v.Height)
		return m, nil
	case weatherFrame:
		return m, m.advanceWeather(v)
	case finished:
		return m, m.finish(v)
	case tea.KeyPressMsg:
		return m, m.pressKey(v)
	}
	return m, m.updateInput(msg)
}

func (m *Model) pressKey(v tea.KeyPressMsg) tea.Cmd {
	key := v.String()
	if m.cancel != nil {
		return m.busyKey(key)
	}
	if key == keyQuit {
		return tea.Quit
	}
	if m.tooSmall() {
		return nil
	}
	if m.statusReview != nil || key == "f2" {
		return m.reviewStatusKey(key)
	}
	if m.page == unavailable && key == "r" {
		return m.Init()
	}
	if m.page != entry && m.page != edit {
		return m.keys(key)
	}
	if key == keyEsc {
		return m.escapeInput()
	}
	if m.page == entry && key == keyEnter {
		return m.submit(m.field.Value())
	}
	if m.page == edit && key == keySave {
		return m.submit(m.area.Value())
	}
	return m.updateInput(v)
}

func (m *Model) updateInput(msg tea.Msg) tea.Cmd {
	if m.cancel != nil || m.statusReview != nil {
		return nil
	}
	var cmd tea.Cmd
	switch m.page {
	case inspect:
		m.pasteThread(msg)
	case entry:
		m.field, cmd = m.field.Update(msg)
	case edit:
		m.area, cmd = m.area.Update(msg)
	}
	return cmd
}

func (m *Model) busyKey(key string) tea.Cmd {
	if key != keyEsc && key != keyQuit {
		return nil
	}
	if m.writing {
		m.weather.visible = true
		m.weather.finishing = true
		return nil
	}
	m.cancel()
	m.cancel = nil
	m.generation++
	m.status = "Cancelled"
	if key == keyQuit {
		return tea.Quit
	}
	return nil
}

func (m *Model) resize() {
	m.styleInputs()
	m.field.SetWidth(max(1, m.width-10))
	m.area.SetWidth(max(1, m.contentWidth()-2))
	m.area.SetHeight(max(1, m.height-10))
}

func (m *Model) input(label, value string, submit func(string) tea.Cmd) tea.Cmd {
	m.back, m.page, m.prompt, m.submit = m.page, entry, label, submit
	m.field = textinput.New()
	m.field.Prompt = "› "
	m.field.SetValue(value)
	m.field.CursorEnd()
	m.status = ""
	m.resize()
	return m.field.Focus()
}

func (m *Model) ask(title, detail string, accept func() tea.Cmd) tea.Cmd {
	page, prompt, previousDetail, offset := m.page, m.prompt, m.detail, m.offset
	m.cancelPrompt = func() {
		m.page, m.prompt, m.detail, m.offset = page, prompt, previousDetail, offset
		m.status = ""
		m.accept = nil
		m.toggleDuplicates = nil
		m.cancelPrompt = nil
		m.privateSetup = nil
	}
	m.askFrom, m.confirmPos = page, 0
	m.page, m.prompt, m.detail, m.accept = confirm, title, detail, accept
	m.offset = 0
	m.status = ""
	return nil
}

func (m *Model) keys(key string) tea.Cmd {
	if m.page == confirm && (key == keyLeft || key == keyRight || key == keyEnter || key == "y") {
		return m.confirmKey(key)
	}
	if m.page == automationScreen && key != "q" {
		_, cmd := m.automation(key)
		return cmd
	}
	if m.page == groupPreview && key != "q" {
		return m.groupPreviewKey(key)
	}
	switch key {
	case "q":
		return tea.Quit
	case keyEsc, keyLeft:
		switch m.page {
		case threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat:
			m.leaveThread()
			return nil
		case memoryActions:
			detail, offset := m.detail, m.offset
			m.returnPage()
			m.show(memoryDetails, detail)
			m.offset = offset
			return nil
		}
		return m.escape()
	case keyDown, "j":
		m.move(1)
	case keyUp, "k":
		m.move(-1)
	case keyPgDown:
		m.move(max(1, m.rowsPerPage()-1))
	case keyPgUp:
		m.move(-max(1, m.rowsPerPage()-1))
	case "home", keyEnd:
		m.jump(key == keyEnd)
	case keyRight:
		if m.page == welcome || m.page == choose && m.source == firstRun {
			return nil
		}
		return m.enter()
	case keyEnter:
		return m.enter()
	case "?":
		m.showShortcuts()
	default:
		return m.shortcut(key)
	}
	return nil
}

func (m *Model) jump(end bool) {
	switch m.page {
	case notes:
		m.pos = 0
		if end {
			m.pos = max(0, len(m.rows())-1)
		}
	case inspect:
		m.offset = 0
		if end {
			m.offset = m.maxOffset()
		}
	}
}

func (m *Model) move(delta int) {
	if m.page == inspect || m.page == review || m.page == confirm || m.page == groupPreview {
		m.offset = min(max(0, m.offset+delta), m.maxOffset())
		return
	}
	m.pos = max(0, min(m.pos+delta, len(m.rows())-1))
	switch m.page {
	case switchAgent, importGroups, providers, preferences, recipients, defaultAgents:
		m.status = ""
	}
}

func (m *Model) show(title, body string) {
	m.back, m.page, m.prompt, m.detail = m.page, inspect, title, body
	m.offset = 0
}

func (m *Model) shortcut(key string) tea.Cmd {
	if key == "p" && m.page == confirm && m.privateSetup != nil {
		return m.privateSetup()
	}
	if key == "d" && m.page == confirm && m.toggleDuplicates != nil {
		return m.toggleDuplicates()
	}
	switch m.page {
	case customise, filterPicker:
		return m.filterKey(key)
	case modulesPage,
		cataloguePage, pinnedSourcesPage,
		moduleRecipients,
		pendingPage, excludedPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		moduleOptions:
		return m.moduleKey(key)
	case importGroups:
		return m.importKey(key)
	case scan:
		if key == "b" || (key == "r" && len(m.groups) > 0) {
			return m.queueSelection(key == "r")
		}
	case providers:
		return m.providerKey(key)
	case managed:
		return m.managedKey(key)
	case share:
		return m.shareKey(key)
	case providerSync:
		return m.syncKey(key)
	case agentsPage, agentPage:
		if key == "r" {
			return m.openAgents()
		}
	case destinations, teamItems:
		return m.pickKey(key)
	case adopt:
		return m.adoptionKey(key)
	}
	if key == "i" && (m.page == home || m.page == notes) {
		return m.detect()
	}
	if key == "s" && m.privateScan() {
		return m.scanNotes(m.workspace, m.sourceNote)
	}
	if key == "f" && m.page == scan {
		return m.reviewedFile()
	}
	return m.actionKey(key)
}

func (m *Model) actionKey(key string) tea.Cmd {
	switch m.page {
	case welcome:
		switch key {
		case "p":
			return m.reviewPrivate()
		case "g":
			return m.chooseSharing()
		}
		return nil
	case threadsPage, threadMessages:
		return m.threadKey(key)
	case conflictPage:
		return m.conflictKey(key)
	case portablePreferences:
		return m.copyKey(key)
	case personalDefaults:
		return m.defaultKey(key)
	case defaultAgents, recipients:
		return m.recipientKey(key)
	case preferences:
		if key == "p" {
			return m.openDefaults()
		}
		return m.preferenceKey(key)
	case switchAgent:
		return m.switchKey(key)
	case notes:
		if key != "/" {
			return m.noteKey(key)
		}
	case scan, library:
		if key == keySpace || key == " " {
			m.toggleItem()
		}
		if key == "r" {
			return m.transfer()
		}
	case choose:
		return m.pickKey(key)
	case vaultPage:
		return m.vaultKey(key)
	case settings:
		return m.settingsKey(key)
	case review:
		if key == "d" && m.plan.HasDuplicates() {
			w := m.workspace
			w.KeepDuplicates = !m.plan.KeepDuplicates
			return m.prepare(w, "", scan)
		}
		if key == "a" {
			return m.applyReview()
		}
	case home, advanced:
		return m.homeKey(key)
	}
	if key == "/" && (m.page == notes || m.page == library || m.page == scan) {
		return m.filterItems()
	}
	return nil
}

func (m *Model) filterItems() tea.Cmd {
	label := "Filter by text, kind or provider"
	if m.page == scan {
		label = "Filter by file, action, scope or provider"
	}
	return m.input(label, m.query, func(v string) tea.Cmd {
		m.page = m.back
		m.query = strings.TrimSpace(v)
		if m.page == notes {
			m.outside = models.Memory{}
		}
		m.pos = 0
		return nil
	})
}

func (m *Model) homeKey(key string) tea.Cmd {
	switch key {
	case "a":
		return m.discoverConfig()
	case "m":
		return m.managedFiles()
	case "r":
		return m.Init()
	case "u":
		m.openModule(m.localModule())
	case "b":
		m.goTo(automationScreen)
	case "c":
		return m.setupRoot()
	case "x":
		return m.openConflicts()
	case "v":
		return m.openPreferences()
	case "w":
		return m.chooseAgent()
	case "g":
		return m.openSync()
	case "/":
		return m.input("Search all sources", "", func(v string) tea.Cmd {
			m.page = home
			return m.searchNotes(strings.TrimSpace(v))
		})
	case "p":
		return m.scope()
	case "s":
		m.goTo(settings)
	}
	return nil
}

func (m *Model) enter() tea.Cmd {
	switch m.page {
	case customise, filterPicker:
		return m.filterKey(keyEnter)
	case welcome, home, advanced, memoryActions, agentsPage, agentPage, agentItems, modulesPage,
		threadsPage, threadMessages, threadActions, threadImportPage, threadContinue, threadAgent, threadFormat,
		memoryHistory, revisionOptions,
		healthPage, healthItems, healthReview,
		teamPage, teamItems, teamReview,
		expiryPage,
		comparePage,
		comparePick,
		compareItems,
		cataloguePage, pinnedSourcesPage,
		moduleRecipients,
		pendingPage, excludedPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		projectConnections,
		projectRecognition,
		handoffPage, handoffDraft,
		moduleOptions:
		return m.openPage()
	case importGroups:
		return m.importKey(keyEnter)
	case conflictPage, preferences, portablePreferences, personalDefaults, defaultAgents, recipients:
		return m.actionKey(keyEnter)
	case replaceRule:
		return m.reviewReplacement()
	case switchAgent:
		return m.previewSwitch()
	case unavailable:
		if len(m.issues) > 0 {
			return m.issueRow().open()
		}
		return m.Init()
	case share, guidance:
		return m.shareDestination()
	case providerSync:
		return m.syncKey(keyEnter)
	case vaultPage:
		return m.vaultEnter()
	case settings:
		return m.setting()
	case providers:
		return m.openSource()
	case targets:
		return m.stage()
	case destinations:
		return m.pickKey(keySave)
	case notes:
		return m.inspectNote()
	case scan:
		return m.scanEnter()
	case library, adopt, managed:
		m.inspectRow()
	case choose:
		return m.saveProviders()
	case review:
		return m.applyReview()
	case inspect:
		return m.enterDetails()
	}
	return nil
}

func (m *Model) enterDetails() tea.Cmd {
	m.page = m.back
	switch {
	case m.page == threadMessages && m.prompt == turnDetails:
		m.openThreadActions(m.offset)
	case m.page == notes && m.prompt == memoryDetails:
		m.rememberPage(memoryActions)
		m.page, m.pos = memoryActions, 0
	default:
		m.offset = 0
		if m.page == compareItems && m.prompt == compareDetail {
			return m.reviewDifference()
		}
	}
	return nil
}

func (m *Model) noteKey(key string) tea.Cmd {
	switch key {
	case "t":
		m.compactNotes = !m.compactNotes
		return nil
	case "c":
		return m.clearMemoryFilter()
	case "g":
		m.toggleGroups()
		return nil
	}
	if m.archive {
		return nil
	}
	switch key {
	case "v":
		return m.suggestMemory()
	case "s":
		return m.chooseDestination()
	case "a":
		if m.noteProvider != "" || m.noteModule != "" && m.noteModule != cli.LocalModule {
			m.status = "Open Local → Memories to add a memory"
			return nil
		}
		return m.editor(false)
	case "e":
		return m.editor(true)
	case "d":
		return m.removeNote()
	}
	return nil
}

func (m *Model) pickKey(key string) tea.Cmd {
	if m.page == teamItems {
		if (key == keySpace || key == " ") && len(m.team.folders) == 0 && m.pos < len(m.team.items) {
			return m.openPage()
		}
		return nil
	}
	if key == "c" && m.page == choose && m.source == firstRun && m.pos < len(config.Providers()) {
		return m.customiseSync(config.Providers()[m.pos])
	}
	if key == "p" && m.page == choose && m.source == firstRun {
		return m.reviewPrivate()
	}
	if key == keySpace || key == " " {
		m.toggleProvider()
	}
	if key == keySave {
		if m.page == destinations {
			return m.previewConfig(m.items[m.sharePos], m.choices, nil)
		}
		return m.saveProviders()
	}
	return nil
}

func (m *Model) tooSmall() bool { return m.width < minWidth || m.height < minHeight }

func (m *Model) escapeInput() tea.Cmd {
	if m.page == edit && m.back == notes && m.area.Value() != m.currentNote.Content {
		return m.ask(discardDraft, "Your changes are unsaved.", func() tea.Cmd {
			m.cancelPrompt()
			m.cancelInput()
			return nil
		})
	}
	m.cancelInput()
	return nil
}

func (m *Model) cancelInput() {
	if m.back == threadContinue || m.page == edit && m.back == notes {
		m.area = textarea.New()
		m.submit = nil
	}
	m.page = m.back
	if m.page == guidance {
		m.back = share
	}
	if m.page == targets {
		m.back = library
	}
	m.status = ""
}

func (m *Model) escape() tea.Cmd {
	switch m.page {
	case filterPicker, customise:
		return m.filterKey(keyEsc)
	case welcome, unavailable:
		return tea.Quit
	case confirm:
		m.cancelPrompt()
	case choose:
		if m.source == firstRun {
			m.page, m.pos, m.status = welcome, 2, ""
			return nil
		}
		if m.back == setup {
			return m.reload()
		}
		m.returnPage()
	case personalDefaults:
		return m.leaveDefaults()
	case defaultAgents:
		m.page, m.pos, m.status = personalDefaults, m.sharePos, ""
	case recipients, replaceRule, portablePreferences:
		m.page, m.pos, m.status = preferences, m.sharePos, ""
	case destinations:
		m.page, m.pos, m.status = managed, m.sharePos, ""
	case share:
		m.page, m.pos, m.status = notes, m.sharePos, ""
	case guidance:
		m.page, m.pos, m.status = share, 0, ""
	case inspect, review, targets:
		if m.page == review {
			m.plan.Release()
		}
		if m.page == targets {
			m.pos = 0
		}
		m.page, m.offset, m.status = m.back, 0, ""
	case switchAgent:
		if m.switcher.levels == nil {
			m.switcher = switchState{}
			m.returnPage()
		} else {
			m.pos, m.switcher.index = m.switcher.singlePos, m.switcher.singleIndex
			m.switcher.levels, m.status = nil, ""
		}
	case notes:
		return m.leaveMemories()
	case providerSync, comparePage:
		m.filters = nil
		m.returnPage()
		if m.page == agentPage || m.page == agentsPage {
			return m.openAgents()
		}
	case vaultPage:
		m.leaveVault()
	case scan, importGroups:
		m.returnToProviders()
	default:
		m.returnPage()
	}
	return nil
}

func (m *Model) settingsKey(key string) tea.Cmd {
	switch key {
	case "o":
		return m.openVault()
	case "p":
		return m.openDefaults()
	case "r":
		return m.changeSetting(m.prefs.Fields()[m.pos].Key, "")
	}
	return nil
}

func (m *Model) showShortcuts() {
	switch m.page {
	case threadImportPage:
		m.show(shortcuts, "Choose a source and review only the messages you want to save.\n\n"+
			"Turns accepts numbers or ranges like 1,3-5. Leave it empty for all.\n"+
			"Redact accepts a turn or character range like 2 or 3:7-13. Separate several with commas.\n"+
			"Esc leaves the draft without saving.")
	case threadContinue, threadAgent, threadFormat:
		m.show(
			shortcuts,
			"Choose the agent and format, then enter your question. Review the exact selection before copying to the clipboard. Paste into a fresh session yourself.\n\n"+
				"Paste only the visible reply. Review the answer and any question before saving. Esc discards the draft when you leave this screen.\n\n"+
				"If your terminal blocks clipboard access, use Terminal commands.",
		)
	case threadsPage, threadMessages, threadActions:
		m.show(shortcuts, "Discussions stay private to this project.\n\n"+
			"/ searches titles and messages in the list or filters the current discussion.\n"+
			"Enter reads a message. Press Enter again for actions.\n"+
			"Space selects messages. Enter opens actions for the selection.\n"+
			"Continue with an agent prepares a copy and lets you save the reply.\n"+
			"Esc returns to the previous screen.")
	case handoffPage, handoffDraft:
		m.show(shortcuts, "Only Next step is required.\n\n"+
			"Enter edits a field or finishes it. Review and save shows the branch, commit and draft.\n"+
			"Esc leaves the saved handoff intact. Use Refresh branch after switching branches.")
	case comparePage, comparePick, compareItems:
		m.show(shortcuts, "Compare shows memories available to the first agent and its verified skills. "+
			"Reverse direction to check the other agent. Shared means available to both. "+
			"Open an item to see which revision each startup hook received. "+
			"Cairn cannot tell whether the model used it. Refresh rechecks local evidence without changing access.")
	case projectConnections:
		m.show(shortcuts, "Enter opens a review. Esc leaves access unchanged. "+
			"Disconnect affects all agents in this checkout. Check hook trust inside the agent.")
	case switchAgent:
		if m.switcher.levels != nil {
			m.show(shortcuts, setupHelp)
		} else {
			m.show(shortcuts, switchHelp)
		}
	case preferences:
		m.show(shortcuts, preferenceHelp)
	case personalDefaults:
		m.show(shortcuts, defaultHelp)
	case notes:
		m.show(shortcuts, m.memoryFooter()+"\n\n"+
			"/ filters the list. Press c to clear the filter.\n"+
			"g groups or expands sources with identical text and scope.\n"+
			"t switches between one and two lines per result for this session.\n"+
			"PgUp and PgDn move a page. Home and End jump to the first or last row.\n"+
			"Enter reads a memory. Press Enter again for actions.")
	case home,
		advanced,
		library,
		scan,
		settings,
		providers,
		agentsPage,
		agentPage,
		agentItems,
		modulesPage,
		moduleUpdates,
		moduleSharing,
		moduleSkills,
		moduleRules,
		moduleOptions,
		providerSync,
		cataloguePage, pinnedSourcesPage,
		moduleRecipients,
		pendingPage, excludedPage:
		m.show(shortcuts, m.footer()+"\n\n"+helpText)
	}
}
