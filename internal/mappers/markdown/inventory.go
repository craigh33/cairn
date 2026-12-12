package markdown

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Inventory maps only named files and retains uninterpretable controls as restricted candidates.
func Inventory(
	ctx context.Context,
	plan *filesystem.Plan,
	scope models.Scope,
	tool string,
	names []string,
	mode func(string, []byte) (string, error),
) ([]models.Artifact, error) {
	var items []models.Artifact
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		data, exists, err := plan.Read(name)
		if err != nil {
			return nil, err
		}
		if !exists {
			continue
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("%s: %w", name, errors.New("empty document"))
		}
		item := Document(tool, name, scope, models.Guidance, data)
		item.Targets = []string{tool}
		activation, err := mode(name, data)
		if err != nil {
			activation = "unresolved"
			item.Warnings = append(item.Warnings, err.Error())
		}
		if activation != "" {
			item.Kind = models.Conditional
			item.Activation = activation
			item.Path = scope.Prefix() + "/rules/" + item.ID + ".md"
		}
		if strings.HasSuffix(name, "AGENTS.md") {
			item.Warnings = append(item.Warnings, "Shared guidance. Check scope and other readers.")
		}
		items = append(items, item)
	}
	return items, nil
}

// Patterns checks a scalar or list of non-empty selectors.
func Patterns(value any) bool {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v) != ""
	case []any:
		for _, entry := range v {
			s, ok := entry.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return false
			}
		}
		return len(v) > 0
	default:
		return false
	}
}
