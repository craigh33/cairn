package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const providerFile = "memory-sync.json"

// LocalModule identifies the writable library, independent of agent connections.
const LocalModule = "local"

// Authorizations and approved revisions belong to this machine, never the library.
type providerAccess struct {
	Local              bool                              `json:"local,omitempty"`
	Storage            string                            `json:"storage"`
	Providers          []string                          `json:"providers"`
	Generation         string                            `json:"generation"`
	ReceiptGenerations map[string]string                 `json:"receipt_generations,omitempty"`
	Notes              map[string]string                 `json:"notes"`
	Store              string                            `json:"store,omitempty"`
	File               string                            `json:"file,omitempty"`
	Epoch              string                            `json:"epoch,omitempty"`
	SyncedAt           time.Time                         `json:"synced_at,omitzero"`
	Records            map[string]ModuleMemory           `json:"records,omitempty"`
	Filters            map[string]service.DeliveryFilter `json:"filters,omitempty"`
	ModulesChecked     bool                              `json:"module_reviews_checked,omitempty"`
	SeparateSkills     bool                              `json:"separate_skills,omitempty"`
	Skills             map[string]bool                   `json:"command_skills,omitempty"`
	CommandBundles     map[string]string                 `json:"command_bundles,omitempty"`
	Limits             map[string]StartupLimit           `json:"startup_limits,omitempty"`
}

func syncStorage(prefs config.Settings) (string, error) {
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return "", err
	}
	root, err := filesystem.DirectoryID(prefs.Config.Root)
	if err != nil {
		return "", err
	}
	return models.StableID("sync", models.Scope{}, storage+"\x00"+root), nil
}

func readAccess(prefs config.Settings) (providerAccess, []byte, error) {
	access, data, err := savedAccess(prefs)
	if err != nil || data == nil {
		return providerAccess{}, nil, err
	}
	current, err := access.currentAccess(prefs)
	return current, data, err
}

func (a *providerAccess) currentAccess(prefs config.Settings) (providerAccess, error) {
	if a.Generation == "" {
		return providerAccess{}, nil
	}
	key, err := syncStorage(prefs)
	if err != nil || key != a.Storage {
		return providerAccess{}, err
	}
	if a.File != "" && prefs.Config.Driver == config.SQLite {
		file, _ := filesystem.FileID(prefs.Config.Database)
		if file != a.File {
			return providerAccess{}, nil
		}
	}
	return *a, nil
}

// Unverified settings may only be inspected or revoked, never used to grant access.
func savedAccess(prefs config.Settings) (providerAccess, []byte, error) {
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(providerFile)
	if err != nil || !found {
		return providerAccess{}, nil, err
	}
	var access providerAccess
	if json.Unmarshal(data, &access) != nil {
		return providerAccess{}, nil, errors.New("cannot read local memory sync settings")
	}
	if uuid.Validate(access.Generation) != nil {
		return providerAccess{}, nil, errors.New("invalid local memory approval")
	}
	for _, generation := range access.ReceiptGenerations {
		if uuid.Validate(generation) != nil {
			return providerAccess{}, nil, errors.New("invalid delivery receipt generation")
		}
	}
	for tool, f := range access.Filters {
		if f.Validate() != nil {
			return providerAccess{}, nil, errors.New("invalid local memory filter")
		}
		if !access.SeparateSkills {
			f.Skills = f.LegacySkills()
			access.Filters[tool] = f
		}
	}
	return access, data, nil
}

// SyncProviders lists locally authorized destinations. A restored library has none.
func SyncProviders(prefs config.Settings) []string {
	providers, _, _ := SyncSettings(prefs)
	return providers
}

// SyncSettings reads the active recipients and saved selections together.
func SyncSettings(prefs config.Settings) ([]string, map[string]service.DeliveryFilter, bool) {
	access, _, _ := readAccess(prefs)
	if access.Filters == nil {
		access.Filters = make(map[string]service.DeliveryFilter)
	}
	return access.Providers, access.Filters, access.Local || len(access.Providers) > 0
}

// ProviderSyncEnabled reports whether automatic publication was approved locally.
func ProviderSyncEnabled(prefs config.Settings) bool {
	_, _, enabled := SyncSettings(prefs)
	return enabled
}

