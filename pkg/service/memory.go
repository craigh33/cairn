// Package service coordinates canonical records and persistence.
package service

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
)

const localTool = "cairn"

// Store persists batches atomically, comparing each expected revision.
type Store interface {
	Get(context.Context, string) (models.Memory, error)
	List(context.Context, models.Scope) ([]models.Memory, error)
	Save(context.Context, []Change) error
}

// Change uses zero for a new entry and a positive revision for an edit.
type Change struct {
	Memory   models.Memory
	Expected int64
}

// Memories manages reviewed notes.
type Memories struct {
	store   Store
	retired map[string]models.Retirement
}

// NewMemories binds a note service to its backing store.
func NewMemories(store Store) Memories { return Memories{store: store} }

// WithRetirements applies the current library's withdrawn identities to an import review.
func (s Memories) WithRetirements(retired map[string]models.Retirement) Memories {
	s.retired = retired
	return s
}

// Add creates a new inactive note in the requested scope.
func (s Memories) Add(ctx context.Context, scope models.Scope, content string) (models.Memory, error) {
	id := uuid.NewString()
	path := "personal/notes/"
	if scope.Project != "" {
		path = "projects/" + scope.Project + "/notes/"
	}
	note := models.Memory{
		Entry: models.Entry{
			ID:     id,
			Kind:   models.Note,
			Scope:  scope,
			Path:   path + id + ".md",
			Source: models.Origin{Tool: localTool, Format: "markdown"},
		},
	}
	return s.save(ctx, note, content)
}

// Update changes an existing note if the caller still has the current revision.
func (s Memories) Update(ctx context.Context, id string, expected int64, content string) (models.Memory, error) {
	note, err := s.Get(ctx, id)
	if err != nil {
		return models.Memory{}, err
	}
	if note.Revision != expected {
		return models.Memory{}, errors.New("revision conflict")
	}
	return s.save(ctx, note, content)
}

func (s Memories) save(ctx context.Context, note models.Memory, content string) (models.Memory, error) {
	if strings.TrimSpace(content) == "" {
		return models.Memory{}, errors.New("empty note")
	}
	note.Content = content
	note.Revision++
	note.Updated = time.Now().UTC()
	if err := note.Validate(); err != nil {
		return models.Memory{}, err
	}
	if err := s.store.Save(ctx, []Change{{Memory: note, Expected: note.Revision - 1}}); err != nil {
		return models.Memory{}, err
	}
	return note, nil
}

// Get retrieves one note by its stable identifier.
func (s Memories) Get(ctx context.Context, id string) (models.Memory, error) {
	if !models.ValidName(id) {
		return models.Memory{}, errors.New("invalid ID")
	}
	return s.store.Get(ctx, id)
}

// Search returns notes in exactly one scope. An empty query lists that scope.
func (s Memories) Search(ctx context.Context, scope models.Scope, query string) ([]models.Memory, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	notes, err := s.store.List(ctx, scope)
	if err != nil {
		return nil, err
	}
	matches := make([]models.Memory, 0, len(notes))
	for _, note := range notes {
		if strings.Contains(strings.ToLower(note.Content), strings.ToLower(query)) {
			matches = append(matches, note)
		}
	}
	return matches, nil
}
