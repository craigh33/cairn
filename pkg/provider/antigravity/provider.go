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
type Provider struct{ root, client, user string }

// New selects the App or CLI surface.
func New(root, client string) (Provider, error) {
	if client != "app" && client != cliClient {
		return Provider{}, errors.New("choose Antigravity --client app or cli")
	}
	return Provider{root: root, client: client}, nil
}

// WithUser selects an explicit user for read-only repository overrides.
func (p Provider) WithUser(user string) Provider { p.user = user; return p }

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
		return []string{personalRoot}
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
	levels := p.levels(scope)
	inv, err := p.discover(plan, levels, rules)
	if err != nil {
		return nil, err
	}
	if inv.override != "" {
		docs, err := p.personalRules(ctx, plan, levels[0], inv)
		if err != nil {
			return nil, err
		}
		items = append(items, docs...)
	}
	for _, level := range levels {
		names, err := ruleNames(plan, level, inv)
		if err != nil {
			return nil, err
		}
		mode := func(name string, data []byte) (markdown.Activation, error) {
			if standalone(level, name) {
				return markdown.Activation{}, nil
			}
			return mapper.Modular(data)
		}
		docs, err := markdown.Inventory(ctx, plan, level, "antigravity", names, mode)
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

func (p Provider) personalRules(
	ctx context.Context,
	plan *filesystem.Plan,
	scope models.Scope,
	inv inventory,
) ([]models.Artifact, error) {
	mode := func(name string, data []byte) (markdown.Activation, error) {
		if path.Dir(name) == inv.override {
			return mapper.Mode(name, data)
		}
		return mapper.Modular(data)
	}
	docs, err := markdown.Inventory(ctx, plan, scope, "antigravity", inv.personalPaths(), mode)
	if err != nil {
		return nil, err
	}
	for i := range docs {
		p.annotate(&docs[i])
		markPersonal(&docs[i])
	}
	return docs, nil
}

func markPersonal(item *models.Artifact) {
	item.Extensions["antigravity.personal"] = "true"
	item.Warnings = append(item.Warnings, "Repository personal override. Scan only.")
}

func standalone(scope models.Scope, name string) bool {
	if path.Base(name) != "AGENTS.md" && path.Base(name) != "GEMINI.md" {
		return false
	}
	base := scope.Directory
	if scope.Project == "" {
		base = personalBase
	}
	if name == path.Join(base, path.Base(name)) {
		return true
	}
	for _, dir := range locations(scope) {
		if path.Dir(name) == path.Join(scope.Directory, dir) {
			return true
		}
	}
	return false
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
	inv, err := p.discover(plan, levels, skills)
	if err != nil {
		return nil, err
	}
	return p.bundles(ctx, plan, levels, inv)
}

func (p Provider) bundles(
	ctx context.Context,
	plan *filesystem.Plan,
	levels []models.Scope,
	inv inventory,
) ([]models.Artifact, error) {
	repository := levels[0]
	slices.Reverse(levels)
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, errors.New("cannot open skill root")
	}
	defer root.Close()
	var items []models.Artifact
	seen := map[string]string{}
	priority := inv.personalPaths()
	if len(priority) > 0 {
		levels = append([]models.Scope{repository}, levels...)
	}
	for index, level := range levels {
		personal := index == 0 && len(priority) > 0
		names := priority
		if !personal {
			names, err = p.skillNames(plan, level, inv)
		}
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			item, err := agentskills.Bundle(ctx, root, "antigravity", name, level)
			if err != nil {
				return nil, err
			}
			p.describeSkill(&item, name, personal, seen)
			conflict, err := workflowCollision(ctx, plan, levels, path.Base(item.Path))
			if err != nil {
				return nil, err
			}
			if conflict {
				item.Warnings = append(item.Warnings, "Skill shadows a legacy workflow. Review before installation.")
			}
			items = append(items, item)
		}
	}
	return items, nil
}

func (p Provider) skillNames(plan *filesystem.Plan, scope models.Scope, inv inventory) ([]string, error) {
	var names []string
	if scope.Project == "" && p.client == cliClient {
		for _, dir := range []string{".gemini/antigravity-cli/skills", ".gemini/skills"} {
			extra, err := list(plan, dir, skills)
			if err != nil {
				return nil, err
			}
			names = append(names, extra...)
		}
	}
	var defaults []string
	for _, base := range locations(scope) {
		extra, err := list(plan, path.Join(scope.Directory, base, skills), skills)
		if err != nil {
			return nil, err
		}
		defaults = append(defaults, extra...)
	}
	for _, name := range inv.combine(scope, defaults) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func workflowCollision(
	ctx context.Context,
	plan *filesystem.Plan,
	levels []models.Scope,
	command string,
) (bool, error) {
	for _, level := range levels {
		for _, base := range locations(level) {
			for _, dir := range []string{"workflows", "global_workflows"} {
				if err := ctx.Err(); err != nil {
					return false, err
				}
				name := path.Join(level.Directory, base, dir, command+".md")
				exists, err := plan.HasRegularFile(name)
				if err != nil || exists {
					return exists, err
				}
			}
		}
	}
	return false, nil
}

func (p Provider) describeSkill(item *models.Artifact, name string, personal bool, seen map[string]string) {
	item.Targets = []string{"antigravity"}
	item.Extensions["antigravity.client"] = p.client
	if personal {
		markPersonal(item)
	}
	if winner, exists := seen[path.Base(name)]; exists {
		item.Warnings = append(item.Warnings, "Competing skill. Check priority of "+winner+".")
	} else {
		seen[path.Base(name)] = name
	}
}
