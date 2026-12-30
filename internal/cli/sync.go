package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/discovery"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/service"
)

// SyncReport summarises a private refresh without disclosing note text or local paths.
type SyncReport struct {
	GitUnavailable   bool     `json:"git_unavailable,omitempty"`
	GitPending       int      `json:"git_pending,omitempty"`
	GitIncoming      int      `json:"git_incoming,omitempty"`
	GitOutgoing      int      `json:"git_outgoing,omitempty"`
	Coalesced        bool     `json:"coalesced,omitempty"`
	SkillCleanup     bool     `json:"skill_cleanup,omitempty"`
	SkillRemoved     int      `json:"skills_removed,omitempty"`
	SkillSkipped     int      `json:"skills_skipped,omitempty"`
	HookReview       int      `json:"hooks_to_review,omitempty"`
	ModuleErrors     int      `json:"module_errors,omitempty"`
	ModuleWarnings   int      `json:"module_warnings,omitempty"`
	Modules          int      `json:"modules,omitempty"`
	ModuleReview     int      `json:"module_review,omitempty"`
	VaultConflicts   int      `json:"vault_conflicts,omitempty"`
	VaultPending     int      `json:"vault_pending,omitempty"`
	VaultNotes       int      `json:"vault_notes,omitempty"`
	VaultUnavailable bool     `json:"vault_unavailable,omitempty"`
	VaultMissing     int      `json:"vault_missing,omitempty"`
	Portable         int      `json:"portable"`
	Published        int      `json:"published,omitempty"`
	Withheld         int      `json:"withheld,omitempty"`
	ClaudeTopics     int      `json:"claude_topics"`
	New              int      `json:"new"`
	Updated          int      `json:"updated"`
	Retired          int      `json:"retired,omitempty"`
	Unchanged        int      `json:"unchanged"`
	Skipped          int      `json:"skipped"`
	Conflicts        []string `json:"conflicts,omitempty"`
}

// Summary is the compact status displayed after launch.
func (r SyncReport) Summary() string {
	if r.Coalesced {
		return "Refresh already running"
	}
	hint := ""
	if r.Modules+r.ModuleReview+r.ModuleErrors > 0 {
		hint = fmt.Sprintf(" · %d modules · %d need review · %d unavailable", r.Modules, r.ModuleReview, r.ModuleErrors)
	}
	if r.ModuleWarnings > 0 {
		hint += fmt.Sprintf(" · Module validation warnings %d · cairn source check DIRECTORY", r.ModuleWarnings)
	}
	if r.HookReview > 0 {
		hint += fmt.Sprintf(" · Review startup hooks in Agents · %d missing or changed", r.HookReview)
	}
	if r.SkillRemoved > 0 {
		hint += fmt.Sprintf(" · Managed skills removed %d", r.SkillRemoved)
	}
	if r.SkillCleanup {
		hint += " · " + ErrSkillCleanup.Error()
	}
	if r.SkillSkipped > 0 {
		hint += fmt.Sprintf(" · Module skills skipped %d · Review skills and retry sync", r.SkillSkipped)
	}
	if len(r.Conflicts) > r.VaultConflicts {
		hint += " · cairn conflicts"
	}
	if r.Published+r.Withheld > 0 {
		hint += fmt.Sprintf(" · %d copied to .cairn · %d withheld", r.Published, r.Withheld)
	}
	if r.Retired > 0 {
		hint += fmt.Sprintf(" · %d retired", r.Retired)
	}
	if r.GitUnavailable {
		hint += " · Git sync interrupted · cairn repo sync run"
	} else if r.GitIncoming+r.GitOutgoing > 0 {
		hint += fmt.Sprintf(" · Git received %d · published %d", r.GitIncoming, r.GitOutgoing)
	}
	if r.GitPending > 0 {
		hint += fmt.Sprintf(" · Git pending %d · cairn repo sync review", r.GitPending)
	}
	return r.VaultStatus() + fmt.Sprintf(
		"%d new · %d updated · %d unchanged · %d skipped · %d conflicts",
		r.New,
		r.Updated,
		r.Unchanged,
		r.Skipped,
		len(r.Conflicts),
	) + hint
}

