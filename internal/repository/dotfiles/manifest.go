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
	"github.com/craigh33/cairn/pkg/service"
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
	return stageImport(plan, items, m, baseline)
}

func stageImport(plan *filesystem.Plan, items []models.Artifact, m models.Manifest, baseline []byte) error {
	original := len(m.Entries)
	for _, item := range items {
		idx := slices.IndexFunc(m.Entries, func(e models.Entry) bool { return e.ID == item.ID })
		if idx >= 0 && !service.SamePortablePolicy(m.Entries[idx], item.Entry) {
			return errors.New("identity or activation conflict, review both copies")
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
	if item.Kind == models.Bundle {
		return stageBundle(plan, item, existing)
	}
	if len(item.Files) == 0 {
		return errors.New("empty candidate")
	}
	for _, file := range item.Files {
		if !models.ValidPath(file.Path) {
			return errors.New("invalid source path")
		}
		dest := item.Path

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

// StageSkills adds new bundles and records approved destinations in one manifest change.
func StageSkills(plan *filesystem.Plan, entries []models.Artifact) error {
	if len(entries) == 0 {
		return nil
	}
	m, baseline, err := Load(plan)
	if err != nil {
		return err
	}
	for _, item := range entries {
		if item.Kind != models.Bundle {
			return errors.New("expected skill bundle")
		}
		idx := slices.IndexFunc(m.Entries, func(e models.Entry) bool { return e.ID == item.ID })
		if err = stageBundle(plan, item, idx >= 0); err != nil {
			return err
		}
		if idx < 0 {
			m.Entries = append(m.Entries, item.Entry)
		} else {
			old := m.Entries[idx]
			if old.Path != item.Path || old.Scope != item.Scope || old.Revision+1 != item.Revision ||
				old.Kind != item.Kind ||
				old.Source != item.Source {
				return errors.New("skill changed, review again")
			}
			m.Entries[idx] = item.Entry
		}
	}
	if err = m.Validate(); err != nil {
		return err
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return plan.Add(models.File{Path: manifestName, Data: append(data, '\n')}, baseline)
}

func stageBundle(plan *filesystem.Plan, item models.Artifact, existing bool) error {
	if len(item.Files) == 0 {
		return errors.New("empty bundle")
	}
	if err := plan.CheckBundle(item.Path, item.Files, existing); err != nil {
		return err
	}
	for _, file := range item.Files {
		if !models.ValidPath(file.Path) {
			return errors.New("invalid skill path")
		}
		file.Path = path.Join(item.Path, file.Path)
		if err := plan.Add(file, nil); err != nil {
			return err
		}
	}
	return nil
}
