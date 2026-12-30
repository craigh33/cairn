package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const moduleManifest = "cairn.json"

func (l *moduleLibrary) find(key string) *subscription {
	idx := slices.IndexFunc(l.items, func(s subscription) bool { return s.key() == key })
	if idx < 0 {
		return nil
	}
	return &l.items[idx]
}

func (l *moduleLibrary) writeManifest(prefs config.Settings) error {
	if err := l.manifest.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(l.manifest, "", "  ")
	if err != nil {
		return err
	}
	file := models.File{Path: moduleManifest, Data: append(data, '\n')}
	if l.pin != nil {
		return l.pin.manifest.Add(file, l.baseline)
	}
	plan := filesystem.NewPlan(prefs.Config.Root)
	if err = plan.Add(file, l.baseline); err != nil {
		return err
	}
	if err = applyPlan(plan); err != nil {
		return err
	}
	l.baseline = file.Data
	return nil
}

func (l *moduleLibrary) verifyBindings(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	subs []subscription,
	previousPin string,
) error {
	id, err := db.StoreID(ctx)
	if err != nil || id == "" {
		return errors.New("refresh this library before connecting a module")
	}
	storage, err := syncStorage(prefs)
	if err != nil {
		return err
	}
	l.storage, l.store = storage, id
	stored, err := db.Modules(ctx, l.storage)
	if err != nil {
		return err
	}
	versions := make(map[string]int64, len(stored))
	for _, row := range stored {
		versions[row.Binding+"/"+row.Module] = row.Version
	}
	for i, sub := range subs {
		key := sub.key()
		old := l.find(key)
		if old != nil && old.Version > 0 && !old.acceptsBinding(sub, previousPin) {
			return errors.New("module binding changed, review again")
		}
		if versions[key] == sub.Version {
			continue
		}
		if old != nil {
			return errors.New("private module changed, review again")
		}
		raw, found, grantErr := filesystem.NewPlan(prefs.PrivateDir).Read(l.grantFile(key))
		var prior moduleGrant
		if grantErr != nil || !found || json.Unmarshal(raw, &prior) != nil || prior.Store != "" {
			return errors.New("restore the previous declaration before reconnecting or choose a new alias")
		}
		subs[i].Version = versions[key]
	}
	return nil
}

// Authorise only after validation and the SQL write. A failed final publication
// leaves an unmatched digest, so neither an old checkout nor a partial grant wins.
func (l *moduleLibrary) save(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	subs []subscription,
) error {
	if len(subs) == 0 {
		return nil
	}
	keys := make([]string, len(subs))
	for i, sub := range subs {
		keys[i] = sub.key()
	}
	release, err := BeginModuleChange(ctx, prefs, keys...)
	if err != nil {
		return err
	}
	defer release()
	_, current, err := dotfiles.Load(filesystem.NewPlan(prefs.Config.Root))
	if err != nil || !bytes.Equal(current, l.baseline) {
		return errors.New("module configuration changed, refresh again")
	}
	local := filesystem.NewPlan(prefs.PrivateDir)
	records := make([]repository.ModuleRecord, 0, len(subs))
	var receipts []string
	for _, sub := range subs {
		data, marshalErr := json.Marshal(sub.State)
		if marshalErr != nil {
			return marshalErr
		}
		grant := moduleGrant{
			Store:   l.store,
			Binding: sub.binding(),
			Policy:  sub.policy(),
			Folder:  sub.Grant.Folder,
			Digest:  digestJSON(sub.State),
			Notes:   sub.approvedNotes(),
		}
		if sub.trusted && sub.bound && sub.Choice.Enabled && grant.Policy == sub.Grant.Policy {
			receipt, stageErr := l.stageRefresh(prefs, local, sub, grant)
			if stageErr != nil {
				return stageErr
			}
			receipts = append(receipts, receipt)
		} else if err = stageModuleGrant(local, l.grantFile(sub.key()), grant); err != nil {
			return err
		}
		record := repository.ModuleRecord{
			Binding: sub.Plugin.ID, Module: sub.Choice.ID, Version: sub.Version, Snapshot: string(data),
			Stream: sub.historyStream(l.storage), Restore: sub.restore,
		}
		if prior := l.find(sub.key()); prior != nil && prior.bound {
			record.Previous = prior.snapshot
		}
		records = append(records, record)
	}
	if l.pin != nil {
		return l.publishPin(ctx, prefs, db, records, local)
	}
	if err = db.SaveModules(ctx, l.storage, records); err != nil {
		return err
	}
	return publishGrants(prefs, local, receipts...)
}

