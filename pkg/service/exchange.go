package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Fingerprint binds portable identity, scope, revision and contents to one digest.
func Fingerprint(note models.Memory) (string, error) {
	if note.Validate() != nil || note.Kind != models.Note || !utf8.ValidString(note.Content) ||
		strings.TrimSpace(note.Content) == "" ||
		!strings.HasPrefix(note.Path, note.Scope.Prefix()+"/notes/") {
		return "", errors.New("invalid portable note")
	}
	raw, err := json.Marshal(note)
	if err != nil {
		return "", errors.New("cannot encode note")
	}
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:]), nil
}

// CompareNote permits only identical records or a newer source replacing a known baseline.
func CompareNote(source, current models.Memory, baseline string) (bool, error) {
	next, err := Fingerprint(source)
	if err != nil {
		return false, err
	}
	old, err := Fingerprint(current)
	if err != nil {
		return false, err
	}
	if next == old {
		return false, nil
	}
	if old != baseline || source.Revision <= current.Revision || !sameSyncIdentity(source.Entry, current.Entry) {
		return false, errors.New("note conflict, compare both versions before retrying")
	}
	return true, nil
}

// ComparePull plans an explicit transfer against the private copies that
// could share the note's ID or portable path.
func ComparePull(note models.Memory, notes []models.Memory, prior Agreement, baseline string) (Comparison, error) {
	if _, err := Fingerprint(note); err != nil {
		return Comparison{}, err
	}
	key := filesystem.PortablePathKey(note.Path)
	var local models.Memory
	for _, current := range notes {
		if current.ID == note.ID {
			local = current
		} else if filesystem.PortablePathKey(current.Path) == key {
			return Comparison{}, errors.New("path belongs to another memory")
		}
	}
	c, err := CompareMemory(note, local, prior, baseline)
	if err != nil {
		return Comparison{}, err
	}
	// Sync quietly preserves private edits and deletions when the source is
	// unchanged. An explicit pull must tell the user it could not restore it.
	if local.ID == "" && c.Change == nil {
		return Comparison{}, errors.New("local note was deleted, review before restoring")
	}
	if c.Reason != "" || (c.Change == nil && !equivalent(note, local)) {
		return Comparison{}, errors.New("note conflict, compare both versions before retrying")
	}
	return c, nil
}

// Pull restores one selected reviewed note without affecting any other record.
func (s Memories) Pull(ctx context.Context, note models.Memory, baseline string) error {
	notes, err := s.store.List(ctx, note.Scope)
	if err != nil {
		return err
	}
	c, err := ComparePull(note, notes, Agreement{}, baseline)
	if err != nil || c.Change == nil {
		return err
	}
	return s.store.Save(ctx, []Change{*c.Change})
}
