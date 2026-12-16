package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Preferences reads only the approved binding. Older read-only databases have no suggestions.
func (s *Notes) Preferences(ctx context.Context, binding string) (service.Preferences, error) {
	p := service.Preferences{Items: []service.Preference{}}
	if s.empty {
		return p, ctx.Err()
	}
	var ready bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM cairn_schema WHERE version=6)").
		Scan(&ready); err != nil {
		return p, failure(ctx)
	}
	if !ready {
		return p, ctx.Err()
	}
	return readPreferences(ctx, s.DB, binding)
}

type preferenceReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readPreferences(ctx context.Context, db preferenceReader, binding string) (service.Preferences, error) {
	p := service.Preferences{Items: []service.Preference{}}
	var payload string
	err := db.QueryRowContext(ctx, "SELECT revision,payload FROM cairn_preferences WHERE binding=$1", binding).
		Scan(&p.Revision, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return p, nil
	}
	if err != nil || json.Unmarshal([]byte(payload), &p.Items) != nil || p.Check() != nil {
		return service.Preferences{}, failure(ctx)
	}
	return p, nil
}

// SavePreferences compares the last reviewed revision in the write itself.
func (s *Notes) SavePreferences(ctx context.Context, binding string, p service.Preferences) error {
	return writePreferences(ctx, s.DB, binding, p)
}

// SaveMemorySuggestion checks the reviewed memory and preference revisions
// in one transaction. The suggestion keeps that snapshot across later edits.
func (s *Notes) SaveMemorySuggestion(
	ctx context.Context,
	binding string,
	p service.Preferences,
	note models.Memory,
) error {
	return s.reviewSuggestion(ctx, binding, p, note, false, false)
}

// ReviewFoundPreference saves or hides an unreviewed discovery. A prior hide
// invalidates a pending discovery, but cannot block an explicit Memories save.
func (s *Notes) ReviewFoundPreference(
	ctx context.Context, binding string, p service.Preferences, note models.Memory, hide bool,
) error {
	return s.reviewSuggestion(ctx, binding, p, note, true, hide)
}

func (s *Notes) reviewSuggestion(
	ctx context.Context, binding string, p service.Preferences, note models.Memory, found, hide bool,
) error {
	if binding == "" || len(p.Items) == 0 || p.Check() != nil {
		return errors.New("invalid preferences")
	}
	rule := p.Items[len(p.Items)-1]
	if rule.Memory == nil || rule.Memory.ID != note.ID || rule.Memory.Revision != note.Revision ||
		rule.Source != note.Source.Tool || len(rule.Targets) != 0 {
		return errors.New("invalid memory suggestion")
	}
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return failure(ctx)
	}
	defer func() { _ = tx.Rollback() }()
	if err = checkLocal(ctx, tx, note.ID, note); err != nil {
		return err
	}
	before, err := readPreferences(ctx, tx, binding)
	if err != nil || before.Revision != p.Revision-1 || !reflect.DeepEqual(before.Items, p.Items[:len(p.Items)-1]) {
		return errors.New("preferences changed, review the latest list")
	}
	if err = recordWording(ctx, tx, binding, rule.Text, found); err != nil {
		return err
	}
	if !hide {
		if err = writePreferences(ctx, tx, binding, p); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return failure(ctx)
	}
	return nil
}

func writePreferences(ctx context.Context, db executor, binding string, p service.Preferences) error {
	if binding == "" || p.Revision < 1 || p.Check() != nil {
		return errors.New("invalid preferences")
	}
	raw, err := json.Marshal(p.Items)
	if err != nil {
		return errors.New("invalid preferences")
	}
	var result sql.Result
	if p.Revision == 1 {
		result, err = db.ExecContext(
			ctx,
			`INSERT INTO cairn_preferences (binding,revision,payload) VALUES ($1,$2,$3) ON CONFLICT (binding) DO NOTHING`,
			binding,
			p.Revision,
			string(raw),
		)
	} else {
		result, err = db.ExecContext(
			ctx,
			`UPDATE cairn_preferences SET revision=$1,payload=$2 WHERE binding=$3 AND revision=$4`,
			p.Revision,
			string(raw),
			binding,
			p.Revision-1,
		)
	}
	if err != nil {
		return failure(ctx)
	}
	if checkWrite(result) != nil {
		return errors.New("preferences changed, review the latest list")
	}
	return nil
}