func userHook(tool string) (string, error) {
	name, err := ProviderHookPath(tool)
	if err != nil {
		return "", err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	env := map[string]string{claudeTool: "CLAUDE_CONFIG_DIR", codexTool: "CODEX_HOME", kiroTool: "KIRO_HOME"}[tool]
	if dir := os.Getenv(env); dir != "" {
		base, _, _ := strings.Cut(name, "/")
		if filepath.Clean(dir) != filepath.Join(home, base) {
			return "", fmt.Errorf("%s uses a custom profile, leave it unchecked and review %s", tool, env)
		}
	}
	return name, nil
}

func hookInstalled(tool string) bool {
	home, err := os.UserHomeDir()
	if err != nil {
		return false
	}
	name, err := userHook(tool)
	if err != nil {
		return false
	}
	data, found, err := filesystem.NewPlan(home).Read(name)
	if err != nil || !found {
		return false
	}
	next, err := ProviderHook(tool, data)
	return err == nil && bytes.Equal(data, next)
}

// ProviderPlan publishes portable copies before activating machine-local startup hooks.
type ProviderPlan struct {
	initial     *config.Settings
	providers   []string
	prefs       config.Settings
	hooks       *filesystem.Plan
	withdrawal  bool
	offlineStop bool
	dotfiles    bool
	requested   []string
	access      providerAccess
	filters     map[string]service.DeliveryFilter
	modules     []ModuleMemory
	database    string
	portable    PortableSync
	expiries    map[string]ExpiryStatus
	storage     string
	prior       []byte
}

// InitialPreferences seeds a new provider list without reactivating past checkout approvals.
func InitialPreferences(prefs config.Settings, tools []string, topics, topicsSet bool) config.Settings {
	prefs.Portable.Providers = []string{}
	if !filesystem.NewPlan(prefs.PrivateDir).Exists("recall") {
		prefs.Portable.Providers = append(prefs.Portable.Providers, tools...)
	}
	if topicsSet || len(tools) > 0 {
		prefs.Portable.ClaudeTopics = &topics
	}
	return prefs
}

// PrepareConnections reviews startup recipients and Claude topic import.
// A nil topic choice preserves the default two-way connection behaviour.
func PrepareConnections(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tools []string,
	topics *bool,
) (ProviderPlan, error) {
	before := prefs
	prior := SyncProviders(prefs)
	local := slices.Contains(tools, LocalModule)
	was, on := slices.Contains(prior, claudeTool), slices.Contains(tools, claudeTool)
	read := prefs.Portable.ImportsClaudeTopics()
	if topics != nil {
		read = *topics
	} else if was != on && !local {
		read = on
	}
	if prefs.Portable.Providers == nil && !local && (len(prior) == 0 || len(tools) == 0) {
		prefs = InitialPreferences(prefs, tools, read, topics != nil)
	} else if topics != nil || was != on && !local {
		prefs.Portable.ClaudeTopics = &read
	}
	plan, err := PrepareProviderSync(ctx, prefs, open, tools)
	if err != nil {
		return ProviderPlan{}, err
	}
	if !slices.Equal(plan.access.Providers, prior) {
		return ProviderPlan{}, errors.New("connections changed, review again")
	}
	// Keeping fewer recipients can still expand what they receive.
	if plan.withdrawal && len(tools) > 0 && read && !before.Portable.ImportsClaudeTopics() {
		plan.withdrawal = false
		if err = plan.prepareHooks(); err != nil {
			return ProviderPlan{}, err
		}
		if err = plan.review(ctx, open); err != nil {
			return ProviderPlan{}, err
		}
	}
	plan.initial = &before
	return plan, nil
}

// PrepareProviderSync previews a change to the providers receiving portable memories.
// An empty selection disables delivery and further automatic publication.
func PrepareProviderSync(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tools []string,
) (ProviderPlan, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return ProviderPlan{}, err
	}
	p := ProviderPlan{requested: slices.Clone(tools), prefs: prefs, hooks: filesystem.NewPlan(home)}
	p.dotfiles = len(tools) == 1 && tools[0] == LocalModule
	if p.dotfiles {
		tools = nil
	}
	p.providers = slices.Clone(tools)
	p.access, p.prior, err = readAccess(prefs)
	if err != nil {
		return ProviderPlan{}, err
	}
	p.filters = p.access.Filters
	for i, tool := range tools {
		if !slices.Contains(config.Providers(), tool) || slices.Contains(tools[:i], tool) {
			return ProviderPlan{}, errors.New("choose each supported provider once")
		}
	}
	p.withdrawal = !p.dotfiles && reduction(p.access.Providers, tools)
	if !p.withdrawal {
		if err = p.prepareHooks(); err != nil {
			return ProviderPlan{}, err
		}
		if err = p.review(ctx, open); err != nil {
			return ProviderPlan{}, err
		}
	}
	// A clean machine can preview before it has a library to bind.
	if _, statErr := os.Stat(prefs.Config.Root); os.IsNotExist(statErr) {
		return p, nil
	}
	p.storage, err = syncStorage(prefs)
	return p, err
}

func reduction(prior, tools []string) bool {
	return len(tools) == 0 || len(tools) < len(prior) && !slices.ContainsFunc(tools, func(tool string) bool {
		return !slices.Contains(prior, tool)
	})
}

