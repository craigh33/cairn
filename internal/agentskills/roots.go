package agentskills

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// Roots inventories candidate locations in decreasing priority.
func Roots(ctx context.Context, base, tool string, scope models.Scope, roots []string) ([]models.Artifact, error) {
	var items []models.Artifact
	seen := map[string]bool{}
	d := discovery{tool: tool, scope: scope, roots: roots, aliases: map[string]string{}}
	for _, dir := range roots {
		found, err := d.scan(ctx, base, dir)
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
	for i, item := range items {
		name := item.Extensions["native.path"]
		if alias, ok := d.aliases[name]; ok {
			items[i].Warnings = append(
				items[i].Warnings,
				"Also visible at "+alias+". Check Kiro, Codex, Cursor and Antigravity discovery.",
			)
			delete(d.aliases, name)
		}
	}
	if len(d.aliases) > 0 {
		return nil, errors.New("shared skill alias cycle or missing target")
	}
	return items, nil
}

// Skipped counts omitted entries without exposing local paths or link targets.
type Skipped struct {
	Links, Directories, Bundles int
}

// Ancestors preserves authored scopes. With an omission handler it reports invalid bundles and directories and continues.
func Ancestors(
	ctx context.Context,
	base, tool, dir string,
	scope models.Scope,
	omit func(relative, reason string),
) ([]models.Artifact, Skipped, error) {
	if err := scope.Validate(); err != nil {
		return nil, Skipped{}, err
	}
	var result []models.Artifact
	names := map[string]int{}
	d := discovery{tool: tool, omit: omit}
	for _, level := range scope.Levels() {
		d.scope = level
		items, err := d.scan(ctx, base, dir)
		if err != nil && omit != nil && ctx.Err() == nil {
			d.skipped.Directories++
			omit(path.Join(level.Directory, dir), "linked or inaccessible skill directory")
			continue
		}
		if err != nil {
			return nil, Skipped{}, err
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
	return result, d.skipped, nil
}
