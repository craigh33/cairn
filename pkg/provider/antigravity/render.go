package antigravity

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path"
	"path/filepath"
	"slices"

	"go.yaml.in/yaml/v3"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/agentskills/policy"
	"github.com/craigh33/cairn/internal/filesystem"
	mapper "github.com/craigh33/cairn/internal/mappers/antigravity"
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
		return p.portableSkill(ctx, item)
	}
	dir := path.Join(locations(item.Scope)[0], "skills")
	name := path.Base(item.Path)
	if item.Extensions["antigravity.personal"] != "" || item.Source.Tool != "antigravity" ||
		item.Extensions["antigravity.client"] != p.client ||
		item.Extensions["native.path"] != path.Join(item.Scope.Directory, dir, name) {
		return nil, errors.New("review skill client or non-default root")
	}
	if err := p.checkTarget(ctx, item); err != nil {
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

func (p Provider) checkTarget(ctx context.Context, item models.Artifact) error {
	if err := item.Scope.Validate(); err != nil {
		return err
	}
	plan := filesystem.NewPlan(p.root)
	levels := p.levels(item.Scope)
	conflict, err := p.stagingWorkflow(ctx, levels, path.Base(item.Path))
	if err != nil {
		return err
	}
	if conflict {
		return errors.New("a skill would replace a same-name workflow command")
	}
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

// The output may itself be a subdirectory of a checkout. Only workflow
// metadata can be checked above it. Manifest reads and writes stay inside.
func (p Provider) stagingWorkflow(ctx context.Context, levels []models.Scope, command string) (bool, error) {
	scope := levels[0]
	if scope.Project == "" || len(levels) > 1 {
		return workflowCollision(ctx, filesystem.NewPlan(p.root), levels, command)
	}
	output, err := stagingPath(p.root)
	if err != nil {
		return false, err
	}
	workspace := filepath.Join(output, scope.Directory)
	root, err := workflowRoot(ctx, workspace)
	if err != nil {
		return false, err
	}
	if root == "" || root == workspace {
		return workflowCollision(ctx, filesystem.NewPlan(p.root), levels, command)
	}
	rel, err := filepath.Rel(root, workspace)
	if err != nil {
		return false, err
	}
	scope.Directory = filepath.ToSlash(rel)
	return workflowCollision(ctx, filesystem.NewPlan(root), scope.Levels(), command)
}

// A preview can target a new folder. Resolve its existing parent without
// creating the output or treating a dangling link as a new directory.
func stagingPath(dir string) (string, error) {
	output, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(output); errors.Is(err, os.ErrNotExist) {
		parent, err := filepath.EvalSymlinks(filepath.Dir(output))
		if err != nil {
			return "", err
		}
		return filepath.Join(parent, filepath.Base(output)), nil
	}
	return filepath.EvalSymlinks(output)
}

func workflowRoot(ctx context.Context, workspace string) (string, error) {
	for dir := workspace; ; dir = filepath.Dir(dir) {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		marker, err := os.Lstat(filepath.Join(dir, ".git"))
		if err == nil && (marker.IsDir() || marker.Mode().IsRegular()) {
			return dir, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("cannot verify enclosing repository for workflow checks")
		}
		if dir == filepath.Dir(dir) {
			return "", nil
		}
	}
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
func (p Provider) portableSkill(ctx context.Context, item models.Artifact) ([]models.File, error) {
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
	if !policy.Unrestricted(item.Files) {
		return nil, errors.New("cannot preserve this invocation or tool policy in Antigravity")
	}
	item.Extensions = map[string]string{"native.path": path.Join(item.Scope.Directory, dir, name)}
	if err := p.checkTarget(ctx, item); err != nil {
		return nil, err
	}
	return agentskills.Render(item, dir)
}
