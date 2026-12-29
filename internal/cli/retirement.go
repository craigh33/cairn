package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
	"github.com/craigh33/cairn/pkg/service"
)

// Retirement is the review of a single local memory and its portable copies.
type Retirement struct {
	ID            string   `json:"id"`
	Revision      int64    `json:"revision"`
	Copy          bool     `json:"portable_copy"`
	Recipients    []string `json:"recipients"`
	ProjectRecall string   `json:"project_recall,omitempty"`
	ProjectAgents []string `json:"project_agents,omitempty"`
	ClearHistory  bool     `json:"clear_history"`
	Retired       bool     `json:"retired"`
	Code          string   `json:"approval"`
	note          models.Memory
	record        repository.Retirement
}

func checkRetirement(root, id string) error {
	if strings.Contains(id, "/") {
		return nil
	}
	manifest, _, err := dotfiles.Load(filesystem.NewPlan(root))
	if err != nil {
		return err
	}
	for _, marker := range manifest.Retired {
		if marker.ID == id {
			return errors.New("memory retired from this library, run cairn sync to review")
		}
	}
	return nil
}

// PrepareRetirement verifies the active checkout and private store without writing either.
func PrepareRetirement(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	id string,
	revision int64,
	clearHistory bool,
) (Retirement, error) {
	p := Retirement{ID: id, Revision: revision, ClearHistory: clearHistory}
	if !models.ValidName(id) {
		return p, errors.New("choose one local note, or use Exclude for a subscribed memory")
	}
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return p, err
	}
	defer db.DB.Close()
	return p.review(ctx, prefs, db)
}

func (p Retirement) review(ctx context.Context, prefs config.Settings, db *repository.Notes) (Retirement, error) {
	store, err := db.StoreID(ctx)
	if err != nil || store == "" {
		return p, errors.New("run cairn sync before retiring memories")
	}
	records, err := db.Retirements(ctx)
	if err != nil {
		return p, err
	}
	if prior, ok := records[p.ID]; ok {
		if !p.ClearHistory || p.Revision != 0 && p.Revision != prior.Marker.Revision {
			return p, errors.New("already retired, run cairn sync to retry cleanup")
		}
		p.Revision, p.Retired, p.record = prior.Marker.Revision, true, prior
		p.Code = digestJSON([]any{"clear-retired", store, prefs.StorageID(), prior})[:16]
		return p, nil
	}
	n, err := db.Get(ctx, p.ID)
	if err != nil {
		return p, err
	}
	if n.Source.Tool == obsidian.Tool {
		return p, errors.New("manage this linked note from the vault")
	}
	if p.Revision != 0 && n.Revision != p.Revision {
		return p, errors.New("memory revision changed, review again")
	}
	p.note, p.Revision = n, n.Revision
	p.record.Marker, err = db.RetirementMarker(ctx, n)
	if err != nil {
		return p, err
	}
	var checkout ProjectSetup
	prefs.Config.ReadOnly = true
	if project := prefs.Machine.Project; project != "" && eligibleMemory(n, models.Scope{Project: project}) &&
		len(activeMemories(ctx, prefs, []models.Memory{n})) != 0 {
		w := Workspace{Root: prefs.Config.Root, Repo: prefs.Machine.Repository, Project: project}
		checkout = projectSetup(prefs, w)
	}
	if checkout.Access {
		p.ProjectRecall = checkout.Project
	}
	for _, agent := range checkout.Agents {
		if checkout.Access && agent.Skill == fileCurrent {
			p.ProjectAgents = append(p.ProjectAgents, agent.Tool)
		}
	}
	return p.copies(prefs, store, checkout.grant.access)
}

