package dotfiles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// SelectedNote reads exactly one note from a mixed checkout.
func SelectedNote(plan *filesystem.Plan, id string) (models.Memory, error) {
	manifest, _, err := Load(plan)
	if err != nil {
		return models.Memory{}, err
	}
	for _, entry := range manifest.Entries {
		if entry.ID == id && entry.Kind == models.Note {
			return ReadNote(plan, entry)
		}
	}
	return models.Memory{}, errors.New("select an existing note ID")
}

// ReadNote reads one validated manifest entry without loading unrelated artifacts.
func ReadNote(plan *filesystem.Plan, entry models.Entry) (models.Memory, error) {
	data, exists, err := plan.Read(entry.Path)
	if errors.Is(err, filesystem.ErrFileAlias) {
		return models.Memory{}, err
	}
	if err != nil || !exists {
		return models.Memory{}, errors.New("missing note file")
	}
	note := models.Memory{Entry: entry, Content: string(data)}
	if _, err := service.Fingerprint(note); err != nil {
		return models.Memory{}, err
	}
	return note, nil
}

// Push stages the note and manifest against their exact on-disk baselines.
func Push(plan *filesystem.Plan, note models.Memory, baseline string) error {
	b, err := NewNoteBatch(plan)
	if err != nil {
		return err
	}
	if _, err = b.push(note, baseline); err != nil {
		return err
	}
	return b.StageManifest()
}

// NoteBatch stages independent notes against one checkout snapshot.
type NoteBatch struct {
	plan      *filesystem.Plan
	manifest  models.Manifest
	raw       []byte
	ids       map[string]int
	paths     filesystem.PortablePaths
	unchanged map[string]string
	changed   bool
}

// NewNoteBatch indexes all manifest entries, including non-note destinations.
func NewNoteBatch(plan *filesystem.Plan) (*NoteBatch, error) {
	manifest, raw, err := Load(plan)
	if err != nil {
		return nil, err
	}
	b := &NoteBatch{
		plan: plan, manifest: manifest, raw: raw,
		ids:       make(map[string]int, len(manifest.Entries)),
		paths:     make(filesystem.PortablePaths, len(manifest.Entries)),
		unchanged: make(map[string]string),
	}
	for i, e := range manifest.Entries {
		b.ids[e.ID] = i
		b.paths.Reserve(e)
	}
	for _, marker := range manifest.Retired {
		b.ids[marker.ID] = -1
	}
	return b, nil
}

// Add returns whether the note needs publishing. A rejected note leaves the batch intact.
func (b *NoteBatch) Add(note models.Memory, baseline string) (bool, error) {
	// Only an explicit, single-note push may adopt an identical untracked file.
	if _, found := b.ids[note.ID]; !found && b.plan.Exists(note.Path) {
		return false, errors.New(
			"untracked file at portable note path, move it to a safe location outside the library first",
		)
	}
	return b.push(note, baseline)
}

func (b *NoteBatch) push(note models.Memory, baseline string) (bool, error) {
	if _, err := service.Fingerprint(note); err != nil {
		return false, err
	}
	idx, found := b.ids[note.ID]
	if found && idx < 0 {
		return false, errors.New("memory retired from this library, review the independent edit")
	}
	var previous []byte
	if !found && baseline != "" {
		return false, errors.New("portable note was removed, review before recreating")
	}
	if b.paths.Conflicts(note.Entry) {
		return false, errors.New("portable note path already in use")
	}
	if found {
		current, err := ReadNote(b.plan, b.manifest.Entries[idx])
		if err != nil {
			return false, err
		}
		changed, err := service.CompareNote(note, current, baseline)
		if err != nil {
			return false, err
		}
		if !changed {
			b.unchanged[note.Path] = note.Content
			return false, nil
		}
		previous = []byte(current.Content)
	}
	if err := b.plan.Add(models.File{Path: note.Path, Data: []byte(note.Content)}, previous); err != nil {
		return false, err
	}
	if found {
		b.manifest.Entries[idx] = note.Entry
		if string(previous) == note.Content {
			b.unchanged[note.Path] = note.Content
		}
	} else {
		b.ids[note.ID] = len(b.manifest.Entries)
		b.paths.Reserve(note.Entry)
		b.manifest.Entries = append(b.manifest.Entries, note.Entry)
	}
	b.changed = true
	return true, nil
}

// AddRetirement stages a missing marker without replacing an active entry or another retirement.
func (b *NoteBatch) AddRetirement(marker models.Retirement) bool {
	if _, found := b.ids[marker.ID]; found {
		return false
	}
	b.ids[marker.ID] = -1
	b.manifest.Retired = append(b.manifest.Retired, marker)
	b.changed = true
	return true
}

// StageManifest appends the single manifest change after all note writes.
func (b *NoteBatch) StageManifest() error {
	if !b.changed {
		return nil
	}
	if err := b.manifest.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(b.manifest, "", "  ")
	if err != nil {
		return errors.New("cannot encode manifest")
	}
	return b.plan.Add(models.File{Path: manifestName, Data: append(data, '\n')}, b.raw)
}

// Check verifies the files with no staged write, which Plan.Apply will not recheck.
func (b *NoteBatch) Check(ctx context.Context) error {
	if !b.changed {
		raw, _, err := b.plan.Read(manifestName)
		if err != nil || !bytes.Equal(raw, b.raw) {
			return errors.New("portable manifest changed since preview")
		}
	}
	for path, expected := range b.unchanged {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, found, err := b.plan.Read(path)
		if err != nil || !found || string(data) != expected {
			return errors.New("portable note changed since preview")
		}
	}
	return ctx.Err()
}
