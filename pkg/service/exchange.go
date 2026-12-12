package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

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
	if old != baseline || source.Revision <= current.Revision || source.ID != current.ID ||
		source.Scope != current.Scope ||
		source.Path != current.Path ||
		source.Source != current.Source {
		return false, errors.New("note conflict, compare both versions before retrying")
	}
	return true, nil
}

// Pull restores one selected reviewed note without affecting any other record.
func (s Memories) Pull(ctx context.Context, note models.Memory, baseline string) error {
	if _, err := Fingerprint(note); err != nil {
		return err
	}
	notes, err := s.store.List(ctx, note.Scope)
	if err != nil {
		return err
	}
	change := Change{Memory: note}
	for _, current := range notes {
		if current.ID != note.ID {
			continue
		}
		changed, err := CompareNote(note, current, baseline)
		if err != nil || !changed {
			return err
		}
		change.Expected = current.Revision
	}
	if change.Expected == 0 && baseline != "" {
		return errors.New("local note was deleted, review before restoring")
	}
	return s.store.Save(ctx, []Change{change})
}
