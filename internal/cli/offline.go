package cli

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const deliveryLock = "delivery.lock"

// ModuleMemory carries a verified module record and its currently selected recipients.
// Module is the binding/module pair. An empty Module identifies a writable local note.
type ModuleMemory struct {
	Note      models.Memory `json:"note"`
	Module    string        `json:"module,omitempty"`
	Providers []string      `json:"providers,omitempty"`
	Pending   bool          `json:"-"`
}

func (n ModuleMemory) key() string {
	if n.Module == "" {
		return n.Note.ID
	}
	return n.Module + "/" + n.Note.ID
}

// A publisher's paths are relative to its own manifest and never rewritten.
func (n ModuleMemory) fingerprint() (string, error) {
	if n.Module == "" {
		return service.Fingerprint(n.Note)
	}
	if n.Note.Validate() != nil || n.Note.Kind != models.Note || strings.TrimSpace(n.Note.Content) == "" {
		return "", errors.New("invalid module memory")
	}
	return digestJSON(n.Note), nil
}

// DeliveryStatus returns the last publication time and whether the latest
// successful handoff used a verified offline copy.
func DeliveryStatus(prefs config.Settings) (time.Time, bool) {
	a, _, _ := readAccess(prefs)
	var latest time.Time
	offline := false
	for _, provider := range a.Providers {
		receipt, _, _ := a.receipts(prefs, provider)
		if receipt.At.After(latest) {
			latest, offline = receipt.At, receipt.Offline
		}
	}
	return a.SyncedAt, offline
}

// An independent inspection database does not depend on the active library.
// Keep aliases under the same delivery guard as the configured database.
func deliverySettings(cfg config.Config) (config.Settings, error) {
	active, err := config.Load()
	if err != nil || active.Driver != cfg.Driver {
		return config.Settings{}, err
	}
	if active.Driver == config.SQLite && active.Database != cfg.Database {
		current, err := os.Stat(filepath.Clean(active.Database))
		if errors.Is(err, os.ErrNotExist) {
			return config.Settings{}, nil
		}
		target, statErr := os.Stat(filepath.Clean(cfg.Database))
		if cfg.ReadOnly && errors.Is(statErr, os.ErrNotExist) {
			return config.Settings{}, nil
		}
		if err != nil || statErr != nil {
			return config.Settings{}, errors.New("cannot identify the SQLite database")
		}
		if !os.SameFile(current, target) {
			return config.Settings{}, nil
		}
	}
	return config.ReadSettings("")
}

// GuardDelivery wires invalidation into all note-changing transactions. A
// failure between a commit and refresh must leave the previous revision blocked.
func GuardDelivery(open OpenStore) OpenStore {
	if open == nil {
		return nil
	}
	return func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		db, err := open(ctx, cfg)
		if err != nil || cfg.ReadOnly || db == nil || db.BeforeWrite != nil {
			return db, err
		}
		db.BeforeWrite = func(ctx context.Context, ids ...string) (repository.WriteGuard, error) {
			prefs, readErr := deliverySettings(cfg)
			if readErr != nil || prefs.PrivateDir == "" {
				return repository.WriteGuard{}, readErr
			}
			lock, lockErr := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
			if lockErr != nil {
				return repository.WriteGuard{}, lockErr
			}
			guard := repository.WriteGuard{Release: func() { _ = lock.Close() }}
			a, raw, readErr := readAccess(prefs)
			var active bool
			if len(a.Providers) > 0 {
				active, readErr = a.coversStore(ctx, prefs.Config, cfg, db)
			}
			if readErr != nil {
				guard.Release()
				return repository.WriteGuard{}, readErr
			}
			if active {
				guard.BeforeCommit = func() error { return a.invalidate(prefs, raw, []string{""}, ids) }
			}
			return guard, nil
		}
		return db, nil
	}
}

func (a *providerAccess) coversStore(
	ctx context.Context,
	active, writer config.Config,
	db *repository.Notes,
) (bool, error) {
	if active.Driver != writer.Driver {
		return false, nil
	}
	if active.Database == writer.Database {
		return true, nil
	}
	if writer.Driver == config.SQLite {
		// A copy shares the store UUID. Only aliases of the same file affect delivery.
		expected := a.File
		if expected == "" {
			var err error
			expected, err = filesystem.FileID(active.Database)
			if err != nil {
				return false, err
			}
		}
		path, err := filepath.Abs(writer.Database)
		if err != nil {
			return false, errors.New("cannot locate the SQLite database")
		}
		file, err := filesystem.FileID(path)
		return file == expected, err
	}
	store, err := db.StoreID(ctx)
	return a.Store == "" || a.Store == store, err
}

// InvalidateDelivery withdraws the affected entries before changing a module.
// With no IDs it withdraws the entire module.
func InvalidateDelivery(ctx context.Context, prefs config.Settings, module string, ids ...string) error {
	release, err := blockDelivery(ctx, prefs, []string{module}, ids)
	if err != nil {
		return err
	}
	release()
	return nil
}

// BeginModuleChange blocks publication until the caller releases the reservation
// after committing both the module and its local grant.
func BeginModuleChange(ctx context.Context, prefs config.Settings, modules ...string) (func(), error) {
	return blockDelivery(ctx, prefs, modules, nil)
}

