package agentskills

import (
	"context"
	"path"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// Roots inventories candidate locations in decreasing priority.
func Roots(ctx context.Context, base, tool string, scope models.Scope, roots []string) ([]models.Artifact, error) {
	var items []models.Artifact
	seen := map[string]bool{}
	for _, dir := range roots {
		found, err := Discover(ctx, base, tool, dir, scope)
		if err != nil {
			return nil, err
		}
		for _, item := range found {
			name := path.Base(item.Path)
			item.Extensions = map[string]string{"native.path": path.Join(scope.Directory, dir, name)}
			item.Targets = []string{tool}
			if seen[name] {
				item.Warnings = append(
					item.Warnings,
					"Competing skill of the same name. Verify precedence before selecting.",
				)
			}
			if strings.HasPrefix(dir, ".agents/") {
				item.Warnings = append(
					item.Warnings,
					"Shared skill directory. Check Codex, Kiro and Antigravity discovery.",
				)
			}
			seen[name] = true
			items = append(items, item)
		}
	}
	return items, nil
}

// Ancestors keeps every same-name candidate at its authored scope.
func Ancestors(ctx context.Context, base, tool, dir string, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	var result []models.Artifact
	names := map[string]int{}
	for _, level := range scope.Levels() {
		items, err := Discover(ctx, base, tool, dir, level)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			names[path.Base(item.Path)]++
		}
		result = append(result, items...)
	}
	for i, item := range result {
		if names[path.Base(item.Path)] > 1 {
			result[i].Warnings = append(result[i].Warnings, "Multiple scopes supply this skill. Review shadowing.")
		}
	}
	return result, nil
}
