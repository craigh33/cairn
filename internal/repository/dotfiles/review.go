package dotfiles

import (
	"context"
	"errors"
	"os"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ReviewImport classifies the entire selection before staging any changes.
// A conflict leaves the plan empty so the caller can present all decisions.
// The caller must release the returned plan when finished.
func ReviewImport(
	ctx context.Context,
	dir string,
	selected []models.Artifact,
	keep bool,
) (*filesystem.Plan, []service.PortableDecision, error) {
	plan := filesystem.NewPlan(dir)
	if err := plan.BindRoot(); err != nil {
		return nil, nil, err
	}
	decisions, err := planSelection(ctx, dir, plan, selected, keep)
	if err != nil {
		plan.Release()
		return nil, nil, err
	}
	return plan, decisions, nil
}

func planSelection(
	ctx context.Context,
	dir string,
	plan *filesystem.Plan,
	selected []models.Artifact,
	keep bool,
) ([]service.PortableDecision, error) {
	m, baseline, err := Load(plan)
	if err != nil {
		return nil, err
	}
	stored, err := importCandidates(ctx, dir, plan, m.Entries, selected)
	if err != nil {
		return nil, err
	}
	decisions := service.ComparePortable(stored, selected)
	var items []models.Artifact
	for i, d := range decisions {
		if d.Action == service.PortableConflict {
			return decisions, nil
		}
		if d.Action != service.PortableDuplicate || keep {
			items = append(items, selected[i])
		}
	}
	if len(items) > 0 {
		if err = stageImport(plan, items, m, baseline); err != nil {
			return nil, err
		}
	}
	return decisions, ctx.Err()
}

func importCandidates(
	ctx context.Context,
	dir string,
	plan *filesystem.Plan,
	entries []models.Entry,
	selected []models.Artifact,
) ([]models.Artifact, error) {
	type group struct {
		scope models.Scope
		kind  models.Kind
	}
	groups := make(map[group]bool)
	stored := make([]models.Artifact, 0, len(entries))
	for _, item := range selected {
		groups[group{item.Scope, item.Kind}] = true
		// An untracked destination is not permission to adopt it, even if identical.
		if plan.Exists(item.Path) {
			stored = append(stored, models.Artifact{Entry: models.Entry{Path: item.Path}})
		}
	}
	if len(entries) == 0 {
		return stored, ctx.Err()
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open checkout")
	}
	defer root.Close()
	for _, entry := range entries {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if !strings.HasPrefix(entry.Path, entry.Scope.Prefix()+"/") {
			return nil, errors.New("entry outside its scope")
		}
		item := models.Artifact{Entry: entry}
		// Reserve every ID and path, but only open content in the selected scopes.
		if groups[group{entry.Scope, entry.Kind}] {
			if candidate, readErr := readOne(ctx, plan, root, entry); readErr == nil {
				item = candidate
			}
		}
		stored = append(stored, item)
	}
	return stored, ctx.Err()
}
