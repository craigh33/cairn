package repository

import (
	"context"

	"github.com/craigh33/cairn/pkg/models"
)

// SourceCounts counts private notes in one exact scope without returning note bodies.
func (s *Notes) SourceCounts(ctx context.Context, scope models.Scope) (map[string]int, error) {
	counts := make(map[string]int)
	if s.empty {
		return counts, ctx.Err()
	}
	const query = `SELECT json(payload) -> 'source' ->> 'tool', COUNT(*)
		FROM cairn_notes WHERE project=$1 AND directory=$2 GROUP BY 1`
	rows, err := s.DB.QueryContext(ctx, query, scope.Project, scope.Directory)
	if err != nil {
		return nil, failure(ctx)
	}
	defer rows.Close()
	for rows.Next() {
		var tool string
		var count int
		if rows.Scan(&tool, &count) != nil {
			return nil, failure(ctx)
		}
		counts[tool] = count
	}
	if rows.Err() != nil {
		return nil, failure(ctx)
	}
	return counts, nil
}

// ListBySource returns the notes behind a single provider count in stable order.
func (s *Notes) ListBySource(ctx context.Context, scope models.Scope, tool string) ([]models.Memory, error) {
	return s.list(ctx, `SELECT payload FROM cairn_notes
		WHERE project=$1 AND directory=$2 AND json(payload) -> 'source' ->> 'tool' = $3 ORDER BY id`,
		scope.Project, scope.Directory, tool)
}
