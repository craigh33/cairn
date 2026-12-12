// Package dotfiles stores reviewed portable content in a checkout.
package dotfiles

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	privateFile = 0o600
	privateDir  = 0o700
)

// Backup writes a new portable directory and refuses to replace an existing one.
func Backup(path string, notes []models.Memory) error {
	if err := os.Mkdir(path, privateDir); err != nil {
		return errors.New("backup needs a new directory")
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return errors.New("cannot open backup")
	}
	defer root.Close()
	manifest := models.Manifest{Version: 1, Entries: make([]models.Entry, 0, len(notes))}
	for _, note := range notes {
		if err := note.Validate(); err != nil {
			return err
		}
		if err := root.MkdirAll(filepath.Dir(note.Path), privateDir); err != nil {
			return errors.New("cannot create note directory")
		}
		if err := root.WriteFile(note.Path, []byte(note.Content), privateFile); err != nil {
			return errors.New("cannot write note")
		}
		manifest.Entries = append(manifest.Entries, note.Entry)
	}
	if err := manifest.Validate(); err != nil {
		return err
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
	root, err := os.OpenRoot(path)
	if err != nil {
		return errors.New("cannot open checkout")
	}
	defer root.Close()
	data, err := root.ReadFile("cairn.json")
	if err != nil {
		return errors.New("cannot read cairn.json")
	}
	var manifest models.Manifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if !json.Valid(data) || dec.Decode(&manifest) != nil || manifest.Validate() != nil {
		return errors.New("invalid or unsupported manifest")
	}
	changes := make([]service.Change, 0, len(manifest.Entries))
	for _, entry := range manifest.Entries {
		if entry.Kind != models.Note {
			return errors.New("memory restore accepts notes only")
		}
		body, err := root.ReadFile(entry.Path)
		if err != nil || strings.TrimSpace(string(body)) == "" {
			return errors.New("missing or empty note")
		}
		changes = append(changes, service.Change{Memory: models.Memory{Entry: entry, Content: string(body)}})
	}
	return store.Save(ctx, changes)
}