type refresh struct {
	SyncReport

	comparisons *comparisonSet

	workspace Workspace
	db        *repository.Notes
	incoming  []models.Memory
	byID      map[string]models.Memory
	paths     filesystem.PortablePaths
}

// SyncMemories prepares a fresh library and refreshes all supported sources.
// Only explicitly enabled Git connections exchange portable changes.
func SyncMemories(ctx context.Context, prefs config.Settings, open OpenStore) (SyncReport, error) {
	return syncMemories(ctx, prefs, open, nil, true, true)
}

// Overview holds local menu data read during the same refresh as the memories.
type Overview struct {
	Settings    config.Settings
	Sources     []discovery.Provider
	Pending     PendingPreferences
	Modules     []ModuleInfo
	ModuleError error
}

// Detect reads the saved settings and the enabled providers' current markers.
// First launch needs this snapshot before installing any startup hooks.
func (o *Overview) Detect(ctx context.Context) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	o.Settings = prefs
	o.Sources, err = (Workspace{}).Detect(ctx, prefs.Enabled())
	return err
}

// SyncOverview refreshes memories and reads the menu. First setup defers publication until approval.
func SyncOverview(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	publish bool,
) (SyncReport, Overview, error) {
	var menu Overview
	report, err := syncMemories(ctx, prefs, open, &menu, publish, publish)
	return report, menu, err
}

// LocalOverview refreshes menu state after a local action without contacting the Git sync repository.
func LocalOverview(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	publish bool,
) (SyncReport, Overview, error) {
	var menu Overview
	report, err := syncMemories(ctx, prefs, open, &menu, publish, false)
	if err == nil && !report.Coalesced && !report.GitUnavailable {
		state, issue := GitSyncStatus(prefs)
		report.GitUnavailable = issue != nil
		report.GitPending = len(state.Pending)
	}
	return report, menu, err
}

func syncMemories(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	menu *Overview,
	publish, git bool,
) (SyncReport, error) {
	if err := ctx.Err(); err != nil {
		return SyncReport{}, err
	}
	if prefs.PrivateDir != "" {
		lock, lockErr := filesystem.TryLock(prefs.PrivateDir, "refresh.lock")
		if errors.Is(lockErr, filesystem.ErrLocked) {
			return SyncReport{Coalesced: true}, nil
		}
		if lockErr != nil {
			return SyncReport{}, lockErr
		}
		defer lock.Close()
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return SyncReport{}, err
	}
	defer db.DB.Close()
	current, err := db.ListAll(ctx)
	if err != nil {
		return SyncReport{}, err
	}
	report, err := refreshNotes(ctx, prefs, db, current, Workspace{})
	if err == nil {
		err = refreshModules(ctx, prefs, db, &report)
	}
	if err == nil && publish {
		err = publishMemories(ctx, prefs, db, &report)
		skills, issue := reconcileModuleSkills(ctx, prefs, db)
		report.SkillRemoved = skills.removed
		report.SkillSkipped = skills.skipped + skills.blocked
		report.Skipped += report.SkillSkipped
		report.ModuleReview += skills.blocked
		if errors.Is(issue, ErrSkillCleanup) {
			report.SkillCleanup = true
		} else if issue != nil {
			report.ModuleErrors++
		}
	}
	if err != nil {
		return report, err
	}
	if git {
		var p GitPlan
		report.GitUnavailable = p.exchange(ctx, prefs, db, &report) != nil
		if !report.GitUnavailable {
			report.GitIncoming, report.GitOutgoing = len(p.Incoming), len(p.Outgoing)
		}
		report.GitPending = len(p.Pending)
	}
	if menu != nil {
		menu.Pending = pendingPreferences(ctx, prefs, db)
		menu.Modules, menu.ModuleError = moduleInventory(ctx, prefs, db)
	}
	return report, err
}

func refreshNotes(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	current []models.Memory,
	w Workspace,
) (SyncReport, error) {
	r := newRefresh(db, current, w)
	var err error
	if err = r.compareSources(ctx, prefs, false); err != nil {
		return r.SyncReport, err
	}
	return r.SyncReport, ctx.Err()
}

