package cli

import (
	"context"
	"errors"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// PreparePortable previews sharing a selected note without activating it.
func (w Workspace) PreparePortable(ctx context.Context, db *repository.Notes, note models.Memory) (Review, error) {
	if err := profile().CheckPath(w.Root); err != nil {
		return Review{}, err
	}
	if service.Sensitive(models.File{Path: note.Path, Data: []byte(note.Content)}) {
		return Review{}, errors.New("redact potentially sensitive content before sharing")
	}
	baseline, err := db.Baseline(ctx, w.Root, note.ID)
	if err != nil {
		return Review{}, err
	}
	plan := filesystem.NewPlan(w.Root)
	if err = dotfiles.Push(plan, note, baseline); err != nil {
		return Review{}, err
	}
	return Review{Destination: w.Root, plan: plan}, nil
}

// CopyStatus describes one memory's entry in the current portable library.
type CopyStatus uint8

const (
	// CopyUnknown means that the manifest or note could not be verified.
	CopyUnknown CopyStatus = iota
	// CopyAbsent means there is no manifest entry for this ID.
	CopyAbsent
	// CopyCurrent means the complete record matches the private memory.
	CopyCurrent
	// CopyDifferent means the records differ, without implying which is newer.
	CopyDifferent
)

// PortableCopies reads one manifest and only the requested note files.
// A broken checkout must not prevent reading private memories.
func (w Workspace) PortableCopies(ctx context.Context, notes []models.Memory) map[string]CopyStatus {
	if ctx.Err() != nil || w.Root == "" || profile().CheckPath(w.Root) != nil {
		return nil
	}
	plan := filesystem.NewPlan(w.Root)
	manifest, raw, err := dotfiles.Load(plan)
	if err != nil || raw == nil {
		return nil
	}
	selected := make(map[string]models.Memory, len(notes))
	status := make(map[string]CopyStatus, len(notes))
	for _, n := range notes {
		selected[n.ID] = n
		status[n.ID] = CopyAbsent
	}
	for _, entry := range manifest.Entries {
		if ctx.Err() != nil {
			return nil
		}
		if n, ok := selected[entry.ID]; ok {
			status[n.ID] = compareCopy(plan, entry, n)
		}
	}
	return status
}

func compareCopy(plan *filesystem.Plan, entry models.Entry, note models.Memory) CopyStatus {
	if entry.Kind != models.Note {
		return CopyUnknown
	}
	copyNote, err := dotfiles.ReadNote(plan, entry)
	if err != nil {
		return CopyUnknown
	}
	stored, err := service.Fingerprint(copyNote)
	if err != nil {
		return CopyUnknown
	}
	local, err := service.Fingerprint(note)
	if err != nil {
		return CopyUnknown
	}
	if stored != local {
		return CopyDifferent
	}
	return CopyCurrent
}
