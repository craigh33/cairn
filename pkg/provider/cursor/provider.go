// Package cursor reads project rules and skills from a selected workspace.
package cursor

import (
	"context"
	"errors"
	"path"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/cursor"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

// Provider reads one project without accessing user settings.
type Provider struct{ root string }

// New selects the checkout to inspect.
func New(root string) Provider { return Provider{root: root} }

// Instructions retains rule scope and reports ambiguous legacy candidates.
func (p Provider) Instructions(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if scope.Project == "" {
		return nil, errors.New("select a project for Cursor")
	}
	plan := filesystem.NewPlan(p.root)
	var items []models.Artifact
	for _, level := range scope.Levels() {
		names, err := plan.List(path.Join(level.Directory, ".cursor/rules"), ".mdc")
		if err != nil {
			return nil, err
		}
		if level.Directory == "" {
			names = append(names, "AGENTS.md", ".cursorrules")
		}
		docs, err := markdown.Inventory(ctx, plan, level, "cursor", names, mapper.Mode)
		if err != nil {
			return nil, err
		}
		for i := range docs {
			docs[i].Warnings = append(docs[i].Warnings, "Verify Cursor editor or CLI activation and precedence.")
		}
		items = append(items, docs...)
	}
	return items, nil
}

// Skills limits discovery to project-owned Cursor directories.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if scope.Project == "" {
		return nil, errors.New("select a project for Cursor")
	}
	items, err := agentskills.Roots(ctx, p.root, "cursor", scope, []string{".cursor/skills"})
	if err != nil {
		return nil, err
	}
	for i := range items {
		if err := mapper.Policy(&items[i]); err != nil {
			return nil, err
		}
	}
	return items, nil
}
