// Package kiro inventories authored steering and skills.
package kiro

import (
	"bytes"
	"context"
	"path"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/kiro"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

// Provider reads an explicit user home or workspace.
type Provider struct {
	root, engine, home string
	shared             bool
}

// New uses Kiro-native skill roots only.
func New(root string) Provider { return Provider{root: root} }

// WithSharedSkills includes shared roots on Kiro CLI 3.7.1 or newer.
func (p Provider) WithSharedSkills() Provider { p.shared = true; return p }

// WithHome selects a separate personal root for name collision checks.
func (p Provider) WithHome(home string) Provider { p.home = home; return p }

// Instructions discovers steering and ancestral AGENTS files.
func (p Provider) Instructions(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	plan := filesystem.NewPlan(p.root)
	names, err := plan.List(".kiro/steering", ".md")
	if err != nil {
		return nil, err
	}
	base := models.Scope{Project: scope.Project}
	items, err := markdown.Inventory(ctx, plan, base, "kiro", names, mapper.Mode)
	if err != nil {
		return nil, err
	}
	for i, item := range items {
		if p.conflict(scope, item.Extensions["native.path"]) {
			items[i].Warnings = append(
				items[i].Warnings,
				"Workspace steering may override a personal file with the same name.",
			)
		}
		if bytes.Contains(item.Files[0].Data, []byte("#[[")) {
			items[i].Warnings = append(items[i].Warnings, "Check reference base. Referenced files were not read.")
		}
	}
	if scope.Project != "" {
		for _, level := range scope.Levels() {
			files, err := markdown.Inventory(
				ctx,
				plan,
				level,
				"kiro",
				[]string{path.Join(level.Directory, "AGENTS.md")},
				mapper.Mode,
			)
			if err != nil {
				return nil, err
			}
			items = append(items, files...)
		}
	}
	return items, nil
}

// Skills preserves competing bundles in native-first order.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	scope.Directory = ""
	roots := []string{".kiro/skills"}
	if p.shared {
		roots = append(roots, ".agents/skills")
	}
	items, err := agentskills.Roots(ctx, p.root, "kiro", scope, roots)
	if err != nil {
		return nil, err
	}
	seen := map[string]string{}
	for i, item := range items {
		name := path.Base(item.Path)
		if first, ok := seen[name]; ok {
			items[i].Warnings = append(items[i].Warnings, "Shadowed by "+first+" under Kiro CLI discovery rules.")
			continue
		}
		seen[name] = item.Extensions["native.path"]
		for _, dir := range roots {
			if p.conflict(scope, path.Join(dir, path.Base(item.Path), "SKILL.md")) {
				items[i].Warnings = append(
					items[i].Warnings,
					"Workspace skill takes priority over a personal skill of this name.",
				)
				break
			}
		}
	}
	return items, nil
}

func (p Provider) conflict(scope models.Scope, name string) bool {
	return scope.Project != "" && p.home != "" && filesystem.NewPlan(p.home).Exists(name)
}