func (p *ProviderPlan) review(ctx context.Context, open OpenStore) error {
	prefs := p.prefs
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	p.database, err = db.StoreID(ctx)
	if err != nil {
		return err
	}
	p.modules, err = deliveryModules(ctx, prefs, db)
	if err != nil {
		return err
	}
	p.portable, err = reviewedCopies(ctx, prefs, db)
	if err == nil && !p.dotfiles {
		p.expiries = MemoryExpiries(ctx, prefs, slices.Concat(p.portable.Notes, p.portable.incoming))
	}
	return err
}

func reviewedCopies(ctx context.Context, prefs config.Settings, db *repository.Notes) (PortableSync, error) {
	notes, listErr := db.ListAll(ctx)
	if listErr != nil {
		return PortableSync{}, listErr
	}
	check := newRefresh(db, notes, Workspace{})
	if err := check.compareSources(ctx, prefs, true); err != nil {
		return PortableSync{}, err
	}
	copies, err := PreparePortableSync(ctx, prefs, db, check.Conflicts, check.incoming...)
	copies.Skipped += check.Skipped
	if err != nil {
		return PortableSync{}, err
	}
	for _, conflict := range check.comparisons.pending {
		copies.withheld[conflict.ID] = errors.New(conflict.Reason)
	}
	return copies, nil
}

func (p *ProviderPlan) prepareHooks() error {
	for _, tool := range p.providers {
		name, err := userHook(tool)
		if err != nil {
			return err
		}
		prior, _, err := p.hooks.Read(name)
		if err != nil {
			return fmt.Errorf("review ~/%s before connecting %s", name, tool)
		}
		data, err := ProviderHook(tool, prior)
		if err != nil {
			return fmt.Errorf("review ~/%s before connecting %s: %w", name, tool, err)
		}
		if err = p.hooks.Add(models.File{Path: name, Data: data}, prior); err != nil {
			return err
		}
	}
	return nil
}

// setRecords publishes only eligible records with an actual recipient. The
// private copy and its approved fingerprints move together with the grant.
func (a *providerAccess) setRecords(notes []models.Memory, modules []ModuleMemory) error {
	a.ModulesChecked = true
	a.Notes = make(map[string]string, len(notes)+len(modules))
	a.Records = make(map[string]ModuleMemory, len(notes)+len(modules))
	for _, n := range notes {
		modules = append(modules, ModuleMemory{Note: n})
	}
	for _, n := range modules {
		if !portableCandidate(n.Note) ||
			!slices.ContainsFunc(a.Providers, func(tool string) bool { return a.allows(tool, n) }) {
			continue
		}
		hash, err := n.fingerprint()
		if err != nil {
			return err
		}
		a.Notes[n.key()] = hash
		a.Records[n.key()] = n
	}
	return nil
}

func (a *providerAccess) bind(ctx context.Context, prefs config.Settings, db *repository.Notes) error {
	store, err := db.StoreID(ctx)
	if err != nil {
		return err
	}
	if store == "" || (a.Store != "" && a.Store != store) {
		return errors.New("private store changed, review sync again")
	}
	a.Store = store
	if prefs.Config.Driver == config.SQLite {
		a.File, err = filesystem.FileID(prefs.Config.Database)
	}
	return err
}

// Customise limits newly selected recipients before their first delivery.
// Existing connections have a separate review, including offline revocation.
func (p *ProviderPlan) Customise(choices map[string]service.DeliveryFilter) error {
	filters := make(map[string]service.DeliveryFilter)
	maps.Copy(filters, p.access.Filters)
	for tool, selection := range choices {
		if !slices.Contains(p.providers, tool) {
			continue
		}
		if slices.Contains(p.access.Providers, tool) {
			return errors.New("provider already connected, review its filters again")
		}
		if err := selection.Validate(); err != nil {
			return err
		}
		filters[tool] = selection
	}
	p.filters = filters
	return nil
}

func (p *ProviderPlan) candidates() map[string]ModuleMemory {
	items := make(map[string]ModuleMemory)
	for _, n := range slices.Concat(p.portable.Notes, p.portable.incoming) {
		if !p.expiries[n.ID].Withheld && portableCandidate(n) {
			items[n.ID] = ModuleMemory{Note: n}
		}
	}
	for _, n := range p.modules {
		if n.Note.Expiry == nil && portableCandidate(n.Note) {
			items[n.key()] = n
		}
	}
	return items
}

