package antigravity

import (
	"bytes"
	"context"
	"errors"
	"path"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/antigravity"
	claudepolicy "github.com/craigh33/cairn/internal/mappers/claude"
	codexpolicy "github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

// RenderInstruction stages only known native locations in the original client.
func (p Provider) RenderInstruction(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if item.Extensions["antigravity.personal"] != "" || item.Extensions["antigravity.client"] != p.client {
		return nil, errors.New("select the original Antigravity client")
	}
	name := item.Extensions["native.path"]
	dir, err := ruleDirectory(item.Scope, name)
	if err != nil {
		return nil, err
	}
	files, err := markdown.Native(ctx, item, "antigravity", dir, ".md", mapper.Mode)
	if err != nil {
		return nil, err
	}
	const limit = 24000
	if item.Activation == "manual" && p.client == cliClient {
		return nil, errors.New("manual mentions are unavailable in the Antigravity CLI")
	}
	if len(files[0].Data) > limit || bytes.Contains(files[0].Data, []byte("@")) {
		return nil, errors.New("review references and expanded rule size before staging")
	}
	return files, nil
}

func ruleDirectory(scope models.Scope, name string) (string, error) {
	base := scope.Directory
	if scope.Project == "" {
		base = personalBase
	}
	if base == "" {
		base = "."
	}
	root := path.Join(scope.Directory, locations(scope)[0])
	dir := path.Dir(name)
	if path.Base(name) == "AGENTS.md" || path.Base(name) == "GEMINI.md" {
		if dir == base || dir == root {
			return dir, nil
		}
	} else if dir == path.Join(root, "rules") {
		return dir, nil
	}
	return "", errors.New("custom rule locations require explicit manifest review")
}

// RenderRule preserves trigger metadata and the original resolution base.
func (p Provider) RenderRule(ctx context.Context, item models.Artifact) ([]models.File, error) {
	return p.RenderInstruction(ctx, item)
}

// RenderSkill accepts native bundles and unrestricted project skills in the default root.
func (p Provider) RenderSkill(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if item.Source.Tool == "claude" || item.Source.Tool == "codex" {
		return p.portableSkill(item)
	}
	dir := path.Join(locations(item.Scope)[0], "skills")
	name := path.Base(item.Path)
	if item.Extensions["antigravity.personal"] != "" || item.Source.Tool != "antigravity" ||
		item.Extensions["antigravity.client"] != p.client ||
		item.Extensions["native.path"] != path.Join(item.Scope.Directory, dir, name) {
		return nil, errors.New("review skill client or non-default root")
	}
	if err := p.checkTarget(item); err != nil {
		return nil, err
	}
	item.Files = slices.Clone(item.Files)
	for i, file := range item.Files {
		if file.Path != "SKILL.md" {
			continue
		}
		head, err := agentskills.Frontmatter(file.Data)
		if err != nil {
			return nil, err
		}
		var fields map[string]any
		if yaml.Unmarshal(head, &fields) != nil {
			return nil, errors.New("invalid skill metadata")
		}
		if _, ok := fields["name"]; !ok {
			_, body, _ := bytes.Cut(file.Data, []byte("\n"))
			item.Files[i].Data = append([]byte("---\nname: "+name+"\n"), body...)
		}
	}
	return agentskills.Render(item, dir)
}

func (p Provider) checkTarget(item models.Artifact) error {
	if err := item.Scope.Validate(); err != nil {
		return err
	}
	plan := filesystem.NewPlan(p.root)
	item.Warnings = nil
	if err := workflows(plan, &item); err != nil || len(item.Warnings) > 0 {
		return errors.New("a skill would replace a same-name workflow command")
	}
	levels := p.levels(item.Scope)
	inv, err := p.discover(plan, levels, skills)
	if err != nil {
		return err
	}
	if inv.override != "" {
		return errors.New("review repository personal override before staging")
	}
	target := item.Extensions["native.path"]
	if matches(inv.exclude, target) {
		return errors.New("destination manifest excludes this skill")
	}
	for _, level := range levels {
		if err := p.checkCompetition(plan, level, inv, target); err != nil {
			return err
		}
	}
	return nil
}

func (p Provider) checkCompetition(plan *filesystem.Plan, scope models.Scope, inv inventory, target string) error {
	names, err := p.skillNames(plan, scope, inv)
	if err != nil {
		return err
	}
	for _, candidate := range names {
		if candidate != target && path.Base(candidate) == path.Base(target) {
			return errors.New("competing skill at destination, review discovery order")
		}
	}
	return nil
}

// Both clients can discover the same directory. Recheck the original files
// because a portable manifest cannot override an invocation restriction.
func (p Provider) portableSkill(item models.Artifact) ([]models.File, error) {
	const dir = ".agents/skills"
	source := dir
	if item.Source.Tool == "claude" {
		source = ".claude/skills"
	}
	name := path.Base(item.Path)
	if item.Scope.Project == "" || item.Source.Format != "agent-skills" ||
		item.Extensions["native.path"] != path.Join(item.Scope.Directory, source, name) ||
		item.Extensions["antigravity.personal"] != "" || len(item.Targets) != 0 || item.Activation != "" {
		return nil, errors.New("choose an unrestricted project skill in a standard location for Antigravity")
	}
	check := models.Artifact{Files: item.Files}
	if claudepolicy.ApplyPolicy(&check) != nil || codexpolicy.ApplyPolicy(&check) != nil ||
		check.Activation != "" || len(check.Warnings) > 0 {
		return nil, errors.New("cannot preserve this invocation or tool policy in Antigravity")
	}
	item.Extensions = map[string]string{"native.path": path.Join(item.Scope.Directory, dir, name)}
	if err := p.checkTarget(item); err != nil {
		return nil, err
	}
	return agentskills.Render(item, dir)
}