func (r *refresh) compareSources(ctx context.Context, prefs config.Settings, preview bool) error {
	history, err := r.db.RefreshHistories(ctx, r.workspace.Project)
	if err != nil {
		return err
	}
	r.comparisons = newComparisons(history, preview, prefs)
	r.comparisons.retired, err = r.db.Retirements(ctx)
	if err != nil {
		return err
	}
	if err = r.portable(ctx, prefs); err != nil {
		return err
	}
	if prefs.Portable.ImportsClaudeTopics() {
		if err = r.claude(ctx); err != nil {
			return err
		}
	}
	if r.workspace.Project == "" {
		r.reportMissing(prefs)
		if !preview {
			return r.vault(ctx, prefs)
		}
	}
	return ctx.Err()
}

// VaultStatus explains why selected vault files could not refresh.
func (r SyncReport) VaultStatus() string {
	if r.VaultUnavailable {
		return "Obsidian unavailable · "
	}
	if r.VaultMissing > 0 {
		return fmt.Sprintf("Obsidian · %d missing or moved · cairn vault review · ", r.VaultMissing)
	}
	if r.VaultPending > 0 {
		return "Obsidian · cairn vault review · "
	}
	return ""
}

func newRefresh(db *repository.Notes, current []models.Memory, w Workspace) refresh {
	r := refresh{db: db, workspace: w}

	r.byID = make(map[string]models.Memory, len(current))
	r.paths = make(filesystem.PortablePaths, len(current))
	for _, n := range current {
		r.byID[n.ID] = n
		r.paths.Reserve(n.Entry)
	}
	return r
}

func (r *refresh) portable(ctx context.Context, prefs config.Settings) error {
	root := prefs.Config.Root
	plan := filesystem.NewPlan(root)
	manifest, raw, err := dotfiles.Load(plan)
	if err != nil {
		r.Skipped++
		return ctx.Err()
	}
	if raw == nil {
		if err = r.initialise(plan, prefs); err != nil {
			return err
		}
	}
	if err = r.prepareManifest(ctx, manifest); err != nil {
		return err
	}
	for _, entry := range manifest.Entries {
		if err = ctx.Err(); err != nil {
			return err
		}
		if entry.Kind != models.Note ||
			(r.workspace.Project != "" && entry.Scope != (models.Scope{Project: r.workspace.Project})) {
			continue
		}
		note, err := dotfiles.ReadNote(plan, entry)
		if err != nil {
			r.Skipped++
			continue
		}
		if err = r.observe(ctx, repository.PortableSource, root, note); err != nil {
			return err
		}
		r.Portable++
	}
	if r.comparisons.preview || r.workspace.Project != "" {
		return ctx.Err()
	}
	return reconcileRetirements(ctx, prefs, r.db, manifest, r.comparisons.retired, false)
}

func (r *refresh) prepareManifest(ctx context.Context, manifest models.Manifest) error {
	before := len(r.byID)
	if err := r.applyRetirements(ctx, manifest.Retired); err != nil {
		return err
	}
	if len(r.byID) != before {
		// Removing one alias can leave a single unambiguous owner.
		clear(r.paths)
		for _, n := range r.byID {
			r.paths.Reserve(n.Entry)
		}
	}
	// Reserve the whole manifest before importing either side of an alias.
	for _, entry := range manifest.Entries {
		r.paths.Reserve(entry)
	}
	return nil
}

func (r *refresh) initialise(plan *filesystem.Plan, prefs config.Settings) error {
	if r.workspace.Project != "" || r.comparisons.preview {
		return nil
	}
	if err := dotfiles.Import(plan, nil); err != nil {
		return err
	}
	if err := plan.Apply(""); err != nil {
		return err
	}
	return prefs.EnsurePreferences()
}

