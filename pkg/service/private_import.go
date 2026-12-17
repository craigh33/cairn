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
	states     map[string]PrivateNoteStatus
	duplicates int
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

// PossibleDuplicates counts new IDs repeating text and restrictions in this scope or selection.
func (p PrivateImport) PossibleDuplicates() int {
	return p.review.duplicates
}

// Status reports the selected note's classification, or an empty string for an unselected ID.
func (p PrivateImport) Status(id string) PrivateNoteStatus { return p.review.states[id] }

// PrivateImportConflictError describes a blocked selection without retaining the note contents.
// Callers can inspect every selected ID but cannot apply any part of the selection.
type PrivateImportConflictError struct {
	reason string
	states map[string]PrivateNoteStatus
}

func (e *PrivateImportConflictError) Error() string { return e.reason }

// Status reports the selected note's classification, or an empty string for an unselected ID.
func (e *PrivateImportConflictError) Status(id string) PrivateNoteStatus { return e.states[id] }

func cloneEntry(e models.Entry) models.Entry {
	e.Extensions = maps.Clone(e.Extensions)
	e.Tags = slices.Clone(e.Tags)
	e.Targets = slices.Clone(e.Targets)
	return e
}

// PrepareImport checks selected notes against the private store without persisting them.
// On conflict it returns an empty plan and a *PrivateImportConflictError with all selected statuses.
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
		note, e := importCandidate(scope, item, now)
		if e != nil {
			return PrivateImport{}, e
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

func importCandidate(scope models.Scope, item models.Artifact, now time.Time) (models.Memory, error) {
	if item.Scope != scope || item.Kind != models.Note || len(item.Files) != 1 || item.Files[0].Executable {
		return models.Memory{}, errors.New("select only inactive notes in the current scope")
	}
	note := models.Memory{Entry: cloneEntry(item.Entry), Content: string(item.Files[0].Data)}
	if note.Revision == 0 && note.Updated.IsZero() {
		note.Revision = 1
		note.Updated = now
	}
	if _, err := Fingerprint(note); err != nil || strings.ContainsRune(note.Content, 0) {
		return models.Memory{}, errors.New("select a valid non-empty text note")
	}
	return note, nil
}

type noteIndex struct {
	byID  map[string]models.Memory
	paths map[string]string
	seen  map[string][]models.Entry
}

func (s Memories) indexNotes(ctx context.Context, scope models.Scope) (noteIndex, error) {
	current, err := s.store.List(ctx, scope)
	if err != nil {
		return noteIndex{}, err
	}
	idx := noteIndex{
		byID:  make(map[string]models.Memory, len(current)),
		paths: make(map[string]string, len(current)),
		seen:  make(map[string][]models.Entry, len(current)),
	}
	for _, note := range current {
		idx.byID[note.ID] = note
		idx.paths[note.Path] = note.ID
		idx.seen[note.Content] = append(idx.seen[note.Content], note.Entry)
	}
	return idx, nil
}

// Equal text can have different sharing restrictions, for example a selected
// vault note and an unrestricted excerpt. Apply the same policy as portable imports.
func (idx noteIndex) duplicate(note models.Memory) bool {
	return slices.ContainsFunc(idx.seen[note.Content], func(e models.Entry) bool {
		return sameRestrictions(e, note.Entry)
	})
}

var (
	errNotePath    = errors.New("note path conflict, review both records")
	errNoteContent = errors.New(
		"private note conflict, compare reviewed Markdown with cairn conflicts --from PROVIDER --file FILE",
	)
)

// A matching ID returns the stored fingerprint for the write-time check.
// Native readers have no database clock, so compare against the stored revision.
func (idx noteIndex) baseline(note models.Memory) (string, error) {
	if id, ok := idx.paths[note.Path]; ok && id != note.ID {
		return "", errNotePath
	}
	old, ok := idx.byID[note.ID]
	if !ok {
		return "", nil
	}
	note.Revision, note.Updated = old.Revision, old.Updated
	baseline, err := Fingerprint(old)
	if err != nil {
		return "", err
	}
	candidate, err := Fingerprint(note)
	if err != nil {
		return "", err
	}
	if candidate != baseline {
		return "", errNoteContent
	}
	return baseline, nil
}

func (s Memories) compareImport(ctx context.Context, p PrivateImport) (noteComparison, error) {
	idx, err := s.indexNotes(ctx, p.scope)
	if err != nil {
		return noteComparison{}, err
	}
	result := noteComparison{unchanged: map[string]string{}, states: map[string]PrivateNoteStatus{}}
	var conflict error
	for _, note := range p.candidates {
		if err = ctx.Err(); err != nil {
			return noteComparison{}, err
		}
		baseline, e := idx.baseline(note)
		switch {
		case errors.Is(e, errNotePath), errors.Is(e, errNoteContent):
			if conflict == nil {
				conflict = e
			}
			result.states[note.ID] = NoteConflict
		case e != nil:
			return noteComparison{}, e
		case baseline != "":
			result.unchanged[note.ID] = baseline
			result.states[note.ID] = NoteUnchanged
		default:
			result.states[note.ID] = NoteNew
			if idx.duplicate(note) {
				result.states[note.ID] = NoteDuplicate
				result.duplicates++
			} else {
				idx.seen[note.Content] = append(idx.seen[note.Content], note.Entry)
			}
			result.newNotes = append(result.newNotes, note)
		}
	}
	if conflict != nil {
		return noteComparison{}, &PrivateImportConflictError{reason: conflict.Error(), states: result.states}
	}
	return result, nil
}

// PrivateNoteStatus describes a candidate during discovery or selection.
type PrivateNoteStatus string

const (
	// NoteNew would create a new private note.
	NoteNew PrivateNoteStatus = "New"
	// NoteUnchanged is already stored with matching metadata.
	NoteUnchanged PrivateNoteStatus = "Unchanged"
	// NoteDuplicate repeats text and restrictions in this scope or selection.
	NoteDuplicate PrivateNoteStatus = "Duplicate"
	// NoteConflict cannot replace a different private record.
	NoteConflict PrivateNoteStatus = "Conflict"
	// NoteBlocked is unsafe or invalid for private import.
	NoteBlocked PrivateNoteStatus = "Blocked"
)

// InspectNotes checks independent candidates with one scope read. PrepareImport
// rechecks the final selection, including duplicates within that selection.
func (s Memories) InspectNotes(
	ctx context.Context,
	scope models.Scope,
	items []models.Artifact,
) (map[string]PrivateNoteStatus, error) {
	idx, err := s.indexNotes(ctx, scope)
	if err != nil {
		return nil, err
	}
	states := make(map[string]PrivateNoteStatus, len(items))
	now := time.Now().UTC()
	for _, item := range items {
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		if _, repeated := states[item.ID]; repeated || slices.ContainsFunc(item.Files, Sensitive) {
			states[item.ID] = NoteBlocked
			continue
		}
		note, e := importCandidate(scope, item, now)
		if e != nil {
			states[item.ID] = NoteBlocked
			continue
		}
		baseline, e := idx.baseline(note)
		switch {
		case e != nil:
			states[item.ID] = NoteConflict
		case baseline != "":
			states[item.ID] = NoteUnchanged
		case idx.duplicate(note):
			states[item.ID] = NoteDuplicate
		default:
			states[item.ID] = NoteNew
		}
	}
	return states, nil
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
	if !maps.Equal(current.unchanged, p.review.unchanged) || !maps.Equal(current.states, p.review.states) {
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

// Duplicate reports whether the selected ID repeats text and restrictions in the same scope.
func (p PrivateImport) Duplicate(id string) bool { return p.Status(id) == NoteDuplicate }

// ApplyDistinct rechecks all reviewed candidates and omits possible duplicates.
func (s Memories) ApplyDistinct(ctx context.Context, p PrivateImport) error {
	return s.applySelection(ctx, p, false)
}
