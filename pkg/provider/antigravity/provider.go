// Package antigravity inventories local App and CLI customisations.
package antigravity

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/antigravity"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

const cliClient = "cli"

// Provider limits discovery to a single workspace or personal profile.
type Provider struct{ root, client string }

// New selects the App or CLI surface.
func New(root, client string) (Provider, error) {
	if client != "app" && client != cliClient {
		return Provider{}, errors.New("choose Antigravity --client app or cli")
	}
	return Provider{root: root, client: client}, nil
}

func (p Provider) levels(scope models.Scope) []models.Scope {
	levels := scope.Levels()
	for i, level := range slices.Backward(levels) {
		if _, err := os.Lstat(filepath.Join(p.root, level.Directory, ".git")); err == nil {
			return levels[i:]
		}
	}
	return levels[len(levels)-1:]
}

func locations(scope models.Scope) []string {
	if scope.Project == "" {
		return []string{".gemini/config"}
	}
	return []string{".agents", ".agent", "_agents", "_agent"}
}

// Instructions accumulates standalone instructions and modular rules.
func (p Provider) Instructions(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	plan := filesystem.NewPlan(p.root)
	var items []models.Artifact
	for _, level := range p.levels(scope) {
		names, err := ruleNames(plan, level)
		if err != nil {
			return nil, err
		}
		docs, err := markdown.Inventory(ctx, plan, level, "antigravity", names, mapper.Mode)
		if err != nil {
			return nil, err
		}
		for i := range docs {
			p.annotate(&docs[i])
		}
		items = append(items, docs...)
	}
	return items, nil
}

func (p Provider) annotate(item *models.Artifact) {
	const limit = 24000
	item.Extensions["antigravity.client"] = p.client
	if item.Activation == "manual" && p.client == cliClient {
		item.Warnings = append(item.Warnings, "CLI rule mentions are unavailable.")
	}
	if len(item.Files[0].Data) > limit || bytes.Contains(item.Files[0].Data, []byte("@")) {
		item.Warnings = append(item.Warnings, "Check references and expanded rule size before transfer.")
	}
}

// Skills inventories candidate roots and warns about legacy workflows.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	plan := filesystem.NewPlan(p.root)
	levels := p.levels(scope)
	slices.Reverse(levels)
	var items []models.Artifact
	for _, level := range levels {
		roots, err := p.skillRoots(plan, level)
		if err != nil {
			return nil, err
		}
		found, err := agentskills.Roots(ctx, p.root, "antigravity", level, roots)
		if err != nil {
			return nil, err
		}
		for i := range found {
			item := &found[i]
			item.Extensions["antigravity.client"] = p.client
			if err := workflows(plan, item); err != nil {
				return nil, err
			}
		}
		items = append(items, found...)
	}
	return items, nil
}
func (p Provider) skillRoots(plan *filesystem.Plan, scope models.Scope) ([]string, error) {
	var roots []string
	if scope.Project == "" && p.client == cliClient {
		roots = []string{".gemini/antigravity-cli/skills", ".gemini/skills"}
	}
	for _, dir := range locations(scope) {
		if _, found, err := plan.Read(path.Join(scope.Directory, dir, "skills.json")); err != nil || found {
			return nil, errors.New("review custom Antigravity skill manifest before import")
		}
		roots = append(roots, path.Join(dir, "skills"))
	}
	return roots, nil
}
func workflows(plan *filesystem.Plan, item *models.Artifact) error {
	for _, base := range locations(item.Scope) {
		for _, dir := range []string{"workflows", "global_workflows"} {
			name := path.Join(item.Scope.Directory, base, dir, path.Base(item.Path)+".md")
			_, exists, err := plan.Read(name)
			if err != nil {
				return err
			}
			if exists {
				item.Warnings = append(item.Warnings, "Skill shadows a legacy workflow. Review before installation.")
			}
		}
	}
	return nil
}