func (r *refresh) claude(ctx context.Context) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("cannot resolve home")
	}
	configDir := cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude"))
	if profile().CheckPath(configDir) != nil {
		r.Skipped++
		return ctx.Err()
	}
	// Another project may have imported this directory under a second name.
	prior, err := r.db.SourceRoots(ctx, claudeTool)
	if err != nil {
		return err
	}
	defaults := defaultClaudeRoots(prior)
	sources := func(dir string) map[string]bool {
		if strings.HasPrefix(topicProject(configDir, dir), customClaudeProject) {
			return prior
		}
		return defaults[filesystem.PortablePathKey(dir)]
	}
	if r.workspace.Project != "" {
		w := r.workspace
		w.Tool = claudeTool
		dir, readErr := w.TopicRoot()
		if readErr != nil {
			r.Skipped++
			return ctx.Err()
		}
		if dir == "" {
			return ctx.Err()
		}
		return r.topics(ctx, configDir, dir, sources(dir))
	}
	roots, skipped, err := claude.New("").WithConfigDir(configDir).MemoryRoots(ctx, home)
	r.Skipped += skipped
	if err != nil {
		r.Skipped++
		return ctx.Err()
	}
	for _, dir := range roots {
		if err = ctx.Err(); err != nil {
			return err
		}
		if checkNotePath(dir) != nil {
			r.Skipped++
			continue
		}
		if err = r.topics(ctx, configDir, dir, sources(dir)); err != nil {
			return err
		}
	}
	return ctx.Err()
}

const customClaudeProject = "claude-custom-"

// Default project roots only need to check prior spellings of the same path.
// Custom roots can point at another project's directory under a different path.
func defaultClaudeRoots(prior map[string]bool) map[string]map[string]bool {
	defaults := make(map[string]map[string]bool)
	for root, live := range prior {
		key := filesystem.PortablePathKey(root)
		if defaults[key] == nil {
			defaults[key] = make(map[string]bool)
		}
		defaults[key][root] = live
	}
	return defaults
}

// Use a prior spelling for identity only. Read the selected directory and
// keep separate entries on filesystems that distinguish the two names.
func claudeAlias(current string, prior map[string]bool) string {
	if len(prior) == 0 {
		return current
	}
	if _, exact := prior[current]; exact && len(prior) == 1 {
		return current
	}
	info, err := os.Lstat(filepath.Clean(current))
	if err != nil {
		return ""
	}
	matches := make(map[bool][]string)
	for name, live := range prior {
		previous, statErr := os.Lstat(name)
		if statErr == nil && os.SameFile(previous, info) {
			matches[live] = append(matches[live], name)
		}
	}
	// Older versions could import both aliases. Withhold them until one is retired.
	switch {
	case len(matches[true]) == 1:
		return matches[true][0]
	case len(matches[true]) > 1 || len(matches[false]) > 1:
		return ""
	case len(matches[false]) == 1:
		return matches[false][0]
	default:
		return current
	}
}

func (set *comparisonSet) topicName(dir string, item models.Artifact) string {
	name := item.Files[0].Path
	key := filesystem.PortablePathKey(item.Extensions["native.path"])
	prior := map[string]bool{}
	for topic, ids := range set.topics[key] {
		if live, ok := ids[models.StableID(claudeTool, item.Scope, topic)]; ok {
			path := filepath.Join(dir, filepath.Base(topic))
			prior[path] = prior[path] || live
		}
	}
	// Older local deletions dropped the filename. A matching ID still
	// identifies an originally lower-case topic.
	if id := models.StableID(claudeTool, item.Scope, key); id != item.ID && set.removedTopics[id].Revision > 0 {
		path := filepath.Join(dir, filepath.Base(key))
		if _, known := prior[path]; !known {
			prior[path] = false
		}
	}
	alias := claudeAlias(filepath.Join(dir, name), prior)
	if alias == "" {
		return ""
	}
	return filepath.Base(alias)
}

func (r *refresh) topics(ctx context.Context, configDir, dir string, prior map[string]bool) error {
	source := claudeAlias(dir, prior)
	if source == "" {
		r.Skipped++
		return ctx.Err()
	}
	project := topicProject(configDir, source)
	// A case variant of the profile itself is still a default project.
	if source != dir && !strings.HasPrefix(topicProject(configDir, dir), customClaudeProject) {
		project = defaultTopicProject(filepath.Base(filepath.Dir(source)))
	}
	if r.workspace.Project != "" && project != r.workspace.Project {
		r.Skipped++
		return ctx.Err()
	}
	items, bad, err := claude.New(dir).SyncTopics(ctx, project)
	r.Skipped += bad
	if err != nil {
		r.Skipped++
		return ctx.Err()
	}
	return r.observeTopics(ctx, dir, source, items)
}

