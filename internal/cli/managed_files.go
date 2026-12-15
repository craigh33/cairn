package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/service"
)

// ManagedRoot resolves a personal destination or an explicitly bound project.
// Never fall back to the current directory for a missing project binding.
func (w Workspace) ManagedRoot() (string, error) {
	if (w.Project == "") != (w.Repo == "") || (models.Scope{Project: w.Project}).Validate() != nil {
		return "", errors.New("select a project and its repository together")
	}
	root, _, err := w.guidanceRoot("")
	return root, err
}

// ManagedFiles previews a single portable record for the selected provider.
// Paths are relative to ManagedRoot. The caller checks bindings and baselines.
func (w Workspace) ManagedFiles(ctx context.Context, item models.Artifact) ([]models.File, error) {
	if item.Scope.Project != w.Project {
		return nil, errors.New("select the original project scope")
	}
	if err := checkManagedRecord(item, w.Tool); err != nil {
		return nil, err
	}
	root, err := w.ManagedRoot()
	if err != nil {
		return nil, err
	}
	dest, err := w.managedDestination(root, item)
	if err != nil {
		return nil, err
	}
	files, err := dest.Render(ctx, w.Project, []models.Artifact{item})
	if err != nil {
		return nil, err
	}
	plan := filesystem.NewPlan(root)
	for _, file := range files {
		if err = w.checkManagedFile(plan, item, file); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func checkManagedRecord(item models.Artifact, tool string) error {
	name := item.Extensions["native.path"]
	if item.Validate() != nil || !models.ValidPath(name) || !strings.HasPrefix(item.Path, item.Scope.Prefix()+"/") ||
		item.ID != models.StableID(item.Source.Tool, item.Scope, name) {
		return errors.New("review the record scope and original path")
	}
	if _, err := service.Select([]models.Artifact{item}, []string{item.ID}); err != nil {
		return err
	}
	if item.Kind == models.Bundle {
		return checkManagedSkill(item)
	}
	const unresolved = "unresolved"
	if item.Source.Format != markdownFormat || len(item.Files) != 1 || item.Activation == unresolved {
		return errors.New("review invalid document or activation")
	}
	data := item.Files[0].Data
	if !utf8.Valid(data) || len(bytes.TrimSpace(data)) == 0 || bytes.IndexByte(data, 0) >= 0 {
		return errors.New("expected non-empty Markdown")
	}
	dir := item.Scope.Directory
	if tool == codexTool && item.Scope.Project != "" && len(item.Targets) > 0 {
		return errors.New("cannot preserve target restrictions in shared project instructions")
	}
	if item.Source.Tool == codexTool && name != path.Join(dir, "AGENTS.md") {
		return errors.New("review Codex overrides and fallback filenames separately")
	}
	if item.Source.Tool == claudeTool && tool != claudeTool {
		expected := path.Join(dir, "CLAUDE.md")
		if item.Scope.Project == "" {
			expected = ".claude/CLAUDE.md"
		}
		if name != expected {
			return errors.New("only primary Claude instructions can be translated")
		}
	}
	return nil
}

func checkManagedSkill(item models.Artifact) error {
	if item.Source.Format != "agent-skills" {
		return errors.New("review the original skill format")
	}
	var dir string
	switch item.Source.Tool {
	case claudeTool:
		dir = ".claude/skills"
	case codexTool:
		dir = ".agents/skills"
	default:
		// Other native renderers enforce their own discovery roots and client.
		return nil
	}
	if item.Extensions["native.path"] != path.Join(item.Scope.Directory, dir, path.Base(item.Path)) ||
		len(item.Targets) != 0 {
		return errors.New("review the original skill location and invocation restrictions")
	}
	return nil
}

func (w Workspace) managedDestination(root string, item models.Artifact) (service.Renderers, error) {
	o := restoreOptions{to: w.Tool, output: root, transfer: transfer{client: w.Client}}
	switch w.Tool {
	case kiroTool:
		o.client = cmp.Or(w.Client, "v3")
	case antigravityTool:
		o.client = cmp.Or(w.Client, "cli")
		if item.Kind != models.Bundle {
			if err := verifyRuleManifest(root, w.Project); err != nil {
				return service.Renderers{}, err
			}
		}
	}
	dest, err := o.destination(io.Discard)
	if err != nil {
		return dest, err
	}
	switch w.Tool {
	case codexTool:
		home, err := os.UserHomeDir()
		if err != nil {
			return dest, errors.New("cannot locate Codex profile")
		}
		dir := cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex"))
		if _, err = canonical(dir); err != nil || !filepath.IsAbs(dir) || checkNotePath(filepath.Dir(dir)) != nil {
			return dest, errors.New("choose a Codex profile without links")
		}
		p := codex.New(root).WithHome(dir)
		dest.Instructions, dest.Skills = p, p
	case claudeTool:
		if w.Project != "" && item.Source.Tool == claudeTool {
			dest.Instructions = managedClaude{root, dest.Instructions}
		}
	}
	return dest, nil
}

type managedClaude struct {
	root     string
	renderer service.InstructionRenderer
}

// RenderInstruction preserves the original project file, including .claude/CLAUDE.md.
// Updating an existing file alongside AGENTS.md does not change Claude fallback.
func (c managedClaude) RenderInstruction(ctx context.Context, item models.Artifact) ([]models.File, error) {
	dir, name := item.Scope.Directory, item.Extensions["native.path"]
	alternate := ".claude/CLAUDE.md"
	switch name {
	case path.Join(dir, "CLAUDE.md"):
	case path.Join(dir, alternate):
		alternate = "CLAUDE.md"
	default:
		return c.renderer.RenderInstruction(ctx, item)
	}
	plan := filesystem.NewPlan(c.root)
	_, found, err := plan.Read(name)
	if err != nil {
		return nil, err
	}
	if !found && alternate != "CLAUDE.md" {
		return c.renderer.RenderInstruction(ctx, item)
	}
	checks := []string{alternate, "CLAUDE.local.md"}
	if !found {
		checks = append(checks, "AGENTS.md")
	}
	for _, level := range item.Scope.Levels() {
		for _, other := range checks {
			if _, exists, readErr := plan.Read(path.Join(level.Directory, other)); readErr != nil || exists {
				return nil, errors.New("review additional Claude instructions before updating")
			}
		}
	}
	data := item.Files[0].Data
	if bytes.Contains(data, []byte("@")) || item.Extensions["claude.fallback"] != "" {
		return nil, errors.New("review Claude references or fallback before updating")
	}
	return []models.File{{Path: name, Data: data}}, nil
}

func (w Workspace) checkManagedFile(plan *filesystem.Plan, item models.Artifact, file models.File) error {
	name := item.Extensions["native.path"]
	if item.Kind != models.Bundle && w.Tool == codexTool && w.Project == "" {
		name = path.Join(".codex", name)
	}
	if item.Source.Tool == w.Tool && file.Path != name &&
		(item.Kind != models.Bundle || !strings.HasPrefix(file.Path, name+"/")) {
		return errors.New("cannot change the original provider location")
	}
	base, _, err := w.guidanceRoot(file.Path)
	if err != nil {
		return err
	}
	if w.Project != "" && item.Scope.Directory != "" {
		if err = checkNotePath(filepath.Join(base, item.Scope.Directory)); err != nil {
			return errors.New("choose an existing project subdirectory outside private stores")
		}
	}
	old, _, err := plan.Read(file.Path)
	if err != nil {
		return err
	}
	if service.Sensitive(models.File{Path: file.Path, Data: old}) {
		return errors.New("review potentially private provider content before updating")
	}
	return nil
}