// Reserve the old publication before writing a narrower module policy. The
// new epoch invalidates in-flight refreshes without approving a new revision.
func (c ModuleChange) withdraw(ctx context.Context, prefs config.Settings, sub *subscription) (func(), error) {
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
	if err != nil {
		return nil, err
	}
	release := func() { _ = lock.Close() }
	a, raw, err := readAccess(prefs)
	if err != nil || digestJSON(raw) != c.accessDigest {
		release()
		return nil, errors.New("module access changed, review again")
	}
	if len(a.Providers) == 0 {
		return release, nil
	}
	targets := sub.Choice.Providers
	if c.Action == shareModule {
		targets = c.Providers
	}
	approved := make(map[string]ModuleMemory, len(sub.Grant.Notes))
	for _, n := range sub.Grant.Notes {
		m := ModuleMemory{Note: n, Module: sub.key(), Providers: targets}
		approved[m.key()] = m
	}
	for key, cached := range a.Records {
		if cached.Module != sub.key() {
			continue
		}
		current, ok := approved[key]
		cached.Providers = slices.DeleteFunc(slices.Clone(cached.Providers), func(tool string) bool {
			return !ok || !a.approved(tool, current)
		})
		if len(cached.Providers) == 0 {
			delete(a.Records, key)
			delete(a.Notes, key)
		} else {
			a.Records[key] = cached
		}
	}
	if err = a.save(prefs, raw); err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func blockDelivery(ctx context.Context, prefs config.Settings, modules, ids []string) (func(), error) {
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
	if err != nil {
		return nil, err
	}
	release := func() { _ = lock.Close() }
	a, raw, err := readAccess(prefs)
	if err == nil {
		err = a.invalidate(prefs, raw, modules, ids)
	}
	if err != nil {
		release()
		return nil, err
	}
	return release, nil
}

func (a *providerAccess) invalidate(prefs config.Settings, raw []byte, modules, ids []string) error {
	if len(a.Providers) == 0 {
		return nil
	}
	changed := len(modules) > 0 && modules[0] != ""
	for key := range a.Notes {
		prefix, id := "", key
		if i := strings.LastIndexByte(key, '/'); i >= 0 {
			prefix, id = key[:i], key[i+1:]
		}
		if slices.Contains(modules, prefix) && (len(ids) == 0 || slices.Contains(ids, id)) {
			delete(a.Notes, key)
			delete(a.Records, key)
			changed = true
		}
	}
	if changed {
		return a.save(prefs, raw)
	}
	return nil
}

// save switches the permission generation and its copies in a single rename.
// The caller owns deliveryLock. Never put old revisions into file backups.
func (a *providerAccess) save(prefs config.Settings, prior []byte) error {
	a.SeparateSkills = true
	a.Epoch = uuid.NewString()
	data, err := json.Marshal(a)
	if err != nil {
		return errors.New("cannot encode private delivery state")
	}
	return filesystem.ReplacePrivate(prefs.PrivateDir, providerFile, data, prior)
}

// A read deadline leaves room inside the startup deadline for local validation.
// Cancellation and schema or authentication errors never select the offline path.
func (a *providerAccess) online(ctx context.Context, prefs config.Settings, open OpenStore) ([]ModuleMemory, error) {
	const probe = 950 * time.Millisecond
	live, cancel := context.WithTimeout(ctx, probe)
	defer cancel()
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(live, cfg)
	if err != nil {
		return nil, err
	}
	defer db.DB.Close()
	store, err := db.StoreID(live)
	if err != nil {
		return nil, err
	}
	if a.Store != "" && a.Store != store {
		a.Providers = nil
		a.Skills = nil
		return nil, nil
	}
	local, err := db.ListAll(live)
	if err != nil {
		return nil, err
	}
	records, err := deliveryModules(live, prefs, db)
	if err != nil {
		return nil, err
	}
	for _, n := range local {
		if a.Notes[n.ID] != "" {
			records = append(records, ModuleMemory{Note: n})
		}
	}
	return records, nil
}

func (a *providerAccess) offline(ctx context.Context, prefs config.Settings) ([]ModuleMemory, error) {
	records, err := deliveryModules(ctx, prefs, nil)
	if err != nil {
		return nil, err
	}
	for key, cached := range a.Records {
		if cached.Module == "" && cached.Note.ID == key {
			records = append(records, cached)
		}
	}
	slices.SortFunc(records, func(x, y ModuleMemory) int { return strings.Compare(x.key(), y.key()) })
	return records, ctx.Err()
}

// Once an online read observes a remote deletion or edit, the previous
// revision cannot return during a later outage.
func (a *providerAccess) prune(records []ModuleMemory) bool {
	live := map[string]bool{}
	for _, n := range records {
		hash, err := n.fingerprint()
		if err == nil && hash == a.Notes[n.key()] {
			live[n.key()] = true
		}
	}
	changed := len(a.Providers) == 0
	for id := range a.Notes {
		if !live[id] {
			delete(a.Notes, id)
			delete(a.Records, id)
			changed = true
		}
	}
	return changed
}
