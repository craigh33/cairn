package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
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
	decisions  map[string]ImportDecision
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

// PrivateDecision keeps comparison metadata local when printing a private import.
type PrivateDecision ImportDecision

// MarshalJSON limits a private report to the four fields safe to share.
func (d PrivateDecision) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		ID     string      `json:"id"`
		Kind   models.Kind `json:"kind"`
		Action string      `json:"action"`
		Reason string      `json:"reason"`
	}{d.ID, d.Kind, d.Action, d.Reason})
}

// String formats a private report row without local comparison metadata.
func (d PrivateDecision) String() string {
	return fmt.Sprintf("%s  %s  %s  %s", d.ID, d.Kind, d.Action, d.Reason)
}

// GoString keeps diagnostic formatting as private as the normal report.
func (d PrivateDecision) GoString() string { return d.String() }

// Decision returns the local comparison for a selected note, or zero for an unselected ID.
func (p PrivateImport) Decision(id string) PrivateDecision {
	return PrivateDecision(p.review.decisions[id])
}

// Status reports the selected note's classification, or an empty string for an unselected ID.
func (p PrivateImport) Status(id string) PrivateNoteStatus { return p.Decision(id).noteStatus() }

// PrivateImportConflictError describes a blocked selection without retaining the note contents.
// Callers can inspect every selected ID but cannot apply any part of the selection.
type PrivateImportConflictError struct {
	reason    string
	decisions map[string]ImportDecision
}

func (e *PrivateImportConflictError) Error() string { return e.reason }

// Decision returns the local comparison even when another note prevents the import.
func (e *PrivateImportConflictError) Decision(id string) PrivateDecision {
	return PrivateDecision(e.decisions[id])
}

// Status reports the selected note's classification, or an empty string for an unselected ID.
func (e *PrivateImportConflictError) Status(id string) PrivateNoteStatus {
	return e.Decision(id).noteStatus()
}

func cloneEntry(e models.Entry) models.Entry {
	e.Extensions = maps.Clone(e.Extensions)
	e.Tags = slices.Clone(e.Tags)
	e.Targets = slices.Clone(e.Targets)
	if e.Expiry != nil {
		expiry := *e.Expiry
		e.Expiry = &expiry
	}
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
	selected, err := SelectSources(items, ids)
	if err != nil {
		return PrivateImport{}, err
	}
	if err = checkSelection(items, selected); err != nil {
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

func checkSelection(items, selected []models.Artifact) error {
	wanted := make(map[string]bool, len(selected))
	paths := make(map[string]string, len(selected))
	for _, item := range selected {
		if other, found := paths[item.Path]; found {
			return fmt.Errorf("%w between %s and %s, rename one source file and reimport", errNotePath, other, item.ID)
		}
		paths[item.Path] = item.ID
		wanted[item.ID] = true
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
		idx.paths[filesystem.PortablePathKey(note.Path)] = note.ID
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
	errNotePath    = errors.New("note path conflict")
	errNoteContent = errors.New(
		"private note conflict, compare reviewed Markdown with cairn conflicts --from PROVIDER --file FILE",
	)
)

// A matching ID returns the stored fingerprint for the write-time check.
// Native readers have no database clock, so compare against the stored revision.
func (idx noteIndex) baseline(note models.Memory) (string, error) {
	old, ok := idx.byID[note.ID]
	if !ok {
		if id, found := idx.paths[filesystem.PortablePathKey(note.Path)]; found {
			return "", fmt.Errorf(
				"%w between %s and %s, rename the incoming file and reimport",
				errNotePath,
				id,
				note.ID,
			)
		}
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
	result := noteComparison{
		unchanged: map[string]string{},
		decisions: make(map[string]ImportDecision, len(p.candidates)),
	}
	var conflict error
	for _, note := range p.candidates {
		if err = ctx.Err(); err != nil {
			return noteComparison{}, err
		}
		d := NewImportDecision(models.Artifact{Entry: note.Entry, Files: []models.File{{Data: []byte(note.Content)}}})
		marker, retired := s.retired[note.ID]
		baseline, e := idx.baseline(note)
		switch {
		case retired && MatchesRetirement(marker, note):
			result.unchanged[note.ID] = marker.ID
			d.Action, d.Reason = PortableUnchanged, "retired from this library"
		case retired:
			conflict = errors.New("source changed after retirement, review before saving a new memory")
			d.Action, d.Reason = PortableConflict, conflict.Error()
		case errors.Is(e, errNotePath), errors.Is(e, errNoteContent):
			if conflict == nil {
				conflict = e
			}
			d.Action, d.Reason = PortableConflict, "a private note or its destination differs"
			if errors.Is(e, errNotePath) {
				d.Reason = e.Error()
			}
		case e != nil:
			return noteComparison{}, e
		case baseline != "":
			result.unchanged[note.ID] = baseline
			d.Action, d.Reason = PortableUnchanged, "already in private memories"
		default:
			idx.paths[filesystem.PortablePathKey(note.Path)] = note.ID
			d.Action, d.Reason = PortableNew, "new private note"
			if idx.duplicate(note) {
				d.Action, d.Reason = PortableDuplicate, "same text and restrictions in this scope or selection"
				result.duplicates++
			} else {
				idx.seen[note.Content] = append(idx.seen[note.Content], note.Entry)
			}
			result.newNotes = append(result.newNotes, note)
		}
		result.decisions[note.ID] = d
	}
	if conflict != nil {
		for id, d := range result.decisions {
			result.decisions[id] = d.pending()
		}
		return noteComparison{}, &PrivateImportConflictError{reason: conflict.Error(), decisions: result.decisions}
	}
	return result, nil
}

// PrivateNoteStatus describes a candidate during discovery or selection.
type PrivateNoteStatus string

const (
	// NoteNew would create a new private note.
	NoteNew PrivateNoteStatus = "New"
	// NoteUnchanged matches a stored note or its retirement marker.
	NoteUnchanged PrivateNoteStatus = "Unchanged"
	// NoteDuplicate repeats text and restrictions in this scope or selection.
	NoteDuplicate PrivateNoteStatus = "Duplicate"
	// NoteConflict cannot replace a different private or retired record.
	NoteConflict PrivateNoteStatus = "Conflict"
	// NoteBlocked is unsafe or invalid for private import.
	NoteBlocked PrivateNoteStatus = "Blocked"
)

func (d PrivateDecision) noteStatus() PrivateNoteStatus {
	switch d.Action {
	case PortableNew:
		return NoteNew
	case PortableUnchanged:
		return NoteUnchanged
	case PortableDuplicate:
		return NoteDuplicate
	case PortableConflict:
		return NoteConflict
	}
	return ""
}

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
		marker, retired := s.retired[note.ID]
		baseline, e := idx.baseline(note)
		switch {
		case retired && MatchesRetirement(marker, note):
			states[item.ID] = NoteUnchanged
		case retired, e != nil:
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
	if !maps.Equal(current.unchanged, p.review.unchanged) || !maps.Equal(current.decisions, p.review.decisions) {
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
