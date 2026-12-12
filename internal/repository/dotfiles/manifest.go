package dotfiles

import (
	"bytes"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

const manifestName = "cairn.json"

// Load reads the selected checkout without creating any files.
func Load(plan *filesystem.Plan) (models.Manifest, []byte, error) {
	data, exists, err := plan.Read(manifestName)
	if err != nil {
		return models.Manifest{}, nil, err
	}
	if !exists {
		return models.Manifest{Version: 1, Entries: []models.Entry{}}, nil, nil
	}
	var m models.Manifest
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if !json.Valid(data) || decoder.Decode(&m) != nil || m.Validate() != nil {
		return models.Manifest{}, nil, errors.New("invalid portable manifest")
	}
	return m, data, nil
}

// Import prepares new entries and rejects divergent reimports.
func Import(plan *filesystem.Plan, items []models.Artifact) error {
	m, baseline, err := Load(plan)
	if err != nil {
		return err
	}
	original := len(m.Entries)
	for _, item := range items {
		idx := slices.IndexFunc(m.Entries, func(e models.Entry) bool { return e.ID == item.ID })
		if idx >= 0 &&
			(m.Entries[idx].Path != item.Path || m.Entries[idx].Scope != item.Scope || m.Entries[idx].Kind != item.Kind) {
			return errors.New("identity conflict")
		}
		if idx < 0 {
			item.Updated = time.Now().UTC()
			item.Revision = 1
			m.Entries = append(m.Entries, item.Entry)
		}
		if err := stage(plan, item, idx >= 0); err != nil {
			return err
		}
	}
	if err := m.Validate(); err != nil {
		return err
	}
	if original == len(m.Entries) && baseline != nil {
		return nil
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return errors.New("cannot encode manifest")
	}
	return plan.Add(models.File{Path: manifestName, Data: append(data, '\n')}, baseline)
}

func stage(plan *filesystem.Plan, item models.Artifact, existing bool) error {
	if len(item.Files) == 0 {
		return errors.New("empty candidate")
	}
	for _, file := range item.Files {
		if !models.ValidPath(file.Path) {
			return errors.New("invalid source path")
		}
		dest := item.Path
		if item.Kind == models.Bundle {
			dest = path.Join(item.Path, file.Path)
		}
		file.Path = dest
		if existing {
			old, found, err := plan.Read(dest)
			if err != nil || !found || !bytes.Equal(old, file.Data) {
				return errors.New("existing entry differs, review both copies")
			}
			continue
		}
		if err := plan.Add(file, nil); err != nil {
			return err
		}
	}
	return nil
}
