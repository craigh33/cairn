// Package codex discovers local Codex content.
package codex

import (
	"context"

	"github.com/craigh33/cairn/internal/agentskills"
	mapper "github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/pkg/models"
)

// Provider reads from an explicit home or repository root.
type Provider struct{ root, home string }

// New selects a root without reading any files or opening a database.
func New(root string) Provider { return Provider{root: root} }

// Skills returns authored bundles in the selected scope.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := p.CheckPath(p.root); err != nil {
		return nil, err
	}
	items, _, err := agentskills.Ancestors(ctx, p.root, "codex", ".agents/skills", scope, nil)
	if err != nil {
		return nil, err
	}
	cfg, err := p.config()
	if err != nil {
		return nil, err
	}
	for i := range items {
		if err := mapper.ApplyPolicy(&items[i]); err != nil {
			return nil, err
		}
		if err := mapper.CheckTools(&items[i], cfg); err != nil {
			return nil, err
		}
		if p.disabled(items[i], cfg.Skills.Config) {
			items[i].Activation = "disabled"
			items[i].Warnings = append(items[i].Warnings, "Disabled in this Codex profile. Installation is blocked.")
		}
	}
	return items, nil
}
