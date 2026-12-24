package cli

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// ErrPrivateEditKept means the reviewed file has not changed since the private edit.
var ErrPrivateEditKept = errors.New("source unchanged, kept your private edit")

var (
	errReviewedPath = errors.New(
		"a different file has this memory ID, use the original path or rename the new file",
	)
	errReviewedDeletion = errors.New("deleted locally, review with cairn conflicts using the same source flags")
)

func reviewedHistory(file string, n models.Memory) (repository.History, error) {
	name, err := filepath.Abs(file)
	if err != nil {
		return repository.History{}, errors.New("invalid reviewed path")
	}
	key := models.StableID(n.Source.Tool, n.Scope, name)
	return repository.History{Channel: repository.ReviewedFilePrefix + n.Source.Tool, Root: key, ID: n.ID}, nil
}

// A reviewed file's portable ID is derived from its basename. Once a
// private location is known, a different folder cannot claim that ID.
func fileHistory(ctx context.Context, db *repository.Notes, file string, n models.Memory) (repository.History, error) {
	h, err := reviewedHistory(file, n)
	if err != nil {
		return repository.History{}, err
	}
	history, err := db.SourceHistories(ctx, h.Channel, h.ID)
	if err != nil || len(history) == 0 {
		return h, err
	}
	for _, known := range history {
		if h.Root == known.Root {
			return known, nil
		}
	}
	return repository.History{}, errReviewedPath
}

// PrepareSelection checks the same file identity and deletion marker for
// terminal review, dry runs and scripted imports. Automatic sync never reads it.
func (w Workspace) PrepareSelection(
	ctx context.Context,
	db *repository.Notes,
	items []models.Artifact,
	ids []string,
	file string,
) (NoteReview, error) {
	if file == "" {
		return w.PrepareNotes(ctx, db, items, ids)
	}
	selected, err := service.Select(items, ids)
	if err != nil {
		return NoteReview{}, err
	}
	if len(selected) != 1 || len(selected[0].Files) != 1 {
		return NoteReview{}, errors.New("review one Markdown file at a time")
	}
	item := selected[0]
	n := models.Memory{Entry: item.Entry, Content: string(item.Files[0].Data)}
	h, err := fileHistory(ctx, db, file, n)
	if err != nil {
		return NoteReview{}, err
	}
	plan, err := w.PrepareNotes(ctx, db, items, ids)
	if h.Version == 0 {
		return plan, err
	}
	if _, conflict := errors.AsType[*service.PrivateImportConflictError](err); conflict {
		return NoteReview{}, explainFileConflict(ctx, db, h, n, err)
	}
	if err != nil {
		return NoteReview{}, err
	}
	if len(plan.Notes) > 0 {
		return NoteReview{}, errReviewedDeletion
	}
	return plan, nil
}

// A private edit alone is protected by import, but it is not an unresolved
// source change. Avoid directing the user to an empty conflict list.
func explainFileConflict(
	ctx context.Context,
	db *repository.Notes,
	h repository.History,
	n models.Memory,
	cause error,
) error {
	local, err := db.Get(ctx, n.ID)
	if err != nil {
		return err
	}
	c, err := service.CompareMemory(n, local, h.Agreement, "")
	if err != nil {
		return err
	}
	if c.Change == nil && c.Reason == "" {
		return ErrPrivateEditKept
	}
	return cause
}

// A reviewed excerpt is a one-time import. Its path is never persisted
// or rediscovered on launch. The user must supply it again to compare.
func (r *refresh) compareFile(ctx context.Context, prefs config.Settings, file ReviewedInput) error {
	w := Workspace{Tool: file.Tool, Project: file.Project}
	items, err := w.ReviewedFile(file.Path)
	if err != nil {
		return err
	}
	item := items[0]
	n := models.Memory{Entry: item.Entry, Content: string(item.Files[0].Data)}
	h, err := fileHistory(ctx, r.db, file.Path, n)
	if err != nil {
		return err
	}
	r.comparisons = newComparisons(nil, true, prefs)
	markers, err := knownRetirements(ctx, r.db, prefs.Config.Root)
	if err != nil {
		return err
	}
	if m, retired := markers[n.ID]; retired {
		r.compareRetired(h, m, n)
		if len(r.comparisons.pending) > 0 {
			r.comparisons.pending[0].file = file
		}
		return ctx.Err()
	}
	local := r.byID[n.ID]
	if local.ID == "" && h.Version == 0 {
		return errors.New("import this reviewed note first")
	}
	c, err := service.CompareMemory(n, local, h.Agreement, "")
	if err != nil {
		return err
	}
	switch {
	case r.paths[n.Path] != "" && r.paths[n.Path] != n.ID:
		c.Reason, c.Blocked = "path belongs to another memory", true
	case local.ID == "" && h.Agreement.Deleted > 0:
		// Explicitly reselecting an excerpt can restore even the original
		// bytes. An automatic refresh still honours the local deletion.
		c.Reason = "deleted locally"
	case c.Change != nil:
		c.Reason = "reviewed file changed"
	}
	c.Change = nil
	if c.Reason != "" {
		r.pending(h, c)
		r.comparisons.pending[0].file = file
	}
	return nil
}

type reviewedStore struct {
	*repository.Notes

	file string
}

func (s reviewedStore) Save(ctx context.Context, changes []service.Change) error {
	if len(changes) != 1 {
		return errors.New("review one Markdown file at a time")
	}
	n := changes[0].Memory
	h, err := reviewedHistory(s.file, n)
	if err != nil {
		return err
	}
	n.Revision = 0
	n.Updated = time.Time{}
	c, err := service.CompareMemory(n, models.Memory{}, service.Agreement{}, "")
	if err != nil {
		return err
	}
	c.Change = &changes[0]
	return s.CommitComparison(ctx, h, c)
}

// SaveSelection records an explicit file base and preserves the duplicate policy.
func (r NoteReview) SaveSelection(ctx context.Context, db *repository.Notes, file string, keep bool) error {
	var store service.Store = db
	if file != "" {
		store = reviewedStore{Notes: db, file: file}
	}
	markers, err := knownRetirements(ctx, db, r.root)
	if err != nil {
		return err
	}
	svc := service.NewMemories(store).WithRetirements(markers)
	if keep {
		return svc.ApplyImport(ctx, r.plan)
	}
	return svc.ApplyDistinct(ctx, r.plan)
}
