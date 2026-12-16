package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Private catalogs share revision storage with checkout preferences. Their
// bindings never overlap a project's recall/<id>.txt key.
const defaultsPrefix = "defaults/"

// Defaults reads a single private profile. A new or older read-only store has
// no personal defaults until its first explicit write.
func (s *Notes) Defaults(ctx context.Context, profile string) (service.Defaults, error) {
	var d service.Defaults
	if !models.ValidName(profile) {
		return d, errors.New("invalid defaults profile")
	}
	d.Items = []service.Default{}
	if s.empty {
		return d, ctx.Err()
	}
	var ready bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM cairn_schema WHERE version=6)").
		Scan(&ready); err != nil {
		return d, failure(ctx)
	}
	if !ready {
		return d, ctx.Err()
	}
	var payload string
	err := s.DB.QueryRowContext(ctx, "SELECT revision,payload FROM cairn_preferences WHERE binding=$1", defaultsPrefix+profile).
		Scan(&d.Revision, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return d, nil
	}
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.DisallowUnknownFields()
	if err != nil || d.Revision < 1 || !utf8.ValidString(payload) || !json.Valid([]byte(payload)) ||
		decoder.Decode(&d.Items) != nil || d.Check() != nil {
		return service.Defaults{}, failure(ctx)
	}
	return d, nil
}

// SaveDefaults atomically creates a catalog or advances its exact reviewed
// revision, including approvals from every checkout in this profile.
func (s *Notes) SaveDefaults(ctx context.Context, profile string, d service.Defaults) error {
	if !models.ValidName(profile) || d.Revision < 1 || d.Check() != nil {
		return errors.New("invalid personal defaults")
	}
	payload, err := json.Marshal(d.Items)
	if err != nil {
		return errors.New("cannot encode personal defaults")
	}
	query := "UPDATE cairn_preferences SET revision=$1,payload=$2 WHERE binding=$3 AND revision=$4"
	args := []any{d.Revision, string(payload), defaultsPrefix + profile}
	if d.Revision == 1 {
		query = "INSERT INTO cairn_preferences (revision,payload,binding) VALUES ($1,$2,$3) ON CONFLICT (binding) DO NOTHING"
	} else {
		args = append(args, d.Revision-1)
	}
	result, err := s.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return failure(ctx)
	}
	if checkWrite(result) != nil {
		return errors.New("personal defaults changed, review the latest list")
	}
	return nil
}
