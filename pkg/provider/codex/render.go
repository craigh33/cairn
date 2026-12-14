package codex

import (
	"bytes"
	"context"
	"errors"
	"path"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/pkg/models"
)

// RenderInstruction proposes an unconditional document after checking precedence.
func (p Provider) RenderInstruction(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if item.Kind != models.Guidance || len(item.Files) != 1 || item.Scope.Validate() != nil {
		return nil, errors.New("invalid instruction")
	}
	if item.Extensions["claude.fallback"] != "" {
		return nil, errors.New("review possible Claude fallback before translating it to Codex guidance")
	}
	data := item.Files[0].Data
	if item.Source.Tool == "claude" && bytes.Contains(data, []byte("@")) {
		return nil, errors.New("review Claude references before translation")
	}
	existing, err := p.Instructions(ctx, item.Scope)
	if err != nil {
		return nil, err
	}
	name := path.Join(item.Scope.Directory, "AGENTS.md")
	budget, err := p.budget(item.Scope)
	if err != nil {
		return nil, err
	}
	for _, doc := range existing {
		if doc.Scope == item.Scope {
			if doc.Extensions["native.path"] != name {
				return nil, errors.New("existing Codex override or fallback would change effective guidance")
			}
			continue
		}
		budget -= len(doc.Files[0].Data)
	}
	if item.Scope.Project != "" && len(data) > budget {
		return nil, errors.New("project instruction byte budget exceeded")
	}
	if item.Scope.Project == "" {
		name = ".codex/AGENTS.md"
	}
	base := p.root
	if item.Scope.Project == "" {
		base = p.profile()
	}
	if _, exists, err := filesystem.NewPlan(base).
		Read(path.Join(item.Scope.Directory, "AGENTS.override.md")); err != nil || exists {
		return nil, errors.New("review existing Codex override")
	}
	return []models.File{{Path: name, Data: data}}, nil
}

// RenderSkill retains explicit-only invocation when creating a Codex bundle.
func (p Provider) RenderSkill(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Only a live, explicitly selected profile participates in installation.
	// Staging in an arbitrary directory must not load the user's configuration.
	if p.home != "" {
		cfg, err := p.config()
		if err != nil {
			return nil, err
		}
		// A translated skill may have originated outside .agents/skills.
		target := path.Join(item.Scope.Directory, ".agents/skills", path.Base(item.Path))
		item.Extensions = map[string]string{"native.path": target}
		if p.disabled(item, cfg.Skills.Config) {
			return nil, errors.New("destination skill is disabled in this Codex profile")
		}
	}
	check := models.Artifact{Files: item.Files}
	if err := mapper.ApplyPolicy(&check); err != nil {
		return nil, err
	}
	if len(check.Warnings) > 0 || check.Activation != item.Activation && item.Source.Tool == "codex" {
		return nil, errors.New("review Codex dependencies or policy")
	}
	if item.Activation == "manual" && check.Activation != "manual" {
		const file = "agents/openai.yaml"
		for _, existing := range item.Files {
			if existing.Path == file {
				return nil, errors.New("review existing Codex policy")
			}
		}
		item.Files = append(
			item.Files,
			models.File{Path: file, Data: []byte("policy:\n  allow_implicit_invocation: false\n")},
		)
	}
	return agentskills.Render(item, ".agents/skills")
}

func (p Provider) budget(scope models.Scope) (int, error) {
	const defaultLimit = 32768
	if scope.Project == "" {
		return defaultLimit, nil
	}
	cfg, err := p.config()
	if err != nil {
		return 0, err
	}
	if cfg.Budget != nil {
		return *cfg.Budget, nil
	}
	return defaultLimit, nil
}
