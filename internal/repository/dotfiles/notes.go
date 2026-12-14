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
func Backup(path string, notes []models.Memory) error {
	manifest := models.Manifest{Version: 1, Entries: make([]models.Entry, 0, len(notes))}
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
		if err := root.WriteFile(note.Path, []byte(note.Content), privateFile); err != nil {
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

// Restore inserts all notes into the index in one transaction without modifying the source.
func Restore(ctx context.Context, path string, store service.Store) error {
	plan := filesystem.NewPlan(path)
	manifest, raw, err := Load(plan)
	if err != nil {
		return err
	}
	if raw == nil {
		return errors.New("missing backup manifest")
	}
	changes := make([]service.Change, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Kind != models.Note {
			return errors.New("memory restore accepts notes only")
		}
		note, err := ReadNote(plan, entry)
		if err != nil {
			return err
		}
		changes = append(changes, service.Change{Memory: note})
	}
	return store.Save(ctx, changes)
}
