package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"unicode"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const discoveryLimit = 128

// PreferenceNotes reads a bounded sample in scope-index order. Limit payload
// size after selecting rows so even a collection of large notes stays bounded.
func (s *Notes) PreferenceNotes(ctx context.Context, project string) ([]models.Memory, bool, error) {
	if s.empty || project == "" {
		return nil, false, ctx.Err()
	}
	const query = `SELECT CASE WHEN length(payload) <= 8192 THEN payload ELSE '' END
 FROM cairn_notes WHERE project=$1 AND directory='' ORDER BY id LIMIT $2`
	rows, err := s.DB.QueryContext(ctx, query, project, discoveryLimit+1)
	if err != nil {
		return nil, false, failure(ctx)
	}
	defer rows.Close()
	var notes []models.Memory
	var partial bool
	for i := 0; rows.Next(); i++ {
		if i == discoveryLimit {
			partial = true
			break
		}
		var body string
		if rows.Scan(&body) != nil {
			return nil, false, failure(ctx)
		}
		if body == "" {
			partial = true
			continue
		}
		note, err := decode(body)
		if err != nil {
			return nil, false, err
		}
		notes = append(notes, note)
	}
	if rows.Err() != nil {
		return nil, false, failure(ctx)
	}
	return notes, partial, nil
}

// Keep review decisions in the private comparison table. Note transfers
// always use absolute paths, so their keys cannot overlap this namespace.
const reviewPrefix = "preference:"

func wordingID(binding, text string) string {
	// Canonicalise each EqualFold class to match preference deduplication.
	key := strings.Map(func(r rune) rune {
		for next := unicode.SimpleFold(r); next != r; next = unicode.SimpleFold(next) {
			if next < r {
				return next
			}
		}
		return r
	}, text)
	return fmt.Sprintf("%x", sha256.Sum256([]byte(binding+"\x00"+key)))
}

// ReviewedWording checks only the supplied candidates, in one database trip.
func (s *Notes) ReviewedWording(ctx context.Context, binding string, texts []string) (map[string]bool, error) {
	seen := make(map[string]bool)
	if len(texts) == 0 {
		return seen, ctx.Err()
	}
	names := make(map[string]string)
	args := []any{reviewPrefix + binding}
	var query strings.Builder
	query.WriteString("SELECT id FROM cairn_note_baselines WHERE checkout=$1 AND id IN (")
	for _, text := range texts {
		id := wordingID(binding, text)
		names[id] = text
		if len(args) > 1 {
			query.WriteByte(',')
		}
		args = append(args, id)
		query.WriteString("$" + strconv.Itoa(len(args)))
	}
	query.WriteByte(')')
	rows, err := s.DB.QueryContext(ctx, query.String(), args...)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if rows.Scan(&id) != nil {
			return nil, failure(ctx)
		}
		seen[names[id]] = true
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return seen, nil
}

func recordWording(ctx context.Context, tx *sql.Tx, binding, text string, fresh bool) error {
	const query = `INSERT INTO cairn_note_baselines(checkout,id,digest)
 VALUES ($1,$2,'reviewed') ON CONFLICT (checkout,id) DO NOTHING`
	result, err := tx.ExecContext(ctx, query, reviewPrefix+binding, wordingID(binding, text))
	if err != nil {
		return failure(ctx)
	}
	if fresh && checkWrite(result) != nil {
		return errors.New("already reviewed, reopen project preferences")
	}
	return nil
}

// SavePreferenceEdit remembers the displaced wording even for preferences
// saved before discovery. The source note may have changed since the snapshot.
func (s *Notes) SavePreferenceEdit(
	ctx context.Context, binding string, before, next service.Preferences, id string,
) error {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	current, err := readPreferences(ctx, tx, binding)
	if err != nil || !reflect.DeepEqual(current, before) || next.Revision != current.Revision+1 {
		return errors.New("preferences changed, review the latest list")
	}
	if err = writePreferences(ctx, tx, binding, next); err != nil {
		return err
	}
	for _, item := range current.Items {
		if item.ID == id {
			if err = recordWording(ctx, tx, binding, item.Text, false); err != nil {
				return err
			}
			break
		}
	}
	if err = tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}
