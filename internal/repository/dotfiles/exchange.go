package dotfiles

import (
	"encoding/json"
	"errors"
	"slices"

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
	if _, err := service.Fingerprint(note); err != nil {
		return err
	}
	manifest, raw, err := Load(plan)
	if err != nil {
		return err
	}
	idx := slices.IndexFunc(manifest.Entries, func(e models.Entry) bool { return e.ID == note.ID })
	var previous []byte
	if idx < 0 {
		if baseline != "" {
			return errors.New("portable note was removed, review before recreating")
		}
		manifest.Entries = append(manifest.Entries, note.Entry)
	} else {
		current, err := ReadNote(plan, manifest.Entries[idx])
		if err != nil {
			return err
		}
		changed, err := service.CompareNote(note, current, baseline)
		if err != nil || !changed {
			return err
		}
		previous = []byte(current.Content)
		manifest.Entries[idx] = note.Entry
	}
	if err := manifest.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return errors.New("cannot encode manifest")
	}
	if err := plan.Add(models.File{Path: note.Path, Data: []byte(note.Content)}, previous); err != nil {
		return err
	}
	return plan.Add(models.File{Path: manifestName, Data: append(data, '\n')}, raw)
}
