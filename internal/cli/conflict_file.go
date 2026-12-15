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

func reviewedHistory(file string, n models.Memory) (repository.History, error) {
	name, err := filepath.Abs(file)
	if err != nil {
		return repository.History{}, errors.New("invalid reviewed path")
	}
	key := models.StableID(n.Source.Tool, n.Scope, name)
	return repository.History{Channel: "file-" + n.Source.Tool, Root: key, ID: n.ID}, nil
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
	h, err := reviewedHistory(file.Path, n)
	if err != nil {
		return err
	}
	history, err := r.db.Histories(ctx)
	if err != nil {
		return err
	}
	r.comparisons = newComparisons(history, true, prefs)
	if known, ok := r.comparisons.history[sourceKey{h.Channel, h.Root, h.ID}]; ok {
		h = known
	}
	local := r.byID[n.ID]
	if local.ID == "" && h.Version == 0 {
		return errors.New("import this reviewed note first")
	}
	c, err := service.CompareMemory(n, local, h.Agreement, "")
	if err != nil {
		return err
	}
	if c.Change != nil {
		c.Reason = "reviewed file changed"
		c.Change = nil
	}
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
	svc := service.NewMemories(store)
	if keep {
		return svc.ApplyImport(ctx, r.plan)
	}
	return svc.ApplyDistinct(ctx, r.plan)
}
