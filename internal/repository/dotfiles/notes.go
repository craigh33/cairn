// Package dotfiles stores reviewed portable content in a checkout.
package dotfiles

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	privateFile = 0o600
	privateDir  = 0o700
)

// Backup writes a new portable directory and refuses to replace an existing one.
func Backup(path string, notes []models.Memory, retired ...models.Retirement) error {
	manifest := models.Manifest{Version: 1, Entries: make([]models.Entry, 0, len(notes)), Retired: retired}
	for _, note := range notes {
		if _, err := service.Fingerprint(note); err != nil {
			return err
		}
		manifest.Entries = append(manifest.Entries, note.Entry)
	}
	if err := manifest.Validate(); err != nil {
		return err
	}
	if err := os.Mkdir(path, privateDir); err != nil {
		return errors.New("backup needs a new directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return errors.New("cannot open backup")
	}
	defer root.Close()
	for _, note := range notes {
		if err := root.MkdirAll(filepath.Dir(note.Path), privateDir); err != nil {
			return errors.New("cannot create note directory")
		}
		file, err := root.OpenFile(note.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, privateFile)
		if errors.Is(err, os.ErrExist) {
			return errors.New("backup note paths collide on this filesystem")
		}
		if err != nil {
			return errors.New("cannot create note")
		}
		_, writeErr := file.WriteString(note.Content)
		if err = errors.Join(writeErr, file.Close()); err != nil {
			return errors.New("cannot write note")
		}
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return errors.New("invalid manifest")
	}
	if err := root.WriteFile("cairn.json", append(data, '\n'), privateFile); err != nil {
		return errors.New("cannot write manifest")
	}
	return nil
}

type retirementStore interface {
	RestoreMemories(context.Context, []service.Change, []models.Retirement) error
}

// Restore inserts notes and retirement markers in one transaction without modifying the source.
func Restore(ctx context.Context, path string, store service.Store) error {
	_, err := RestoreWithRetirements(ctx, path, store, nil)
	return err
}

// RestoreWithRetirements checks the current library and returns the committed backup markers.
func RestoreWithRetirements(
	ctx context.Context,
	path string,
	store service.Store,
	known map[string]models.Retirement,
) ([]models.Retirement, error) {
	plan := filesystem.NewPlan(path)
	plan.RequireDistinctFiles()
	manifest, raw, err := Load(plan)
	if err != nil {
		return nil, err
	}
	if raw == nil {
		return nil, errors.New("missing backup manifest")
	}
	manifest.Retired, err = manifest.MergeRetirements(known)
	if err != nil {
		return nil, err
	}
	changes := make([]service.Change, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if entry.Kind != models.Note {
			return nil, errors.New("memory restore accepts notes only")
		}
		note, err := ReadNote(plan, entry)
		if err != nil {
			return nil, err
		}
		if marker, retired := known[entry.ID]; retired {
			if !service.MatchesRetirement(marker, note) {
				return nil, errors.New("retired memory differs from backup, review it first")
			}
			manifest.Retired = append(manifest.Retired, marker)
			continue
		}
		changes = append(changes, service.Change{Memory: note})
	}
	if db, ok := store.(retirementStore); ok {
		if err = db.RestoreMemories(ctx, changes, manifest.Retired); err != nil {
			return nil, err
		}
		return manifest.Retired, nil
	}
	if len(manifest.Retired) > 0 {
		return nil, errors.New("store does not support retirement records")
	}
	return nil, store.Save(ctx, changes)
}