// unchanged checks the source and hook preview before first-time setup.
func (p *ProviderPlan) unchanged(other ProviderPlan) bool {
	return slices.Equal(p.providers, other.providers) &&
		slices.Equal(p.prefs.Portable.Providers, other.prefs.Portable.Providers) &&
		p.prefs.Portable.ImportsClaudeTopics() == other.prefs.Portable.ImportsClaudeTopics() &&
		p.storage == other.storage && p.database == other.database && bytes.Equal(p.prior, other.prior) &&
		reflect.DeepEqual(p.hooks.Preview(), other.hooks.Preview()) &&
		reflect.DeepEqual(p.portable.Notes, other.portable.Notes) &&
		reflect.DeepEqual(p.portable.retired, other.portable.retired) &&
		reflect.DeepEqual(p.portable.incoming, other.portable.incoming) &&
		reflect.DeepEqual(p.modules, other.modules)
}

// Summary describes the receiving providers, their scope and publication policy.
func (p *ProviderPlan) Summary() string {
	return p.SummaryWithNames(func(tools []string) string { return strings.Join(tools, ", ") })
}

// SummaryWithNames labels recipients for display while preserving hook paths and command arguments.
func (p *ProviderPlan) SummaryWithNames(names func([]string) string) string {
	direction := ""
	if p.initial != nil {
		switch {
		case p.prefs.Portable.ImportsClaudeTopics():
			direction = "Import Claude Code project topics. "
		case p.initial.Portable.ImportsClaudeTopics():
			direction = "Stop importing Claude Code project topics. "
		default:
			direction = "Automatic topic import off. "
		}
	}
	var b strings.Builder
	removed := slices.DeleteFunc(slices.Clone(p.access.Providers), func(tool string) bool {
		return slices.Contains(p.providers, tool)
	})
	if len(removed) > 0 {
		fmt.Fprintf(&b, "Stop delivery to %s. Their hooks stay installed and inactive.\n", names(removed))
	}
	if len(p.portable.retired) > 0 {
		fmt.Fprintf(&b, "Copy retirement records to .cairn without note text · %d\n", len(p.portable.retired))
	}
	if len(p.portable.collisions) > 0 {
		fmt.Fprintf(&b, "Skipped notes that share a portable path · %s\n"+
			"After sync, review with cairn memory show ID. Rename one source file and reimport with --keep-duplicates "+
			"using the original provider and scope. "+
			"Verify the new copy before retiring the old ID.\n",
			strings.Join(p.portable.collisions, ", "),
		)
	}
	if p.dotfiles {
		local := 0
		for _, item := range p.candidates() {
			if item.Module == "" {
				local++
			}
		}
		fmt.Fprintf(
			&b,
			"%slocal · %d eligible notes · %d skipped\n%s\n",
			direction,
			local,
			p.portable.Skipped,
			p.prefs.Config.Root,
		)
		b.WriteString(
			"Copy current and future eligible local notes to .cairn on save and refresh. Anyone with access to your dotfiles can read them. No agent receives notes. Git backup is separate.",
		)
		return b.String()
	}
	if len(p.providers) == 0 {
		return b.String() + direction + "Stop automatic copies. Existing .cairn copies stay in place."
	}
	if p.withdrawal {
		return b.String() + direction + "Keep delivery to " + names(slices.Clone(p.providers)) +
			". Existing filters and portable copies stay in place."
	}
	p.writeDeliverySummary(&b, names)
	if direction == "" && p.prefs.Portable.ImportsClaudeTopics() {
		direction = "Import Claude Code project topics. "
	}
	b.WriteString(direction + "Receive at startup. No skill required.\n")
	b.WriteString(
		"Save all eligible current and future memories in .cairn. Anyone with access to your dotfiles can read them. Git backup requires separate approval.\n\n",
	)
	b.WriteString(
		"Your model provider may receive personal and project text. Clients can shorten or save long responses. No project files or instructions are written.\n\n",
	)
	for _, tool := range p.providers {
		name, _ := ProviderHookPath(tool)
		fmt.Fprintf(&b, "~/%s · %s %s\n", name, portableCommand, tool)
	}
	b.WriteString("\nKeep cairn on PATH. Review hook trust in each client. Clear the selection to stop sync.")
	return b.String()
}

func (p *ProviderPlan) writeDeliverySummary(b *strings.Builder, names func([]string) string) {
	items := p.candidates()
	fmt.Fprintf(b, "Sync to %s\n", names(slices.Clone(p.providers)))
	for _, tool := range p.providers {
		fmt.Fprintf(b, "%s · %s\n", names([]string{tool}), p.access.preview(tool, p.filters[tool], items))
	}
	b.WriteString("Active recipients get future matches in every session, across projects.\n")
	changes := fmt.Sprintf("%d to copy", p.portable.Changed)
	if len(p.portable.incoming) > 0 {
		changes = fmt.Sprintf("%d incoming before copying", len(p.portable.incoming))
	}
	eligible := fmt.Sprintf("%d eligible memories", len(items))
	if len(items) == 1 {
		eligible = "1 eligible memory"
	}
	fmt.Fprintf(
		b,
		"%s · %s · %d skipped\n%s\n",
		eligible,
		changes,
		p.portable.Skipped,
		p.prefs.Config.Root,
	)
	if len(p.modules) > 0 {
		fmt.Fprintf(b, "%d approved module memories stay outside .cairn.\n", len(p.modules))
	}
}

