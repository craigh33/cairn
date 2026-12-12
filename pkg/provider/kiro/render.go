package kiro

import (
	"bytes"
	"context"
	"errors"
	"path"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/kiro"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

// WithEngine selects the target CLI engine for staging.
func (p Provider) WithEngine(engine string) Provider { p.engine = engine; return p }

// RenderInstruction proposes authored steering in its original scope.
func (p Provider) RenderInstruction(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if p.engine != "v3" {
		return nil, errors.New("select Kiro CLI engine v3 to preserve steering activation")
	}
	if item.Scope.Directory != "" || path.Base(item.Extensions["native.path"]) == "AGENTS.md" {
		return nil, errors.New("shared or nested guidance needs scope review")
	}
	files, err := markdown.Native(ctx, item, "kiro", ".kiro/steering", ".md", mapper.Mode)
	if err != nil {
		return nil, err
	}
	if bytes.Contains(files[0].Data, []byte("#[[")) {
		return nil, errors.New("check Kiro reference base before relocation")
	}
	return files, nil
}

// RenderRule keeps the exact native steering frontmatter.
func (p Provider) RenderRule(ctx context.Context, item models.Artifact) ([]models.File, error) {
	return p.RenderInstruction(ctx, item)
}

// RenderSkill proposes native-only skills without editing agent resources.
func (p Provider) RenderSkill(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if p.engine != "v3" || item.Source.Tool != "kiro" || item.Scope.Directory != "" ||
		path.Dir(item.Extensions["native.path"]) != ".kiro/skills" {
		return nil, errors.New("select a native Kiro skill and engine v3")
	}
	name := path.Join(".agents/skills", path.Base(item.Path), "SKILL.md")
	if _, found, err := filesystem.NewPlan(p.root).Read(name); err != nil || found {
		return nil, errors.New("review competing shared skill")
	}
	return agentskills.Render(item, ".kiro/skills")
}
