package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const providerFile = "memory-sync.json"

// Authorizations and approved revisions belong to this machine, never the library.
type providerAccess struct {
	Storage    string            `json:"storage"`
	Providers  []string          `json:"providers"`
	Generation string            `json:"generation"`
	Notes      map[string]string `json:"notes"`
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
	data, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(providerFile)
	if err != nil || !found {
		return providerAccess{}, nil, err
	}
	var access providerAccess
	if json.Unmarshal(data, &access) != nil {
		return providerAccess{}, nil, errors.New("cannot read local memory sync settings")
	}
	key, err := syncStorage(prefs)
	if err != nil || key != access.Storage {
		return providerAccess{}, data, err
	}
	return access, data, nil
}

// SyncProviders lists locally authorized destinations. A restored library has none.
func SyncProviders(prefs config.Settings) []string {
	access, _, _ := readAccess(prefs)
	return access.Providers
}

// ProviderSyncEnabled reports whether automatic publication was approved locally.
func ProviderSyncEnabled(prefs config.Settings) bool { return len(SyncProviders(prefs)) > 0 }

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
	providers []string
	prefs     config.Settings
	hooks     *filesystem.Plan
	local     *filesystem.Plan
	portable  PortableSync
	storage   string
	prior     []byte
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
	p := ProviderPlan{providers: slices.Clone(tools), prefs: prefs, hooks: filesystem.NewPlan(home)}
	_, p.prior, err = readAccess(prefs)
	if err != nil {
		return ProviderPlan{}, err
	}
	if len(tools) > 0 {
		if err = p.prepareHooks(); err != nil {
			return ProviderPlan{}, err
		}
		p.portable, err = reviewPortable(ctx, prefs, open)
		if err != nil {
			return ProviderPlan{}, err
		}
	}
	// A clean machine can preview before it has a library to bind.
	if _, statErr := os.Stat(prefs.Config.Root); os.IsNotExist(statErr) {
		return p, nil
	}
	storage, err := syncStorage(prefs)
	if err != nil {
		return ProviderPlan{}, err
	}
	p.storage = storage
	access := providerAccess{Storage: storage, Providers: p.providers, Generation: uuid.NewString()}
	p.local, err = access.plan(prefs, p.portable.Notes, p.prior)
	return p, err
}

func reviewPortable(ctx context.Context, prefs config.Settings, open OpenStore) (PortableSync, error) {
	prefs.Config.ReadOnly = true
	db, openErr := open(ctx, prefs.Config)
	if openErr != nil {
		return PortableSync{}, openErr
	}
	defer db.DB.Close()
	return reviewedCopies(ctx, prefs, db)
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
	return PreparePortableSync(ctx, prefs, db, check.Conflicts)
}

func (p ProviderPlan) prepareHooks() error {
	for i, tool := range p.providers {
		if slices.Contains(p.providers[:i], tool) {
			return errors.New("choose each provider once")
		}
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

func (a providerAccess) plan(prefs config.Settings, notes []models.Memory, prior []byte) (*filesystem.Plan, error) {
	a.Notes = make(map[string]string, len(notes))
	for _, n := range notes {
		hash, err := service.Fingerprint(n)
		if err != nil {
			return nil, err
		}
		a.Notes[n.ID] = hash
	}
	data, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	plan := filesystem.NewPlan(prefs.PrivateDir)
	return plan, plan.Add(models.File{Path: providerFile, Data: data}, prior)
}

// Summary describes the receiving providers, their scope and publication policy.
func (p ProviderPlan) Summary() string {
	if len(p.providers) == 0 {
		return "Stop automatic copies and delivery on this machine. Existing .cairn copies and inactive startup hooks stay in place."
	}
	var b strings.Builder
	fmt.Fprintf(
		&b,
		"Sync to %s\nAll synced notes in every session, across projects.\n\n%d eligible memories · %d to copy · %d skipped\n%s\n\n",
		strings.Join(p.providers, ", "),
		len(p.portable.Notes),
		p.portable.Changed,
		p.portable.Skipped,
		p.prefs.Config.Root,
	)
	b.WriteString(
		"Save all eligible current and future memories in .cairn. Anyone with access to your dotfiles can read them. Cairn never pushes them to Git.\n\n",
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

// Apply rechecks the reviewed library before creating any provider connection.
func (p ProviderPlan) Apply(ctx context.Context, open OpenStore) error {
	if p.local == nil {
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
	_, raw, err := readAccess(prefs)
	if err != nil {
		return err
	}
	if key != p.storage || !bytes.Equal(p.prior, raw) || prefs.StorageID() != p.prefs.StorageID() ||
		!slices.Equal(prefs.Enabled(), p.prefs.Enabled()) {
		return errors.New("memory settings changed, review again")
	}
	if len(p.providers) > 0 {
		db, openErr := open(ctx, prefs.Config)
		if openErr != nil {
			return openErr
		}
		defer db.DB.Close()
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
	}
	if current, readErr := syncStorage(prefs); readErr != nil || key != current {
		return errors.New("library changed, review again")
	}
	return applyPlan(p.local)
}

func publishMemories(ctx context.Context, prefs config.Settings, db *repository.Notes, r *SyncReport) error {
	access, prior, err := readAccess(prefs)
	if err != nil || len(access.Providers) == 0 {
		return err
	}
	batch, err := PreparePortableSync(ctx, prefs, db, r.Conflicts)
	if err != nil {
		return err
	}
	return access.publish(ctx, prefs, db, r, batch, prior)
}

// SyncAfterSave updates portable copies immediately when the local user has opted in.
func SyncAfterSave(ctx context.Context, cfg config.Config, db *repository.Notes) error {
	prefs, err := config.ReadSettings("")
	if err != nil || cfg != prefs.Config {
		return ctx.Err()
	}
	access, prior, err := readAccess(prefs)
	if err != nil || len(access.Providers) == 0 {
		return err
	}
	batch, err := reviewedCopies(ctx, prefs, db)
	if err != nil {
		return err
	}
	return access.publish(ctx, prefs, db, &SyncReport{}, batch, prior)
}

func (a providerAccess) publish(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	r *SyncReport,
	batch PortableSync,
	prior []byte,
) error {
	local, err := a.plan(prefs, batch.Notes, prior)
	if err != nil {
		return err
	}
	if _, current, readErr := readAccess(prefs); readErr != nil || !bytes.Equal(current, prior) {
		return errors.New("memory sync changed, refresh again")
	}
	if err = batch.Apply(ctx, db); err != nil {
		return err
	}
	if err = applyPlan(local); err != nil {
		return err
	}
	r.Published = batch.Changed
	r.Withheld = batch.Skipped
	return nil
}

func syncDestinations(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	to string,
	apply, jsonOut bool,
	out io.Writer,
) error {
	if to == "" || jsonOut {
		return errors.New("use --to PROVIDERS and optionally --apply without --json")
	}
	var tools []string
	if to != "none" {
		tools = strings.Split(to, ",")
	}
	if len(tools) > 0 && apply {
		if _, err := syncMemories(ctx, prefs, open, nil, false); err != nil {
			return err
		}
	}
	p, err := PrepareProviderSync(ctx, prefs, open, tools)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintln(out, p.Summary()); err != nil {
		return err
	}
	if !apply {
		_, err = fmt.Fprintln(out, "Preview only. Counts cover indexed notes. --apply refreshes sources before saving.")
		return err
	}
	if err = p.Apply(ctx, open); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Saved local sync settings.")
	return err
}
