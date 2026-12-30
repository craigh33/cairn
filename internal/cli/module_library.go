package cli

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// A declaration is portable. Its approval, accepted version and local path are not.
type subscription struct {
	Plugin   models.Plugin
	Choice   models.ModuleSelection
	Grant    moduleGrant
	State    service.ModuleState
	Version  int64
	bound    bool
	trusted  bool
	grantErr error
	mismatch bool
	resuming bool
	snapshot string
	restore  *repository.Revision
}

type moduleGrant struct {
	Store   string          `json:"store"`
	Binding string          `json:"binding"`
	Policy  string          `json:"policy"`
	Digest  string          `json:"digest"`
	Folder  string          `json:"folder"`
	Notes   []models.Memory `json:"notes"`
}

func (s *subscription) key() string { return s.Plugin.ID + "/" + s.Choice.ID }

func digestJSON(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func (s *subscription) policy() string {
	p := s.Plugin
	p.Modules = []models.ModuleSelection{s.Choice}
	return digestJSON(p)
}

func (s *subscription) binding() string {
	return digestJSON([]string{s.key(), s.Plugin.Repo, s.Plugin.Path, s.Plugin.Ref, s.Grant.Folder})
}

// Reviewed pin advances keep the original history binding. Grants always use the current pin.
func (s *subscription) historyStream(storage string) string {
	first := *s
	first.Plugin.Ref = cmp.Or(s.State.HistoryRef, s.Plugin.Ref)
	return digestJSON([]string{storage, first.binding()})
}

type moduleLibrary struct {
	manifest       models.Manifest
	pin            *pinReceipt
	baseline       []byte
	storage, store string
	items          []subscription
}

func (l *moduleLibrary) grantFile(key string) string {
	return "modules/" + l.storage + "/" + key + ".json"
}

func loadModules(ctx context.Context, prefs config.Settings, db *repository.Notes) (moduleLibrary, error) {
	var l moduleLibrary
	var err error
	l.manifest, l.baseline, err = dotfiles.Load(filesystem.NewPlan(prefs.Config.Root))
	if err != nil || len(l.manifest.Plugins) == 0 {
		return l, err
	}
	l.storage, err = syncStorage(prefs)
	if err != nil {
		return l, err
	}
	records := map[string]repository.ModuleRecord{}
	if db != nil {
		l.store, err = db.StoreID(ctx)
		if err != nil {
			return l, err
		}
		stored, readErr := db.Modules(ctx, l.storage)
		if readErr != nil {
			return l, readErr
		}
		for _, r := range stored {
			records[r.Binding+"/"+r.Module] = r
		}
	}
	local := filesystem.NewPlan(prefs.PrivateDir)
	for _, p := range l.manifest.Plugins {
		for _, c := range p.Modules {
			sub := subscription{Plugin: p, Choice: c}
			sub.loadGrant(local, l.grantFile(sub.key()))
			if db != nil {
				sub.verify(l.store, records[sub.key()])
			}
			l.items = append(l.items, sub)
		}
	}
	return l, ctx.Err()
}

func (s *subscription) approvedNotes() []models.Memory {
	var notes []models.Memory
	for id := range s.State.Current.Entries {
		n, ok := s.State.Memory(id)
		if ok && !s.State.MemoryPending(id) && portableCandidate(n) {
			notes = append(notes, n)
		}
	}
	slices.SortFunc(notes, func(a, b models.Memory) int { return strings.Compare(a.ID, b.ID) })
	return notes
}

func deliveryModules(ctx context.Context, prefs config.Settings, db *repository.Notes) ([]ModuleMemory, error) {
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	var result []ModuleMemory
	if db == nil {
		a, _, readErr := readAccess(prefs)
		// Old offline grants can contain notes awaiting source repair. Only
		// a publication checked against the database can restore delivery.
		if readErr != nil || !a.ModulesChecked {
			return nil, readErr
		}
		l.store = a.Store
	}
	for _, sub := range l.items {
		if !sub.trusted || sub.Grant.Store != l.store || !sub.Choice.Enabled || len(sub.Choice.Providers) == 0 {
			continue
		}
		notes := sub.Grant.Notes
		if db != nil {
			notes = sub.approvedNotes()
		}
		for _, n := range notes {
			result = append(result, ModuleMemory{Note: n, Module: sub.key(), Providers: sub.Choice.Providers})
		}
	}
	return result, nil
}

var errCorrectionMissing = errors.New("no such local correction")

// ModuleCorrection returns an explicitly selected correction as an independent portable note.
func ModuleCorrection(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	key string,
) (models.Memory, error) {
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return models.Memory{}, err
	}
	for _, s := range l.items {
		id := strings.TrimPrefix(key, s.key()+"/")
		if id == key {
			continue
		}
		if s.grantErr != nil {
			return models.Memory{}, s.grantErr
		}
		if !s.trusted || s.State.Overrides[id] == "" {
			continue
		}
		if n, ok := s.State.Memory(id); ok {
			return detachedMemory(key, n), nil
		}
	}
	return models.Memory{}, errCorrectionMissing
}

