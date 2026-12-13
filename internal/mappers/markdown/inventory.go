package markdown

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Activation holds the native mode and the fields that determine when it applies.
type Activation struct {
	Mode     string
	Selector string
}

// Selected fingerprints validated selector fields in provider-defined order.
func Selected(mode string, fields ...any) (Activation, error) {
	data, err := json.Marshal(fields)
	if err != nil {
		return Activation{}, fmt.Errorf("encode rule selector: %w", err)
	}
	return Activation{Mode: mode, Selector: fmt.Sprintf("sha256:%x", sha256.Sum256(data))}, nil
}

// Inventory maps only named files and retains uninterpretable controls as restricted candidates.
func Inventory(
	ctx context.Context,
	plan *filesystem.Plan,
	scope models.Scope,
	tool string,
	names []string,
	mode func(string, []byte) (Activation, error),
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
			activation = Activation{Mode: "unresolved"}
			item.Warnings = append(item.Warnings, err.Error())
		}
		if activation.Selector != "" {
			item.Extensions["native.selector"] = activation.Selector
		}
		if activation.Mode != "" {
			item.Kind = models.Conditional
			item.Activation = activation.Mode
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