// Apply rechecks the reviewed library before creating any provider connection.
func (p *ProviderPlan) Apply(ctx context.Context, open OpenStore) error {
	if p.initial != nil {
		return p.connect(ctx, open)
	}
	if err := p.apply(ctx, open); err != nil {
		return err
	}
	return reconcileAfterApproval(ctx, p.prefs, open, p.withdrawal)
}

// ProviderSetup keeps the first local refresh usable even when installation
// fails. An adoption scan is advisory and never grants access.
type ProviderSetup struct {
	Report                     SyncReport
	Menu                       Overview
	Offline                    bool
	Adoption                   Adoption
	ScanError, ConnectionError error
}

// StartProviders saves a reviewed first-run choice and imports locally before
// connecting any recipients. A nil review keeps imports private.
func StartProviders(
	ctx context.Context, prefs config.Settings, open OpenStore, review *ProviderPlan,
) (ProviderSetup, error) {
	var setup ProviderSetup
	if ProviderSyncEnabled(prefs) {
		return setup, errors.New("sync settings changed, reopen Cairn to review access")
	}
	if review != nil {
		check, err := PrepareProviderSync(ctx, prefs, open, review.requested)
		if err != nil {
			return setup, err
		}
		if !review.unchanged(check) {
			return setup, errors.New("sources changed, press Esc and review again")
		}
	}
	if err := prefs.Save(config.ProvidersKey); err != nil {
		return setup, err
	}
	var err error
	setup.Report, setup.Menu, err = LocalOverview(ctx, prefs, open, false)
	if setup.Report.Coalesced {
		return setup, errors.New("refresh already running, review setup again")
	}
	setup.Offline = errors.Is(err, repository.ErrDatabaseUnavailable)
	if err != nil && !setup.Offline {
		return setup, err
	}
	if err = setup.Menu.Detect(ctx); err != nil {
		return setup, err
	}
	if review == nil && len(prefs.Enabled()) == 0 {
		return setup, nil
	}
	w := Workspace{Root: prefs.Config.Root, Repo: prefs.Machine.Repository, Project: prefs.Machine.Project}
	setup.Adoption, setup.ScanError = w.Adoption(ctx, prefs.Enabled())
	if review != nil && setup.Offline {
		// A later open could succeed without importing the reviewed sources.
		setup.ConnectionError = fmt.Errorf("%w, review again after recovery", repository.ErrDatabaseUnavailable)
	} else if review != nil {
		setup.ConnectionError = review.applyAfterRefresh(ctx, open)
	}
	return setup, nil
}

// After consent, recheck the sources before the first write. Narrowing stays
// available even when a provider, source repository or database is offline.
func (p *ProviderPlan) connect(ctx context.Context, open OpenStore) error {
	current, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	if !reflect.DeepEqual(*p.initial, current) {
		return errors.New("settings changed, review connections again")
	}
	topics := p.prefs.Portable.ImportsClaudeTopics()
	check, err := PrepareConnections(ctx, current, open, p.requested, &topics)
	if err != nil {
		return err
	}
	if !p.unchanged(check) {
		return errors.New("sources changed, review connections again")
	}
	if p.withdrawal && p.storage == "" && len(p.access.Providers) == 0 {
		if !reflect.DeepEqual(current.Portable, p.prefs.Portable) {
			return p.prefs.Save(config.ProvidersKey)
		}
		return nil
	}
	// Revoke removed destinations before a newly enabled source can be
	// imported, even if the first refresh or installation then fails.
	keep := p.retained()
	var skillErr error
	if p.withdrawal || len(keep) < len(p.access.Providers) {
		check.prefs = current
		check.withdrawal, check.providers = true, keep
		if err = check.apply(ctx, open); err != nil {
			return err
		}
		p.access.Providers = keep
		skillErr = reconcileAfterApproval(ctx, current, nil, true)
	}
	if !reflect.DeepEqual(current.Portable, p.prefs.Portable) {
		if err = p.prefs.Save(config.ProvidersKey); err != nil {
			return errors.Join(err, skillErr)
		}
	}
	if p.withdrawal {
		return skillErr
	}
	return errors.Join(p.refreshConnections(ctx, open), skillErr)
}

func (p *ProviderPlan) retained() []string {
	if p.withdrawal {
		return p.providers
	}
	return slices.DeleteFunc(slices.Clone(p.access.Providers), func(tool string) bool {
		return !slices.Contains(p.providers, tool)
	})
}

