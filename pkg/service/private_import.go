package service

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/pkg/models"
)

// PrivateImport is a review of selected notes for one private scope.
// The candidate snapshots are independent of the caller's files and metadata.
type PrivateImport struct {
	scope      models.Scope
	candidates []models.Memory
	review     noteComparison
}

type noteComparison struct {
	newNotes   []models.Memory
	unchanged  map[string]string
	duplicates map[string]bool
}

// Notes returns copies of the new notes in selection order.
func (p PrivateImport) Notes() []models.Memory {
	notes := slices.Clone(p.review.newNotes)
	for i := range notes {
		notes[i].Entry = cloneEntry(notes[i].Entry)
	}
	return notes
}

// Unchanged counts identical notes already in the destination.
func (p PrivateImport) Unchanged() int { return len(p.review.unchanged) }

// PossibleDuplicates counts new IDs repeating content already seen in the scope or selection.
func (p PrivateImport) PossibleDuplicates() int { return len(p.review.duplicates) }

func cloneEntry(e models.Entry) models.Entry {
	e.Extensions = maps.Clone(e.Extensions)
	e.Tags = slices.Clone(e.Tags)
	e.Targets = slices.Clone(e.Targets)
	return e
}

// PrepareImport checks selected notes against the private store without persisting them.
func (s Memories) PrepareImport(
	ctx context.Context,
	scope models.Scope,
	items []models.Artifact,
	ids []string,
) (PrivateImport, error) {
	if err := ctx.Err(); err != nil {
		return PrivateImport{}, err
	}
	selected, err := Select(items, ids)
	if err != nil {
		return PrivateImport{}, err
	}
	if err = checkSelection(items, selected, ids); err != nil {
		return PrivateImport{}, err
	}
	p := PrivateImport{scope: scope}
	now := time.Now().UTC()
	for _, item := range selected {
		if item.Scope != scope || item.Kind != models.Note || len(item.Files) != 1 || item.Files[0].Executable {
			return PrivateImport{}, errors.New("select only inactive notes in the current scope")
		}
		note := models.Memory{Entry: cloneEntry(item.Entry), Content: string(item.Files[0].Data)}
		if note.Revision == 0 && note.Updated.IsZero() {
			note.Revision = 1
			note.Updated = now
		}
		if _, err = Fingerprint(note); err != nil || strings.ContainsRune(note.Content, 0) {
			return PrivateImport{}, errors.New("select a valid non-empty text note")
		}
		p.candidates = append(p.candidates, note)
	}
	p.review, err = s.compareImport(ctx, p)
	if err != nil {
		return PrivateImport{}, err
	}
	return p, nil
}

// Select coalesces matching portable paths. A private note must also retain its identity.
func checkSelection(items, selected []models.Artifact, ids []string) error {
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[id] = true
	}
	if len(wanted) != len(selected) {
		return errors.New("multiple note identities share a destination")
	}
	for _, item := range items {
		if pending, ok := wanted[item.ID]; ok {
			if !pending {
				return errors.New("ambiguous note identity")
			}
			wanted[item.ID] = false
		}
	}
	return nil
}

func (s Memories) compareImport(ctx context.Context, p PrivateImport) (noteComparison, error) {
	current, err := s.store.List(ctx, p.scope)
	if err != nil {
		return noteComparison{}, err
	}
	byID := make(map[string]models.Memory, len(current))
	paths := make(map[string]string, len(current))
	seen := make(map[string]bool, len(current))
	for _, note := range current {
		byID[note.ID] = note
		paths[note.Path] = note.ID
		seen[note.Content] = true
	}
	result := noteComparison{unchanged: map[string]string{}, duplicates: map[string]bool{}}
	for _, note := range p.candidates {
		if err = ctx.Err(); err != nil {
			return noteComparison{}, err
		}
		if id, ok := paths[note.Path]; ok && id != note.ID {
			return noteComparison{}, errors.New("note path conflict, review both records")
		}
		if old, ok := byID[note.ID]; ok {
			// Native readers have no database clock. Compare the content and metadata
			// using the stored revision, retaining its fingerprint for the apply check.
			note.Revision, note.Updated = old.Revision, old.Updated
			baseline, err := Fingerprint(old)
			if err != nil {
				return noteComparison{}, err
			}
			candidate, err := Fingerprint(note)
			if err != nil || candidate != baseline {
				return noteComparison{}, errors.New(
					"private note conflict, compare reviewed Markdown with cairn conflicts --from PROVIDER --file FILE",
				)
			}
			result.unchanged[note.ID] = baseline
			continue
		}
		if seen[note.Content] {
			result.duplicates[note.ID] = true
		}
		seen[note.Content] = true
		result.newNotes = append(result.newNotes, note)
	}
	return result, nil
}

// ApplyImport rechecks the review and atomically inserts new notes only.
// An intervening insert with a selected ID also fails the transaction.
func (s Memories) ApplyImport(ctx context.Context, p PrivateImport) error {
	return s.applySelection(ctx, p, true)
}

func (s Memories) applySelection(ctx context.Context, p PrivateImport, keep bool) error {
	if len(p.candidates) == 0 {
		return errors.New("prepare a private note review first")
	}
	current, err := s.compareImport(ctx, p)
	if err != nil {
		return err
	}
	if !maps.Equal(current.unchanged, p.review.unchanged) || !maps.Equal(current.duplicates, p.review.duplicates) {
		return errors.New("private notes changed, review the selection again")
	}
	if len(current.newNotes) == 0 {
		return nil
	}
	changes := make([]Change, 0, len(current.newNotes))
	for _, note := range current.newNotes {
		if keep || !p.Duplicate(note.ID) {
			changes = append(changes, Change{Memory: note})
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return s.store.Save(ctx, changes)
}

// Duplicate reports whether the selected ID repeats content from the same scope.
func (p PrivateImport) Duplicate(id string) bool { return p.review.duplicates[id] }

// ApplyDistinct rechecks all reviewed candidates and omits possible duplicates.
func (s Memories) ApplyDistinct(ctx context.Context, p PrivateImport) error {
	return s.applySelection(ctx, p, false)
}