func (r *refresh) observeTopics(ctx context.Context, dir, source string, items []models.Artifact) error {
	for _, item := range items {
		if service.Sensitive(item.Files[0]) {
			r.Skipped++
			continue
		}
		name := r.comparisons.topicName(dir, item)
		if name == "" {
			r.Skipped++
			continue
		}
		if name != item.Files[0].Path {
			item = mapper.Topic(name, item.Scope, item.Files[0].Data, item.Extensions["claude.index"] == "linked")
		}
		if r.comparisons.seen[sourceKey{claudeTool, source, item.ID}] {
			continue
		}
		note := models.Memory{Entry: item.Entry, Content: string(item.Files[0].Data)}
		if err := r.observe(ctx, claudeTool, source, note); err != nil {
			return err
		}
		r.ClaudeTopics++
	}
	return ctx.Err()
}

// An encoded Claude directory is not a reversible repository path. Keep the
// same logical scope even when the user changes the active workspace.
func topicProject(configDir, dir string) string {
	key := filepath.Base(filepath.Dir(dir))
	if filepath.Join(configDir, "projects", key, "memory") != dir {
		return customClaudeProject + models.StableID(claudeTool, models.Scope{}, dir)[:8]
	}
	return defaultTopicProject(key)
}

func defaultTopicProject(key string) string {
	label := key[strings.LastIndex(key, "-")+1:]
	if !models.ValidName(label) || len(label) > 64 {
		label = "project"
	}
	return label + "-" + models.StableID(claudeTool, models.Scope{}, key)[:8]
}

func (r *refresh) acceptVault(ctx context.Context, root string, note models.Memory) error {
	if r.paths.Conflicts(note.Entry) {
		r.Conflicts = append(r.Conflicts, note.ID)
		return nil
	}
	baseline, err := r.db.Baseline(ctx, root, note.ID)
	if err != nil {
		return err
	}
	old := r.byID[note.ID]
	change, err := service.Reconcile(note, old, baseline)
	switch {
	case errors.Is(err, service.ErrSyncConflict):
		r.Conflicts = append(r.Conflicts, note.ID)
	case err != nil:
		r.Skipped++
	case change == nil:
		r.Unchanged++
		return r.confirmVault(ctx, root, old, baseline)
	default:
		if err = r.db.SaveVaultAgreement(ctx, root, *change, nil); err != nil {
			return err
		}
		r.byID[note.ID] = change.Memory
		r.paths.Reserve(note.Entry)
		if change.Expected == 0 {
			r.New++
		} else {
			r.Updated++
		}
	}
	return nil
}

func syncCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var jsonOut, apply, topics bool
	var to string
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Refresh portable notes and selected providers across all projects",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("to") || apply || cmd.Flags().Changed("claude-topics") {
				if err := syncDestinations(cmd, open, to, topics, apply, jsonOut); err != nil {
					return exitError(report(diagnostics, err))
				}
				return nil
			}
			prefs, err := config.ReadSettings("")
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			if prefs.Portable.Providers == nil && !ProviderSyncEnabled(prefs) {
				_, err = fmt.Fprintln(
					diagnostics,
					"No agent providers selected. Run cairn to choose providers or use cairn settings set providers claude,codex.",
				)
			}
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			result, err := SyncMemories(cmd.Context(), prefs, open)
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			if jsonOut {
				err = writeJSON(out, result)
			} else {
				_, err = fmt.Fprintln(out, result.Summary())
			}
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		},
	}
	cmd.Flags().
		StringVar(&to, "to", "", "preview sync to providers, local for dotfiles only, or none")
	cmd.Flags().BoolVar(&apply, "apply", false, "apply provider sync settings with --to")
	cmd.Flags().
		BoolVar(&topics, "claude-topics", false, "with --to, import Claude topics independently of recipients (use =false to stop)")
	cmd.Flags().BoolVar(&jsonOut, "json", false, "show counts and conflicting IDs as JSON")
	return cmd
}