func (p *ProviderPlan) refreshConnections(ctx context.Context, open OpenStore) error {
	report, err := syncMemories(ctx, p.prefs, open, nil, false, false)
	if err != nil {
		return err
	}
	if report.Coalesced {
		return errors.New("refresh already in progress, review connections again")
	}
	return p.applyAfterRefresh(ctx, open)
}

// applyAfterRefresh installs the reviewed selection after the first import.
func (p *ProviderPlan) applyAfterRefresh(ctx context.Context, open OpenStore) error {
	next, err := PrepareProviderSync(ctx, p.prefs, open, p.requested)
	if err != nil {
		return err
	}
	// A fresh installation can acquire its first store and library identities.
	if next.database != p.database && p.database != "" || next.storage != p.storage && p.storage != "" {
		return errors.New("library changed during refresh, review again")
	}
	if !reflect.DeepEqual(p.portable.retired, next.portable.retired) ||
		!reflect.DeepEqual(p.hooks.Preview(), next.hooks.Preview()) || p.access.Generation != next.access.Generation ||
		!slices.Equal(
			p.access.Providers,
			next.access.Providers,
		) || !reflect.DeepEqual(p.access.Filters, next.access.Filters) {
		return errors.New("connections changed during refresh, review again")
	}
	next.filters = p.filters
	return next.Apply(ctx, open)
}

// Keep a completed memory publication in force even if a skill collides.
func reconcileAfterApproval(ctx context.Context, prefs config.Settings, open OpenStore, local bool) error {
	var db *repository.Notes
	if !local {
		cfg := prefs.Config
		cfg.ReadOnly = true
		var err error
		db, err = open(ctx, cfg)
		if err != nil {
			return errors.New("memory selection saved, refresh to check module skills")
		}
		defer db.DB.Close()
	}
	if _, err := reconcileModuleSkills(ctx, prefs, db); err != nil {
		if errors.Is(err, ErrSkillCleanup) {
			return fmt.Errorf("memory selection saved, %w", ErrSkillCleanup)
		}
		return errors.New("memory selection saved, refresh to check module skills")
	}
	return nil
}

func (p *ProviderPlan) apply(ctx context.Context, open OpenStore) error {
	lock, err := filesystem.Lock(ctx, p.prefs.PrivateDir, deliveryLock)
	if err != nil {
		return err
	}
	defer lock.Close()
	if p.offlineStop {
		access := p.access
		access.Local, access.Providers = false, nil
		access.restrict()
		return access.save(p.prefs, p.prior)
	}
	return p.applyBound(ctx, open)
}

