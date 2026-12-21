// Package tui presents Cairn's local services in an interactive terminal.
package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	library           = "Library"
	providers         = "Providers"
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
	discard func()
	apply   func(*Model)
	err     error
}
type task func(context.Context) result

const advanced = "Advanced"

// Model holds terminal navigation and selections for one session.
type Model struct {
	discoveryState
	artwork

	selection    syncOptions
	filters      map[string]service.DeliveryFilter
	savedFilters map[string]service.DeliveryFilter

	modules         moduleState
	automationState automationState
	defaults        defaultsState
	conflicts       []cli.MemoryConflict
	rules           cli.PreferenceReview
	pending         cli.PendingPreferences
	foundRules      []foundRule
	copies          cli.PortableRules
	switcher        switchState
	weather         hillWeather
	adoption        cli.Adoption
	overview        []string
	reviewHint      string
	expanded        bool
	noteProvider    string
	shareVault      cli.VaultPlan
	shareNote       models.Memory
	delivery        map[string]cli.MemoryDelivery
	moduleNotes     map[string]cli.ModuleMemory
	syncEnabled     bool
	localNotes      bool
	receivers       []string
	sharePos        int

	ctx                       context.Context
	open                      cli.OpenStore
	version                   string
	width, height             int
	page, back, status, query string
	pos, offset               int
	vault                     vaultState
	prefs                     config.Settings
	project, repo             string
	memories                  []models.Memory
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
	open := m.open
	return m.run("Refreshing memories", true, func(ctx context.Context) result {
		return openLibrary(ctx, open)
	})
}

func openLibrary(ctx context.Context, open cli.OpenStore) result {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return result{err: err}
	}
	if prefs.Portable.Providers == nil && !cli.ProviderSyncEnabled(prefs) {
		return firstChoice(ctx, prefs)
	}
	return synced(ctx, prefs, open)
}

func synced(ctx context.Context, prefs config.Settings, open cli.OpenStore) result {
	report, pending, err := cli.SyncOverview(ctx, prefs, open)
	if errors.Is(err, repository.ErrDatabaseUnavailable) {
		return refreshed(ctx, "Database offline · g Manage access · r Retry", report)
	}
	if err != nil {
		return result{err: err}
	}
	next := refreshed(ctx, refreshStatus(report), report)
	if next.err != nil {
		return next
	}
	return result{apply: func(ui *Model) {
		ui.pending = pending
		next.apply(ui)
	}}
}

func refreshStatus(report cli.SyncReport) string {
	if report.Coalesced {
		return report.Summary()
	}
	var parts []string
	if report.SkillCleanup {
		parts = append(parts, "Module skills may still be active · manual cleanup needed")
	}
	if report.ModuleErrors+report.ModuleReview > 0 {
		parts = append(
			parts,
			fmt.Sprintf("u Modules · %d unavailable · %d need review", report.ModuleErrors, report.ModuleReview),
		)
	}
	if report.VaultUnavailable {
		parts = append(parts, "Obsidian unavailable")
	}
	if n := len(report.Conflicts) - report.VaultConflicts; n > 0 {
		parts = append(parts, countLabel(n, "conflict"))
	}
	if n := report.VaultMissing + report.VaultPending; n > 0 {
		parts = append(parts, "Obsidian · "+countLabel(n, "change"))
	}
	if len(report.Conflicts) > 0 || report.VaultMissing+report.VaultPending > 0 {
		parts = append(parts, "x Review")
	}
	if report.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", report.Skipped))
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
		return "Ready · 0 new · Enter for notes"
	}
	return "Memories · " + strings.Join(parts, " · ")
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
	work := func() tea.Msg { defer cancel(); return finished{result: job(ctx), id: id} }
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
	prefs, err := config.ReadSettings("")
	if err != nil {
		return result{err: err}
	}
	sources, err := (cli.Workspace{}).Detect(ctx, prefs.Enabled())
	if err != nil {
		return result{err: err}
	}
	receivers, filters, enabled := cli.SyncSettings(prefs)
	last, offline := cli.DeliveryStatus(prefs)
	if !last.IsZero() {
		message += " · Last sync " + last.Local().Format("02 Jan 15:04")
	}
	if offline {
		message += " · Last startup used offline copy"
	}
	return result{apply: func(ui *Model) {
		ui.receivers, ui.savedFilters, ui.syncEnabled = receivers, filters, enabled
		ui.overview = overviewLines(sources, report)
		ui.reviewHint = ""
		ui.prefs = prefs
		ui.loadArtwork()
		ui.project, ui.repo = prefs.Machine.Project, prefs.Machine.Repository
		ui.goTo(home)
		ui.status = message
	}}
}

