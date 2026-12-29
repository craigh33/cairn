package cli

import (
	"context"
	"encoding/hex"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/service"
)

func isPin(ref string) bool {
	const sha1Size, sha256Size = 40, 64
	if len(ref) != sha1Size && len(ref) != sha256Size {
		return false
	}
	_, err := hex.DecodeString(ref)
	return err == nil
}

func afterModuleChange(ctx context.Context, prefs config.Settings, db *repository.Notes) error {
	if db != nil {
		if err := SyncAfterSave(ctx, prefs.Config, db); err != nil {
			return err
		}
	}
	_, err := reconcileModuleSkills(ctx, prefs, db)
	return err
}

type moduleSource struct{ repo, ref string }

func (s *subscription) source() moduleSource {
	repo := s.Plugin.Repo
	if strings.HasPrefix(repo, "local:") {
		repo = s.Grant.Folder
	}
	return moduleSource{repo, s.Plugin.Ref}
}

func refreshModules(ctx context.Context, prefs config.Settings, db *repository.Notes, r *SyncReport) error {
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		r.ModuleErrors++
		return ctx.Err()
	}
	for key, paths := range l.refreshSources(ctx, prefs, db, r) {
		if err = ctx.Err(); err != nil {
			return err
		}
		source, openErr := modules.Open(ctx, key.repo, key.ref)
		if openErr != nil {
			r.ModuleErrors++
			continue
		}
		for path, subs := range paths {
			if err = l.update(ctx, prefs, source, path, subs, db, r); err != nil {
				r.ModuleErrors++
			}
		}
		if err = source.Close(); err != nil {
			r.ModuleErrors++
		}
	}
	return ctx.Err()
}

func (l *moduleLibrary) refreshSources(
	ctx context.Context,
	prefs config.Settings,
	db *repository.Notes,
	r *SyncReport,
) map[moduleSource]map[string][]subscription {
	bySource := make(map[moduleSource]map[string][]subscription)
	for i := range l.items {
		s := &l.items[i]
		if !s.Choice.Enabled {
			continue
		}
		if s.mismatch {
			if err := l.retryRefresh(ctx, prefs, db, s); err != nil {
				r.ModuleErrors++
				continue
			}
		}
		if !s.trusted {
			r.ModuleReview++
			continue
		}
		r.Modules++
		if s.State.Paused || isPin(s.Plugin.Ref) || strings.HasPrefix(s.Plugin.Ref, "refs/tags/") {
			r.ModuleReview += len(s.State.Pending)
			continue
		}
		key := s.source()
		if bySource[key] == nil {
			bySource[key] = make(map[string][]subscription)
		}
		bySource[key][s.Plugin.Path] = append(bySource[key][s.Plugin.Path], *s)
	}
	return bySource
}

func (l *moduleLibrary) update(
	ctx context.Context,
	prefs config.Settings,
	source *modules.Source,
	path string,
	subs []subscription,
	db *repository.Notes,
	r *SyncReport,
) error {
	ids := make([]string, len(subs))
	for i, s := range subs {
		ids[i] = s.Choice.ID
	}
	snapshot, err := source.Read(ctx, path, ids)
	if err != nil {
		return err
	}
	byID := make(map[string]modules.Module, len(snapshot.Modules))
	for _, item := range snapshot.Modules {
		byID[item.ID] = item
	}
	var changes []subscription
	var updated int
	for _, s := range subs {
		item, found := byID[s.Choice.ID]
		if len(item.Warnings) > 0 {
			r.ModuleReview++
			r.ModuleWarnings += len(item.Warnings)
			if item.Rejected == nil {
				continue
			}
		}
		prior := s.State.Current
		// A sibling's new commit must not invalidate this module's approved copy.
		next := service.SelectModule(prior.Commit, item.Entries, s.Choice)
		next.Rejected = item.Rejected
		s.State.Refresh(next, snapshot.Ref != "" && !snapshot.IsAncestor(prior.Commit))
		s.State.Removed = !found
		r.ModuleReview += len(s.State.Pending)
		if digestJSON(s.State) == s.Grant.Digest {
			continue
		}
		for id, entry := range s.State.Current.Entries {
			if entry.Revision != prior.Entries[id].Revision {
				updated++
			}
		}
		s.State.Current.Commit = snapshot.Commit
		changes = append(changes, s)
	}
	if len(changes) == 0 {
		return nil
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "modules.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = l.save(ctx, prefs, db, changes); err != nil {
		return err
	}
	r.Updated += updated
	return nil
}