func (p *ProviderPlan) applyBound(ctx context.Context, open OpenStore) error {
	if p.storage == "" {
		return errors.New("library not initialized, refresh before applying")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	key, err := syncStorage(prefs)
	if err != nil {
		return err
	}
	read := readAccess
	stop := p.withdrawal && len(p.providers) == 0
	if stop {
		read = savedAccess
	}
	prior, raw, err := read(prefs)
	if err != nil {
		return err
	}
	if key != p.storage || !bytes.Equal(p.prior, raw) || (!stop && prior.Storage != p.access.Storage) ||
		prefs.StorageID() != p.prefs.StorageID() ||
		prefs.Portable.ImportsClaudeTopics() != p.prefs.Portable.ImportsClaudeTopics() ||
		!slices.Equal(prefs.Enabled(), p.prefs.Enabled()) {
		return errors.New("memory settings changed, review again")
	}
	if p.withdrawal {
		prior.Local = false
		prior.Storage = cmp.Or(prior.Storage, key)
		prior.Providers = p.providers
		if prior.Generation == "" {
			prior.Generation = uuid.NewString()
		}
		prior.restrict()
		return prior.save(prefs, raw)
	}
	// Remove old recipients before attempting a new installation.
	keep := p.retained()
	if len(keep) < len(prior.Providers) {
		prior.Providers = keep
		prior.restrict()
		if err = prior.save(prefs, raw); err != nil {
			return err
		}
		_, raw, err = readAccess(prefs)
		if err != nil {
			return err
		}
	}
	return p.install(ctx, prefs, open, raw)
}

func (a *providerAccess) restrict() {
	for tool := range a.Skills {
		if !slices.Contains(a.Providers, tool) {
			delete(a.Skills, tool)
		}
	}
	for key, n := range a.Records {
		if !slices.ContainsFunc(a.Providers, func(tool string) bool { return a.allows(tool, n) }) {
			delete(a.Notes, key)
			delete(a.Records, key)
		}
	}
	if len(a.Providers) == 0 {
		clear(a.Notes)
		clear(a.Records)
	}
}

func (p *ProviderPlan) install(ctx context.Context, prefs config.Settings, open OpenStore, prior []byte) error {
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	a := providerAccess{
		Local:      p.dotfiles,
		Storage:    p.storage,
		Store:      p.database,
		Providers:  p.providers,
		Generation: uuid.NewString(),
		Filters:    p.filters,
	}
	if a.Store != "" && a.Store == p.access.Store {
		a.ReceiptGenerations = make(map[string]string)
		for _, tool := range p.retained() {
			a.ReceiptGenerations[tool] = cmp.Or(p.access.ReceiptGenerations[tool], p.access.Generation)
		}
		a.Skills = p.access.Skills
		a.CommandBundles = p.access.CommandBundles
		a.Limits = p.access.Limits
		a.restrict()
	}
	if err = a.bind(ctx, prefs, db); err != nil {
		return err
	}
	modules, err := deliveryModules(ctx, prefs, db)
	if err != nil || !reflect.DeepEqual(p.modules, modules) {
		return errors.New("module selection changed, review again")
	}
	if err = a.setRecords(activeMemories(ctx, prefs, p.portable.Notes), modules); err != nil {
		return err
	}
	if err = p.portable.Apply(ctx, db); err != nil {
		return err
	}
	if err = applyPlan(p.hooks); err != nil {
		return fmt.Errorf("portable copies saved, review provider files: %w", err)
	}
	for _, tool := range p.providers {
		if !hookInstalled(tool) {
			return fmt.Errorf("%s hook changed, review again", tool)
		}
	}
	if current, readErr := syncStorage(prefs); readErr != nil || p.storage != current {
		return errors.New("library changed, review again")
	}
	a.SyncedAt = time.Now().UTC()
	return a.save(prefs, prior)
}

func publishMemories(ctx context.Context, prefs config.Settings, db *repository.Notes, r *SyncReport) error {
	access, prior, err := readAccess(prefs)
	if err != nil || !access.Local && len(access.Providers) == 0 {
		return err
	}
	for _, tool := range access.Providers {
		if !access.Filters[tool].Paused && !hookInstalled(tool) {
			r.HookReview++
		}
	}
	batch, err := PreparePortableSync(ctx, prefs, db, r.Conflicts)
	if err != nil {
		return err
	}
	return access.publish(ctx, prefs, db, r, batch, prior)
}

// MemorySharing records the destinations and filters reviewed for a terminal save.
type MemorySharing struct {
	Enabled    bool
	Recipients string
	policy     string
}

func (a *providerAccess) sharing() MemorySharing {
	// A background refresh can change receipts and notes without changing consent.
	return MemorySharing{
		Enabled:    a.Local || len(a.Providers) > 0,
		Recipients: strings.Join(a.Providers, ", "),
		policy: digestJSON(providerAccess{
			Local: a.Local, Providers: a.Providers, Filters: a.Filters, Generation: a.Generation,
			Storage: a.Storage, Store: a.Store, File: a.File, Skills: a.Skills, CommandBundles: a.CommandBundles,
		}),
	}
}

// ReviewMemorySharing checks the active library before displaying a save prompt.
func ReviewMemorySharing(cfg config.Config) (MemorySharing, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return MemorySharing{}, err
	}
	if prefs.Config != cfg {
		return MemorySharing{}, errors.New("library changed, reopen Memories")
	}
	a, _, err := readAccess(prefs)
	if err != nil {
		return MemorySharing{}, err
	}
	return a.sharing(), nil
}

// Check the review under the delivery reservation for this writer.
func (s MemorySharing) guard(db *repository.Notes, cfg config.Config) {
	if s.policy == "" {
		return
	}
	reserve := db.BeforeWrite
	db.BeforeWrite = func(ctx context.Context, ids ...string) (repository.WriteGuard, error) {
		if reserve == nil {
			return repository.WriteGuard{}, ErrSharingChanged
		}
		guard, err := reserve(ctx, ids...)
		if err != nil {
			return repository.WriteGuard{}, err
		}
		current, err := ReviewMemorySharing(cfg)
		if err != nil || current != s {
			if guard.Release != nil {
				guard.Release()
			}
			return repository.WriteGuard{}, ErrSharingChanged
		}
		return guard, nil
	}
}

// ErrSharingChanged leaves the draft unsaved until the user reviews its destinations again.
var ErrSharingChanged = errors.New("sharing changed, review the draft again")

// SyncAfterSave updates portable copies immediately when the local user has opted in.
// Pass saved memories to report an eligible copy withheld from the approved destinations.
func SyncAfterSave(ctx context.Context, cfg config.Config, db *repository.Notes, saved ...models.Memory) error {
	return MemorySharing{}.SyncAfterSave(ctx, cfg, db, saved...)
}