func publishGrants(prefs config.Settings, local *filesystem.Plan, receipts ...string) error {
	if err := applyPlan(local); err != nil || len(receipts) == 0 {
		return err
	}
	root, err := os.OpenRoot(prefs.PrivateDir)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, name := range receipts {
		if err = root.Remove(name); err != nil {
			return err
		}
	}
	return nil
}

// The original recipients and skills bound the permissions allowed on retry.
type refreshReceipt struct {
	Digest    string   `json:"digest"`
	Providers []string `json:"providers"`
	Skills    bool     `json:"skills"`
}

func (l *moduleLibrary) stageRefresh(
	prefs config.Settings, local *filesystem.Plan, sub subscription, grant moduleGrant,
) (string, error) {
	path := l.grantFile(sub.key())
	raw, found, err := local.Read(path)
	var prior moduleGrant
	if err != nil || !found || json.Unmarshal(raw, &prior) != nil || digestJSON(prior) != digestJSON(sub.Grant) {
		return "", errors.New("module approval changed, refresh again")
	}
	data, err := json.Marshal(grant)
	if err != nil {
		return "", err
	}
	if err = local.Add(models.File{Path: path, Data: data}, raw); err != nil {
		return "", err
	}
	name := "refresh-" + digestJSON(path)
	old, _, err := local.ReadLimit(name, setupFileLimit)
	if err != nil {
		return "", err
	}
	if sub.mismatch {
		var receipt refreshReceipt
		if json.Unmarshal(old, &receipt) != nil || sub.Choice.Skills && !receipt.Skills ||
			!slices.Equal(sub.Choice.Providers, receipt.Providers) &&
				!reduction(receipt.Providers, sub.Choice.Providers) {
			return "", errors.New("module permissions changed, review again")
		}
		sub.Choice.Providers, sub.Choice.Skills = receipt.Providers, receipt.Skills
		prior.Policy = sub.policy()
		if receipt.Digest != digestJSON([]any{path, prior, sub.Version, grant.Digest}) {
			return "", errors.New("module changed, review again")
		}
		return name, nil
	}
	receipt, err := json.Marshal(refreshReceipt{
		Digest:    digestJSON([]any{path, prior, sub.Version + 1, grant.Digest}),
		Providers: sub.Choice.Providers,
		Skills:    sub.Choice.Skills,
	})
	if err != nil {
		return "", err
	}
	return name, filesystem.ReplacePrivate(prefs.PrivateDir, name, receipt, old)
}

func (l *moduleLibrary) retryRefresh(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	item *subscription,
) error {
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "modules.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	release, err := BeginModuleChange(ctx, prefs, item.key())
	if err != nil {
		return err
	}
	defer release()
	current, err := loadModules(ctx, prefs, db)
	if err != nil || current.storage != l.storage || current.store != l.store ||
		!bytes.Equal(current.baseline, l.baseline) {
		return errors.New("module configuration changed, refresh again")
	}
	sub := current.find(item.key())
	if sub == nil || !sub.mismatch || !sub.Choice.Enabled {
		return errors.New("module approval changed, refresh again")
	}
	local := filesystem.NewPlan(prefs.PrivateDir)
	grant := sub.Grant
	grant.Digest, grant.Notes = digestJSON(sub.State), sub.approvedNotes()
	name, err := current.stageRefresh(prefs, local, *sub, grant)
	if err != nil {
		return err
	}
	if err = publishGrants(prefs, local, name); err != nil {
		return err
	}
	sub.Grant, sub.trusted = grant, true
	sub.verify(current.store, repository.ModuleRecord{Version: sub.Version, Snapshot: sub.snapshot})
	*item = *sub
	return nil
}