func (m *Model) goTo(page string) {
	m.page = page
	if page == home || page == choose {
		m.filters = nil
	}
	if page == home || page == providers {
		m.localNotes = false
		m.noteProvider = ""
	}
	if page == home || page == notes {
		m.vault = vaultState{}
		m.switcher = switchState{}
		m.defaults = defaultsState{}
		m.conflicts = nil
		m.rules = cli.PreferenceReview{}
		m.foundRules = nil
		m.copies = cli.PortableRules{}
		m.adoption = cli.Adoption{}
		m.items = nil
		m.diagnostics = ""
		m.groupPreview.Portable.Release()
		m.discoveryState = discoveryState{}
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
	m.selected = make(map[string]bool)
}

func (m *Model) finish(done finished) {
	if done.id != m.generation {
		if done.discard != nil {
			done.discard()
		}
		return
	}
	m.cancel = nil
	m.writing = false
	m.status = ""
	if done.err != nil {
		m.status = done.err.Error()
		return
	}
	if done.apply != nil {
		done.apply(m)
	}
}

// Update handles window events, asynchronous service results and keyboard input.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	defer m.checkPending(m.page, msg)
	switch v := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = v.Width, v.Height
		m.resize()
		return m, nil
	case weatherFrame:
		return m, m.advanceWeather(v)
	case finished:
		m.finish(v)
		return m, nil
	case tea.KeyPressMsg:
		key := v.String()
		if m.cancel != nil {
			return m, m.busyKey(key)
		}
		if key == keyQuit {
			return m, tea.Quit
		}
		if m.tooSmall() {
			return m, nil
		}
		if m.page != entry && m.page != edit {
			return m, m.keys(key)
		}
		if key == keyEsc {
			m.cancelInput()
			return m, nil
		}
		if m.page == entry && key == keyEnter {
			return m, m.submit(m.field.Value())
		}
		if m.page == edit && key == keySave {
			return m, m.submit(m.area.Value())
		}
	}
	if m.cancel != nil {
		return m, nil
	}
	var cmd tea.Cmd
	switch m.page {
	case entry:
		m.field, cmd = m.field.Update(msg)
	case edit:
		m.area, cmd = m.area.Update(msg)
	}
	return m, cmd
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
	m.page, m.prompt, m.detail, m.accept = confirm, title, detail, accept
	m.offset = 0
	m.status = ""
	return nil
}

func (m *Model) keys(key string) tea.Cmd {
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
		case filterPicker:
			m.page, m.pos, m.status = customise, m.selection.group, ""
			m.selection.keys, m.selection.labels = nil, nil
		case customise:
			m.page, m.pos, m.status = m.selection.page, m.selection.pos, ""
		case moduleRecipients:
			m.page, m.pos, m.status = cataloguePage, m.modules.pos, ""
		case pendingPage, cataloguePage:
			m.goTo(modulesPage)
		default:
			return m.escape()
		}
	case keyDown, "j":
		m.move(1)
	case keyUp, "k":
		m.move(-1)
	case "pgdown":
		m.move(m.height - 10)
	case "pgup":
		m.move(10 - m.height)
	case keyRight:
		if m.page == choose && m.source == firstRun {
			return nil
		}
		return m.enter()
	case keyEnter:
		return m.enter()
	case "y":
		if m.page == confirm {
			return m.accept()
		}
	case "?":
		m.showShortcuts()
	default:
		return m.shortcut(key)
	}
	return nil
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
	case modulesPage, cataloguePage, moduleRecipients, pendingPage:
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
	case destinations:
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
		return m.openModules()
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
		return m.input("Search memories", "", func(v string) tea.Cmd {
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
	case modulesPage, cataloguePage, moduleRecipients, pendingPage:
		return m.moduleKey(keyEnter)
	case importGroups:
		return m.importKey(keyEnter)
	case conflictPage, portablePreferences, personalDefaults, defaultAgents, recipients:
		return m.actionKey(keyEnter)
	case replaceRule:
		return m.reviewReplacement()
	case preferences:
		return m.preferenceKey(keyEnter)
	case switchAgent:
		return m.previewSwitch()
	case unavailable:
		return m.Init()
	case share, guidance:
		return m.shareDestination()
	case providerSync:
		return m.syncKey(keyEnter)
	case home, advanced:
		return m.openPage()
	case vaultPage:
		return m.vaultEnter()
	case settings:
		return m.setting()
	case providers:
		return m.openSource()
	case targets:
		return m.stage()
	case destinations:
		m.toggleProvider()
	case notes:
		return m.inspectNote()
	case library, scan, adopt, managed:
		m.inspectRow()
	case choose:
		if m.source == firstRun {
			return m.saveProviders()
		}
		m.toggleProvider()
	case review:
		return m.applyReview()
	case inspect:
		m.page = m.back
		m.offset = 0
	case confirm:
		m.status = "Press y to confirm or Esc to cancel"
	}
	return nil
}

func (m *Model) noteKey(key string) tea.Cmd {
	switch key {
	case "v":
		return m.suggestMemory()
	case "s":
		return m.chooseDestination()
	case "g":
		m.expanded = !m.expanded
		m.pos = 0
		m.status = ""
	case "a":
		if m.noteProvider != "" {
			m.status = "Open Memories from Overview to add a Cairn note"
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
	if key == "c" && m.page == choose && m.source == firstRun {
		return m.customiseSync(config.Providers()[m.pos])
	}
	if key == "p" && m.page == choose && m.source == firstRun {
		prefs := m.prefs
		value := strings.Join(m.choices, ",")
		if value == "" {
			value = config.NoProviders
		}
		if err := prefs.Change(config.ProvidersKey, value); err != nil {
			m.status = err.Error()
			return nil
		}
		return m.startSync(prefs, nil)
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

func (m *Model) cancelInput() {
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
	case unavailable:
		return tea.Quit
	case confirm:
		m.cancelPrompt()
	case choose:
		if m.source == firstRun {
			return tea.Quit
		}
		if m.back == setup {
			return m.reload()
		}
		m.goTo(settings)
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
			m.goTo(home)
		} else {
			m.pos, m.switcher.index = m.switcher.singlePos, m.switcher.singleIndex
			m.switcher.levels, m.status = nil, ""
		}
	case notes:
		if m.localNotes {
			m.localNotes = false
			return m.openModules()
		}
		m.goTo(home)
	case vaultPage:
		m.leaveVault()
	case scan, importGroups:
		m.returnToProviders()
	default:
		m.goTo(home)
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
	case home, notes, library, scan, settings, providers:
		m.show(shortcuts, helpText)
	}
}