func (p Retirement) copies(prefs config.Settings, store string, grant []byte) (Retirement, error) {
	root := prefs.Config.Root
	if err := profile().CheckPath(root); err != nil {
		return p, err
	}
	plan := filesystem.NewPlan(root)
	m, raw, err := dotfiles.Load(plan)
	if err != nil {
		return p, err
	}
	if _, err = os.Stat(root); !os.IsNotExist(err) {
		p.record.Pending, err = syncStorage(prefs)
		if err != nil {
			return p, err
		}
	}
	for _, prior := range m.Retired {
		if prior.ID == p.ID {
			p.record.Marker, err = p.record.Marker.Merge(prior)
			if err != nil {
				return p, err
			}
		}
	}
	p.record.ManagedPath, p.record.ManagedHash, err = dotfiles.RetiredCopy(plan, m, p.record.Marker)
	if err != nil {
		return p, err
	}
	p.Copy = p.record.ManagedPath != ""
	a, access, err := readAccess(prefs)
	if err != nil || len(access) > 0 && (a.Storage != p.record.Pending || a.Store != "" && a.Store != store) {
		return p, errors.New("cannot verify recipients for this library")
	}
	if n, ok := a.Records[p.ID]; ok && n.Module == "" {
		p.Recipients = slices.DeleteFunc(
			slices.Clone(a.Providers),
			func(tool string) bool { return !a.approved(tool, n) },
		)
	}
	p.Code = digestJSON([]any{cmdRetire, store, prefs.StorageID(), p.note, p.record, raw, access, p, grant})[:16]
	return p, nil
}

// Summary describes the effect on future use without exposing private text or file locations.
func (p Retirement) Summary() string {
	if p.Retired {
		return "Clear private revision history for " + p.ID + " on this machine. Keep the retirement record."
	}
	copyStatus := "No managed portable copy."
	if p.Copy {
		copyStatus = "Remove the managed portable copy."
	}
	history := "Private history stays on this machine. Clear later with cairn memory retire " + p.ID + " --clear-history."
	if p.ClearHistory {
		history = "Clear private history on this machine."
	}
	recall := ""
	if p.ProjectRecall != "" {
		recall = "\nProject recall · " + p.ProjectRecall + " · Any local process in the approved checkout can search this note."
		if len(p.ProjectAgents) > 0 {
			recall += "\nProject skills · " + strings.Join(p.ProjectAgents, ", ")
		}
	}
	return fmt.Sprintf(
		"Retire %s · revision %d\n%s Save a text-free record in .cairn.\nStop search, recall and future startup delivery. Startup recipients · %s%s\n%s\nOffline machines keep their copy until they sync the current library. Existing conversations, source files, Git history and backups remain. No Git push.",
		p.ID,
		p.Revision,
		copyStatus,
		cmp.Or(strings.Join(p.Recipients, ", "), "none"),
		recall,
		history,
	)
}

// Apply rechecks the approval and withdraws private delivery before publishing the marker.
func (p Retirement) Apply(ctx context.Context, open OpenStore) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "refresh.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	db, err := GuardDelivery(open)(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	check := Retirement{ID: p.ID, Revision: p.Revision, ClearHistory: p.ClearHistory}
	next, err := check.review(ctx, prefs, db)
	if err != nil || p.Code == "" || p.Code != next.Code {
		return errors.New("retirement changed, review again")
	}
	if next.Retired {
		return db.ClearRetiredHistory(ctx, next.record.Marker)
	}
	r := next.record
	if r.Pending == "" {
		if err = os.MkdirAll(prefs.Config.Root, 0o700); err != nil {
			return err
		}
		r.Pending, err = syncStorage(prefs)
		if err != nil {
			return err
		}
	}
	if err = db.Retire(ctx, r, next.note, p.ClearHistory); err != nil {
		return err
	}
	return publishRetirement(ctx, prefs, db, r)
}

func publishRetirement(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	r repository.Retirement,
) error {
	if err := profile().CheckPath(prefs.Config.Root); err != nil {
		return err
	}
	storage, err := syncStorage(prefs)
	if err != nil || r.Pending != "" && storage != r.Pending {
		return errors.New("retired locally, reconnect the original library and retry cairn sync")
	}
	if r.Pending == "" {
		// A finished retirement suppresses imports everywhere. Replaying cleanup needs this library's approval.
		lock, lockErr := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
		if lockErr != nil {
			return lockErr
		}
		defer lock.Close()
		access, _, readErr := readAccess(prefs)
		if readErr != nil || !access.Local && len(access.Providers) == 0 {
			return readErr
		}
		store, storeErr := db.StoreID(ctx)
		if storeErr != nil || store == "" || access.Store != store || access.Storage != storage {
			return storeErr
		}
		r.Pending = storage
		if err = db.QueueRetirement(ctx, r); err != nil {
			return err
		}
	}
	backup := filepath.Join(prefs.PrivateDir, "backups")
	if err = dotfiles.PublishRetirement(prefs.Config.Root, backup, r.Marker, r.ManagedPath, r.ManagedHash); err != nil {
		return fmt.Errorf("retired locally, retry cairn sync: %w", err)
	}
	return db.FinishRetirement(ctx, r)
}

