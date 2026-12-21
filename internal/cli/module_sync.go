package cli

import (
	"context"
	"encoding/hex"
	"slices"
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
		if err := publishMemories(ctx, prefs, db, &SyncReport{}); err != nil {
			return err
		}
	}
	_, err := reconcileModuleSkills(ctx, prefs, db)
	return err
}

type moduleSource struct{ repo, ref, path string }

func (s *subscription) source() moduleSource {
	repo := s.Plugin.Repo
	if strings.HasPrefix(repo, "local:") {
		repo = s.Grant.Folder
	}
	return moduleSource{repo, s.Plugin.Ref, s.Plugin.Path}
}

func refreshModules(ctx context.Context, prefs config.Settings, db *repository.Notes, r *SyncReport) error {
	l, err := loadModules(ctx, prefs, db)
	if err != nil {
		r.ModuleErrors++
		return ctx.Err()
	}
	bySource := make(map[moduleSource][]subscription)
	for _, s := range l.items {
		if !s.Choice.Enabled {
			continue
		}
		if !s.trusted {
			r.ModuleReview++
			continue
		}
		r.Modules++
		if s.State.Paused || isPin(s.Plugin.Ref) {
			r.ModuleReview += len(s.State.Pending)
			continue
		}
		key := s.source()
		bySource[key] = append(bySource[key], s)
	}
	for source, subs := range bySource {
		if err = ctx.Err(); err != nil {
			return err
		}
		if err = source.update(ctx, prefs, l, subs, db, r); err != nil {
			r.ModuleErrors++
		}
	}
	return ctx.Err()
}

func (src moduleSource) update(
	ctx context.Context,
	prefs config.Settings,
	l moduleLibrary,
	subs []subscription,
	db *repository.Notes,
	r *SyncReport,
) error {
	var ids []string
	for _, s := range subs {
		if !slices.Contains(ids, s.Choice.ID) {
			ids = append(ids, s.Choice.ID)
		}
	}
	snapshot, err := modules.Fetch(ctx, src.repo, src.ref, src.path, ids)
	if err != nil {
		return err
	}
	var changes []subscription
	for _, s := range subs {
		idx := slices.IndexFunc(snapshot.Modules, func(m modules.Module) bool { return m.ID == s.Choice.ID })
		if idx < 0 {
			r.ModuleErrors++
			continue
		}
		item := snapshot.Modules[idx]
		if len(item.Warnings) > 0 {
			r.ModuleErrors++
			if len(item.Entries) == 0 {
				continue
			}
		}
		prior := s.State.Current.Commit
		next := service.SelectModule(snapshot.Commit, item.Entries, s.Choice)
		s.State.Refresh(next, snapshot.Ref != "" && !snapshot.IsAncestor(prior))
		r.ModuleReview += len(s.State.Pending)
		if digestJSON(s.State) != s.Grant.Digest {
			changes = append(changes, s)
		}
	}
	if len(changes) == 0 {
		return nil
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "modules.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	return l.save(ctx, prefs, db, changes)
}
