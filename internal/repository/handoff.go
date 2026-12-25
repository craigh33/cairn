package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/craigh33/cairn/pkg/service"
)

// Handoff returns the latest state, with revision zero for a new binding.
func (s *Notes) Handoff(ctx context.Context, binding string) (service.Handoff, error) {
	var h service.Handoff
	if s.empty {
		return h, ctx.Err()
	}
	var ready bool
	if err := s.DB.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM cairn_schema WHERE version=5)").
		Scan(&ready); err != nil {
		return h, failure(ctx)
	}
	if !ready {
		return h, ctx.Err()
	}
	err := s.DB.QueryRowContext(ctx, "SELECT revision, summary FROM cairn_handoffs WHERE binding=$1", binding).
		Scan(&h.Revision, &h.Text)
	if errors.Is(err, sql.ErrNoRows) {
		return service.Handoff{}, nil
	}
	if err != nil {
		return service.Handoff{}, failure(ctx)
	}
	if strings.HasPrefix(binding, service.BranchHandoffPrefix) {
		var record service.Handoff
		if json.Unmarshal([]byte(h.Text), &record) != nil || record.Revision != h.Revision ||
			(record.Text != "") != (record.Base != "") {
			return service.Handoff{}, failure(ctx)
		}
		h = record
	}
	if h.Check() != nil {
		return service.Handoff{}, failure(ctx)
	}
	return h, nil
}

// SaveHandoff atomically creates the first revision or advances the previous one.
func (s *Notes) SaveHandoff(ctx context.Context, binding string, h service.Handoff) error {
	if binding == "" || h.Revision < 1 || h.Check() != nil {
		return errors.New("invalid handoff")
	}
	query := `UPDATE cairn_handoffs SET summary=$1,revision=$2 WHERE binding=$3 AND revision=$4`
	summary := h.Text
	if strings.HasPrefix(binding, service.BranchHandoffPrefix) {
		raw, err := json.Marshal(h)
		if err != nil || (h.Text != "") != (h.Base != "") {
			return errors.New("invalid branch handoff")
		}
		summary = string(raw)
	} else if h.Base != "" {
		return errors.New("handoff requires a branch binding")
	}
	args := []any{summary, h.Revision, binding}
	if h.Revision == 1 {
		query = `INSERT INTO cairn_handoffs (summary,revision,binding) VALUES ($1,$2,$3) ON CONFLICT (binding) DO NOTHING`
	} else {
		args = append(args, h.Revision-1)
	}
	result, err := s.DB.ExecContext(ctx, query, args...)
	if err != nil {
		return failure(ctx)
	}
	if err = checkWrite(result); err != nil {
		return errors.New("handoff changed, review the latest version")
	}
	return nil
}