const retiredSource = "source changed after retirement, review it and save a separate note to keep the edit"

func (r *refresh) applyRetirements(ctx context.Context, markers []models.Retirement) error {
	scope := models.StableID("retired", models.Scope{Project: r.workspace.Project}, "")
	var updates []models.Retirement
	for _, m := range markers {
		if r.workspace.Project != "" && m.ScopeID != scope {
			continue
		}
		if prior, done := r.comparisons.retired[m.ID]; done {
			merged, err := prior.Marker.Merge(m)
			if err != nil {
				return err
			}
			updates = append(updates, merged)
			prior.Marker = merged
			r.comparisons.retired[m.ID] = prior
			continue
		}
		current := r.byID[m.ID]
		record := repository.Retirement{Marker: m}
		r.comparisons.retired[m.ID] = record
		if current.ID != "" && !service.MatchesRetirement(m, current) {
			r.pending(
				repository.History{ID: m.ID, Channel: repository.PortableSource, Root: r.comparisons.cfg.Root},
				service.Comparison{
					Local:   current,
					Blocked: true,
					Reason:  "local edit differs from retirement, save a separate copy or retire this revision",
				},
			)
			continue
		}
		if !r.comparisons.preview {
			if err := r.db.Retire(ctx, record, current, false); err != nil {
				return err
			}
			delete(r.byID, m.ID)
			r.paths.Release(current.Entry)
			r.Retired++
		}
	}
	if !r.comparisons.preview && len(updates) > 0 {
		return r.db.RestoreMemories(ctx, nil, updates)
	}
	return ctx.Err()
}

func reconcileRetirements(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	manifest models.Manifest,
	retired map[string]repository.Retirement,
	publishMissing bool,
) error {
	if len(retired) == 0 {
		return ctx.Err()
	}
	replay := map[string]bool{}
	if publishMissing {
		for id := range retired {
			replay[id] = true
		}
	}
	for _, m := range manifest.Retired {
		current := retired[m.ID].Marker
		replay[m.ID] = current.Revision != m.Revision || !slices.Equal(current.Fingerprints, m.Fingerprints)
	}
	for _, entry := range manifest.Entries {
		replay[entry.ID] = entry.Kind == models.Note
	}
	plan := filesystem.NewPlan(prefs.Config.Root)
	for id, record := range retired {
		if record.Pending == "" {
			if !replay[id] {
				continue
			}
			var err error
			record.ManagedPath, record.ManagedHash, err = dotfiles.RetiredCopy(plan, manifest, record.Marker)
			if err != nil {
				continue
			}
		}
		if err := publishRetirement(ctx, prefs, db, record); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func retireCommand(open OpenStore) *cobra.Command {
	var revision int64
	var approval string
	var clearHistory, asJSON bool
	cmd := &cobra.Command{Use: "retire ID", Short: "Retire one owned memory from the library", Args: cobra.ExactArgs(1)}
	cmd.SilenceErrors, cmd.SilenceUsage = true, true
	f := cmd.Flags()
	f.Int64Var(&revision, "revision", 0, "expected private revision")
	f.StringVar(&approval, "approve", "", "code from this exact review")
	f.BoolVar(&clearHistory, "clear-history", false, "remove this machine’s retained revisions too")
	f.BoolVar(&asJSON, "json", false, "show a redacted review")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if f.Changed("revision") && revision < 1 {
			return exitError(report(cmd.ErrOrStderr(), errors.New("expected a positive revision")))
		}
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		p, err := PrepareRetirement(cmd.Context(), prefs, open, args[0], revision, clearHistory)
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if approval != "" {
			p.Code = approval
			if err = p.Apply(cmd.Context(), open); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			p.Retired = true
		}
		switch {
		case asJSON:
			err = writeJSON(cmd.OutOrStdout(), p)
		case approval == "":
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\nConfirm with --approve %s\n", p.Summary(), p.Code)
		default:
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Retired", p.ID)
		}
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	return cmd
}
