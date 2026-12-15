package service

import (
	"context"
	"errors"
	"slices"

	"github.com/craigh33/cairn/pkg/models"
)

// InstructionRenderer produces inactive file proposals for guidance.
type InstructionRenderer interface {
	RenderInstruction(context.Context, models.Artifact) ([]models.File, error)
}

// RuleRenderer preserves native activation and the original scope.
type RuleRenderer interface {
	RenderRule(context.Context, models.Artifact) ([]models.File, error)
}

// SkillRenderer translates a whole bundle without installing it.
type SkillRenderer interface {
	RenderSkill(context.Context, models.Artifact) ([]models.File, error)
}

// Renderers holds the destination capabilities. Nil means unsupported.
type Renderers struct {
	Tool         string
	Instructions InstructionRenderer
	Rules        RuleRenderer
	Skills       SkillRenderer
}

// Render refuses unsupported or out-of-scope transfers before staging any files.
func (r Renderers) Render(ctx context.Context, project string, items []models.Artifact) ([]models.File, error) {
	var files []models.File
	paths := map[string]bool{}
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if item.Scope.Project != project || item.Validate() != nil {
			return nil, errors.New("select entries matching the destination scope")
		}
		if item.Source.Tool != r.Tool && !crossCompatible(item, r.Tool) {
			return nil, errors.New("source has no verified translation")
		}
		if len(item.Targets) > 0 && !slices.Contains(item.Targets, r.Tool) {
			return nil, errors.New("destination cannot preserve native restrictions")
		}
		result, err := r.render(ctx, item)
		if err != nil {
			return nil, err
		}
		for _, file := range result {
			if !models.ValidPath(file.Path) || paths[file.Path] {
				return nil, errors.New("conflicting or invalid output paths")
			}
			paths[file.Path] = true
			files = append(files, file)
		}
	}
	return files, nil
}

func (r Renderers) render(ctx context.Context, item models.Artifact) ([]models.File, error) {
	switch item.Kind {
	case models.Note:
		return nil, errors.New("notes are inactive and cannot be installed as guidance")
	case models.Guidance:
		if r.Instructions != nil {
			return r.Instructions.RenderInstruction(ctx, item)
		}
	case models.Conditional:
		if r.Rules != nil {
			return r.Rules.RenderRule(ctx, item)
		}
	case models.Bundle:
		if r.Skills != nil {
			return r.Skills.RenderSkill(ctx, item)
		}
	}
	return nil, errors.New("unsupported content or activation for destination")
}

const (
	claudeAgent      = "claude"
	codexAgent       = "codex"
	antigravityAgent = "antigravity"
)

func crossCompatible(item models.Artifact, to string) bool {
	from := item.Source.Tool
	if to == antigravityAgent {
		return item.Kind == models.Bundle && item.Scope.Project != "" && (from == claudeAgent || from == codexAgent)
	}
	return (from == claudeAgent && to == codexAgent) || (from == codexAgent && to == claudeAgent)
}