// SyncAfterSave also checks the reviewed destinations before publishing the committed change.
func (s MemorySharing) SyncAfterSave(
	ctx context.Context,
	cfg config.Config,
	db *repository.Notes,
	saved ...models.Memory,
) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		// A separate inspection database does not publish to the active library.
		if active, loadErr := config.Load(); loadErr == nil && cfg != active && len(saved) == 0 {
			return ctx.Err()
		}
		return err
	}
	if cfg != prefs.Config {
		if len(saved) > 0 {
			return errors.New("sync settings changed, check the active library and database")
		}
		return ctx.Err()
	}
	access, prior, err := readAccess(prefs)
	if err != nil || !access.Local && len(access.Providers) == 0 {
		return err
	}
	if s.policy != "" && s != access.sharing() {
		return ErrSharingChanged
	}
	batch, err := reviewedCopies(ctx, prefs, db)
	if err != nil {
		return err
	}
	if err = access.publish(ctx, prefs, db, &SyncReport{}, batch, prior); err != nil {
		return err
	}
	return access.checkPublished(batch, saved)
}

func (a *providerAccess) checkPublished(batch PortableSync, saved []models.Memory) error {
	for _, note := range saved {
		if slices.ContainsFunc(batch.selected, func(s portableSelection) bool { return s.id == note.ID }) {
			continue
		}
		if portableCandidate(note) && (a.Local || slices.ContainsFunc(a.Providers, func(tool string) bool {
			return a.allows(tool, ModuleMemory{Note: note})
		})) {
			cause := cmp.Or(batch.withheld[note.ID], errors.New("check for conflicting edits"))
			return fmt.Errorf("review %s: %w", note.Path, cause)
		}
	}
	return nil
}

func (a *providerAccess) publish(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	r *SyncReport,
	batch PortableSync,
	prior []byte,
) error {
	modules, err := deliveryModules(ctx, prefs, db)
	if err != nil {
		return err
	}
	if err = a.setRecords(activeMemories(ctx, prefs, batch.Notes), modules); err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
	if err != nil {
		return err
	}
	defer lock.Close()
	current, raw, readErr := readAccess(prefs)
	if readErr != nil || !bytes.Equal(raw, prior) || current.Storage != a.Storage {
		return errors.New("memory sync changed, refresh again")
	}
	if err = a.bind(ctx, prefs, db); err != nil {
		return err
	}
	if err = batch.Apply(ctx, db); err != nil {
		return err
	}
	a.SyncedAt = time.Now().UTC()
	if err = a.save(prefs, prior); err != nil {
		return err
	}
	r.Published = batch.Changed
	r.Withheld = batch.Skipped
	return nil
}

func planDestinations(ctx context.Context, open OpenStore, tools []string, topics *bool) (ProviderPlan, error) {
	prefs, err := config.ReadSettings("")
	if len(tools) == 0 && topics == nil {
		if _, rootErr := filesystem.DirectoryID(prefs.Config.Root); err != nil || rootErr != nil {
			return planOfflineStop(ctx, prefs, open, err)
		}
	}
	if err != nil {
		return ProviderPlan{}, err
	}
	return PrepareConnections(ctx, prefs, open, tools, topics)
}

// Only an existing machine approval can be withdrawn without the checkout.
func planOfflineStop(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	settingsErr error,
) (ProviderPlan, error) {
	local, err := config.LocalProfile()
	if err != nil {
		return ProviderPlan{}, err
	}
	if err = checkPrivateState(local.PrivateDir); err != nil {
		return ProviderPlan{}, err
	}
	access, raw, err := savedAccess(local)
	if err != nil {
		return ProviderPlan{}, err
	}
	if raw != nil {
		return ProviderPlan{prefs: local, access: access, prior: raw, withdrawal: true, offlineStop: true}, nil
	}
	if settingsErr != nil {
		return ProviderPlan{}, settingsErr
	}
	// A first run still needs to record the initial portable preferences.
	return PrepareConnections(ctx, prefs, open, nil, nil)
}

func syncDestinations(
	cmd *cobra.Command,
	open OpenStore,
	to string,
	topics, apply, jsonOut bool,
) error {
	if to == "" || jsonOut {
		return errors.New("use --to PROVIDERS and optionally --apply without --json")
	}
	var tools []string
	if to != "none" {
		tools = strings.Split(to, ",")
	}
	var source *bool
	if cmd.Flags().Changed("claude-topics") {
		source = &topics
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	p, err := planDestinations(ctx, open, tools, source)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(out, p.Summary()); err != nil {
		return err
	}
	if !apply {
		_, err = fmt.Fprintln(out, "Preview only. Use --apply to save this selection.")
		return err
	}
	if err = p.Apply(ctx, open); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Saved local sync settings.")
	return err
}