func stageModuleGrant(plan *filesystem.Plan, path string, grant moduleGrant) error {
	prev, _, err := plan.Read(path)
	if err != nil {
		return err
	}
	data, err := json.Marshal(grant)
	if err != nil {
		return err
	}
	return plan.Add(models.File{Path: path, Data: data}, prev)
}

// ModuleInfo describes the writable library or a subscription without exposing paths or note content.
type ModuleInfo struct {
	Ref             string                 `json:"-"`
	LocalSnapshot   bool                   `json:"local_snapshot,omitempty"`
	CanRollback     bool                   `json:"-"`
	PendingBase     map[string]models.Kind `json:"-"`
	Writable        bool                   `json:"writable,omitempty"`
	Portable        int                    `json:"portable,omitempty"`
	Automatic       bool                   `json:"automatic,omitempty"`
	Key             string                 `json:"key"`
	Commit          string                 `json:"commit,omitempty"`
	ConfiguredPin   string                 `json:"configured_pin,omitempty"`
	Removed         bool                   `json:"removed,omitempty"`
	Status          string                 `json:"status"`
	Memories        int                    `json:"memories"`
	Archived        int                    `json:"-"`
	Pending         []string               `json:"pending,omitempty"`
	AwaitingRepair  []string               `json:"awaiting_repair,omitempty"`
	Excluded        []string               `json:"excluded,omitempty"`
	ReviewRevisions bool                   `json:"review_revisions,omitempty"`
	Providers       []string               `json:"providers,omitempty"`
	Skills          bool                   `json:"skills,omitempty"`
	SkillCount      int                    `json:"skill_count,omitempty"`
}

// HasMemoryRevision reports whether a commit or local rollback supplies memories
// whose revision policy can be reviewed.
func (i ModuleInfo) HasMemoryRevision() bool {
	return i.Memories > 0 && (i.Commit != "" || i.LocalSnapshot)
}

// A configured pin is inactive when the local snapshot cannot be reproduced at that commit.
func (s *subscription) inactivePin(v service.ModuleVersion) string {
	if s.trusted && isPin(s.Plugin.Ref) && (v.LocalSnapshot || !strings.EqualFold(v.Commit, s.Plugin.Ref)) {
		return s.Plugin.Ref
	}
	return ""
}

func (s *subscription) info() ModuleInfo {
	i := ModuleInfo{Key: s.key(), Status: "enabled", Providers: s.Choice.Providers, Skills: s.Choice.Skills}
	i.ConfiguredPin = s.inactivePin(s.State.Current)
	switch {
	case !s.Choice.Enabled:
		i.Status = "disabled"
	case !s.trusted:
		i.Status = "review source"
	case s.State.Paused || i.ConfiguredPin != "":
		i.Status = "paused"
	case len(s.State.Pending) > 0:
		i.Status = "needs review"
	case strings.HasPrefix(s.Plugin.Ref, "refs/tags/") || isPin(s.Plugin.Ref):
		i.Status = "pinned"
	}
	if !s.trusted {
		return i
	}
	i.ReviewRevisions = s.State.ReviewRevisions
	i.Ref = s.Plugin.Ref
	i.CanRollback = s.State.Previous != nil
	i.LocalSnapshot = s.State.Current.LocalSnapshot
	if !i.LocalSnapshot {
		i.Commit = s.State.Current.Commit
	}
	i.Removed = s.State.Removed
	for id, excluded := range s.State.Excluded {
		if excluded {
			i.Excluded = append(i.Excluded, id)
		}
	}
	slices.Sort(i.Excluded)
	for id, v := range s.State.Current.Entries {
		if s.State.Excluded[id] {
			continue
		}
		switch v.Kind {
		case models.Note:
			i.Memories++
			if _, pending := s.State.Pending[id]; !pending && s.State.Current.ReviewAfterRepair[id] {
				i.AwaitingRepair = append(i.AwaitingRepair, id)
			}
		case models.Bundle:
			i.SkillCount++
		case models.Conditional, models.Guidance:
			continue
		}
	}
	slices.Sort(i.AwaitingRepair)
	if len(s.State.Pending) > 0 {
		i.PendingBase = make(map[string]models.Kind, len(s.State.Pending))
		for id := range s.State.Pending {
			i.Pending = append(i.Pending, id)
			i.PendingBase[id] = s.State.Current.Entries[id].Kind
		}
		slices.Sort(i.Pending)
	}
	return i
}