func detachedMemory(key string, n models.Memory) models.Memory {
	n.ID = models.StableID("module", n.Scope, key)
	n.Path = n.Scope.Prefix() + "/notes/" + n.ID + ".md"
	ext := map[string]string{}
	maps.Copy(ext, n.Extensions)
	ext["cairn.module"] = key
	n.Extensions = ext
	return n
}

// LibraryModules resolves enabled, trusted subscriptions for the user's private view.
// Pending edits are visible here but withheld from startup delivery.
func LibraryModules(ctx context.Context, prefs config.Settings, db *repository.Notes) ([]ModuleMemory, error) {
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	return l.memories(), ctx.Err()
}

func (l *moduleLibrary) memories() []ModuleMemory {
	var items []ModuleMemory
	for _, s := range l.items {
		if !s.trusted || !s.Choice.Enabled {
			continue
		}
		for id := range s.State.Current.Entries {
			n, ok := s.State.Memory(id)
			if !ok {
				continue
			}
			pending := s.State.MemoryPending(id)
			items = append(
				items,
				ModuleMemory{Note: n, Module: s.key(), Providers: s.Choice.Providers, Pending: pending},
			)
		}
	}
	slices.SortFunc(items, func(a, b ModuleMemory) int { return strings.Compare(a.key(), b.key()) })
	return items
}

// Qualified returns a display-only memory whose ID cannot collide with local IDs.
func (n ModuleMemory) Qualified() models.Memory {
	item := n.Note
	item.ID = n.key()
	return item
}

// Project recall has no reliable caller identity. Require approval from every
// enabled project client before including a module result.
func projectModules(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	scope models.Scope, action string,
) []models.Memory {
	if action != cmdSearch {
		return nil
	}
	access, _, err := readAccess(prefs)
	if err != nil {
		return nil
	}
	candidates, err := deliveryModules(ctx, prefs, db)
	if err != nil {
		return nil
	}
	var notes []models.Memory
	for _, n := range candidates {
		if !eligibleMemory(n.Note, scope) {
			continue
		}
		allowed := true
		for _, tool := range service.ProjectAgents() {
			if slices.Contains(prefs.Portable.Providers, tool) &&
				(!slices.Contains(access.Providers, tool) || !access.approved(tool, n)) {
				allowed = false
			}
		}
		if allowed {
			notes = append(notes, n.Qualified())
		}
	}
	return notes
}

func (s *subscription) verify(store string, r repository.ModuleRecord) {
	s.Version = r.Version
	s.snapshot = r.Snapshot
	loaded := store != "" && store == s.Grant.Store && r.Version > 0 &&
		(s.trusted || s.Grant.Binding == s.binding()) &&
		json.Unmarshal([]byte(r.Snapshot), &s.State) == nil
	s.bound = loaded && digestJSON(s.State) == s.Grant.Digest
	s.mismatch = loaded && s.trusted && !s.bound
	s.trusted = s.trusted && s.bound
	// Skills can be withdrawn without touching the database. Drop the old
	// selection before comparing the next refresh with the accepted notes.
	if !s.trusted || s.Choice.Skills {
		return
	}
	for _, changes := range []map[string]service.ModuleEntry{s.State.Pending, s.State.ExcludedChanges} {
		for id, entry := range changes {
			base := s.State.Current.Entries[id].Kind
			switch {
			case base == models.Note && entry.Kind == models.Bundle:
				changes[id] = service.ModuleEntry{Entry: models.Entry{ID: id}}
			case entry.Kind == models.Bundle || entry.Kind == "" && base == models.Bundle:
				delete(changes, id)
			}
		}
	}
	maps.DeleteFunc(s.State.Current.Entries, func(_ string, item service.ModuleEntry) bool {
		return item.Kind == models.Bundle
	})
}

func (s *subscription) loadGrant(local *filesystem.Plan, path string) {
	raw, found, err := local.Read(path)
	s.grantErr = err
	if err == nil && found && json.Unmarshal(raw, &s.Grant) == nil {
		s.trusted = s.Grant.Store != "" && s.Grant.Policy == s.policy() &&
			(s.Grant.Binding == "" || s.Grant.Binding == s.binding())
	}
}