// ActiveMemories counts memories outside the archive, excluding expired and held notes.
func (i ModuleInfo) ActiveMemories() int {
	return i.Memories - i.Archived
}

// Summary reports effective availability, separately from actual provider delivery.
func (i ModuleInfo) Summary() string {
	if i.Writable {
		mode := "manual"
		if i.Automatic {
			mode = "auto"
		}
		if i.Status == "offline" {
			return fmt.Sprintf("local · database offline · %d in .cairn · %s", i.Portable, mode)
		}
		noun := "notes"
		if i.Memories == 1 {
			noun = "note"
		}
		return fmt.Sprintf("local · writable · %d %s · %d in .cairn · %s", i.Memories, noun, i.Portable, mode)
	}
	to := strings.Join(i.Providers, ", ")
	if to == "" {
		to = "private"
	}
	text := fmt.Sprintf(
		"%s · %s · %d notes · %s · %d pending",
		i.Key,
		i.Status,
		i.Memories,
		to,
		len(i.Pending)+len(i.AwaitingRepair),
	)
	if len(i.AwaitingRepair) > 0 {
		text += " · Awaiting source repair " + strings.Join(i.AwaitingRepair, ", ")
	}
	if i.Removed {
		text += " · Removed upstream"
	}
	if i.ConfiguredPin != "" {
		text += " · Local rollback · Configured pin " + i.ConfiguredPin
	}
	if len(i.Excluded) > 0 {
		text += fmt.Sprintf(" · %d excluded", len(i.Excluded))
	}
	if i.HasMemoryRevision() {
		if i.ReviewRevisions {
			return text + " · Review each memory revision"
		}
		return text + " · Automatic compatible memory updates"
	}
	return text
}

// Modules lists the built-in local library first, followed by declared subscriptions.
func Modules(ctx context.Context, prefs config.Settings, open OpenStore) ([]ModuleInfo, error) {
	cfg := prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err == nil {
		defer db.DB.Close()
	} else if !errors.Is(err, repository.ErrDatabaseUnavailable) {
		return nil, err
	}
	return moduleInventory(ctx, prefs, db)
}

func moduleInventory(ctx context.Context, prefs config.Settings, db *repository.Notes) ([]ModuleInfo, error) {
	lib, err := loadModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	local := ModuleInfo{Key: LocalModule, Writable: true, Status: "writable"}
	local.Providers, _, local.Automatic = SyncSettings(prefs)
	for _, entry := range lib.manifest.Entries {
		switch entry.Kind {
		case models.Note:
			if _, readErr := dotfiles.ReadEntry(ctx, prefs.Config.Root, entry); readErr == nil {
				local.Portable++
			}
		case models.Bundle:
			local.Skills = true
			local.SkillCount++
		case models.Guidance, models.Conditional:
			continue
		}
	}
	if db == nil {
		local.Status = "offline"
	} else {
		notes, listErr := db.ListAll(ctx)
		if listErr != nil {
			return nil, listErr
		}
		local.Memories = len(notes)
		prefs.Config.ReadOnly = true
		for _, status := range MemoryExpiries(ctx, prefs, notes) {
			if status.Withheld {
				local.Archived++
			}
		}
	}
	result := []ModuleInfo{local}
	for _, s := range lib.items {
		info := s.info()
		if db == nil && s.trusted {
			info.Memories = len(s.Grant.Notes)
		}
		result = append(result, info)
	}
	return result, ctx.Err()
}
