package cli

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/service"
)

// ShareMemory previews an explicit promotion to active guidance. The private
// note stays inactive. No generated memory store is ever a destination.
func (w Workspace) ShareMemory(ctx context.Context, note models.Memory) (Review, string, error) {
	if err := ctx.Err(); err != nil {
		return Review{}, "", err
	}
	if err := w.checkShare(note); err != nil {
		return Review{}, "", err
	}
	target, err := w.guidanceTarget()
	if err != nil {
		return Review{}, "", err
	}
	base, info, err := w.guidanceRoot(target.name)
	if err != nil {
		return Review{}, "", err
	}
	plan := filesystem.NewPlan(base)
	previous, _, err := plan.Read(target.name)
	if err != nil {
		return Review{}, "", err
	}
	data, err := markdown.WithMemory(previous, note)
	if err != nil {
		return Review{}, "", err
	}
	if len(previous) == 0 && target.header != "" {
		data = append([]byte(target.header), data...)
	}
	file := models.File{Path: target.name, Data: data}
	if service.Sensitive(file) {
		return Review{}, "", errors.New("redact potentially sensitive guidance before sharing")
	}
	check := func(ctx context.Context) error {
		root, current, err := w.guidanceRoot(target.name)
		if err != nil || root != base || !os.SameFile(info, current) {
			return errors.New("provider directory changed, review again")
		}
		return w.verifyGuidance(ctx, base, file, note)
	}
	if err = check(ctx); err != nil {
		return Review{}, "", err
	}
	if err = plan.Add(file, previous); err != nil {
		return Review{}, "", err
	}
	review := Review{plan: plan, Destination: base, check: func() error { return check(context.WithoutCancel(ctx)) }}
	return review, target.warning, nil
}

func (w Workspace) checkShare(note models.Memory) error {
	if _, err := service.Fingerprint(note); err != nil {
		return err
	}
	if note.Scope.Directory != "" {
		return errors.New("cannot widen a directory-specific memory")
	}
	if note.Scope.Project != w.Project || (w.Project == "") != (w.Repo == "") {
		return errors.New("select the matching project and repository or switch to personal scope")
	}
	if len(note.Targets) > 0 && (!slices.Contains(note.Targets, w.Tool) || w.Tool == codexTool && w.Project != "") {
		return errors.New("cannot preserve the note's target restrictions")
	}
	if strings.ContainsRune(note.Content, 0) || strings.Contains(note.Content, "@") ||
		strings.Contains(note.Content, "#[[") {
		return errors.New("review references or binary content before sharing")
	}
	return nil
}

type guidanceFile struct {
	name, header, warning string
}

func (w Workspace) guidanceTarget() (guidanceFile, error) {
	personal := w.Project == ""
	var target guidanceFile
	switch w.Tool {
	case claudeTool:
		target.name = ".claude/rules/cairn.md"
	case codexTool:
		target.name = ".codex/AGENTS.md"
		if !personal {
			target.name = "AGENTS.md"
			target.warning = "AGENTS.md is shared. Claude, Cursor, Kiro and Antigravity may also read it."
		}
	case kiroTool:
		target.name = ".kiro/steering/cairn.md"
		if personal {
			target.name = ".kiro/steering/cairn-personal.md"
		}
		target.header = "---\ninclusion: always\n---\n"
		target.warning = "Kiro CLI v3 steering. Workspace steering may shadow personal files with the same name."
	case cursorTool:
		if personal {
			return target, errors.New("select a project memory for Cursor")
		}
		target.name = ".cursor/rules/cairn.mdc"
		target.header = "---\nalwaysApply: true\n---\n"
		target.warning = "This requests an always-on Cursor project rule. Client activation is unverified."
	case antigravityTool:
		target.name = ".agents/rules/cairn.md"
		if personal {
			target.name = ".gemini/config/rules/cairn.md"
		}
		target.header = "---\ntrigger: always_on\n---\n"
		target.warning = "Antigravity App and CLI may both read this rule."
	default:
		return target, errors.New("choose a supported guidance destination")
	}
	return target, nil
}

func (w Workspace) guidanceRoot(name string) (string, os.FileInfo, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", nil, errors.New("cannot locate personal guidance")
	}
	root := w.Repo
	if w.Project == "" {
		root = home
		if w.Tool == claudeTool && customProfile("CLAUDE_CONFIG_DIR", home, ".claude") ||
			w.Tool == codexTool && customProfile("CODEX_HOME", home, ".codex") {
			return "", nil, errors.New("review the custom profile before sharing personal guidance")
		}
	}
	info, err := os.Lstat(root)
	if err != nil || !info.IsDir() || !filepath.IsAbs(root) || filepath.Dir(root) == root ||
		checkNotePath(root) != nil {
		return "", nil, errors.New("choose an existing directory without links")
	}
	if err = w.checkGuidanceLocation(root, home, name, info); err != nil {
		return "", nil, err
	}
	return root, info, nil
}

// A directory chosen as a repository must not turn project guidance into
// personal guidance (for example, by treating ~/.codex as the project root).
func (w Workspace) checkGuidanceLocation(root, home, name string, current os.FileInfo) error {
	protected := []string{
		cmp.Or(w.Root, filepath.Join(home, ".cairn")),
		filepath.Join(home, ".local", "state", "cairn"),
	}
	if w.Project != "" {
		user, err := os.Stat(home)
		if err != nil || os.SameFile(user, current) ||
			slices.Contains(strings.Split(filepath.ToSlash(root), "/"), ".git") {
			return errors.New("choose a repository separate from home and Git metadata")
		}
		for _, dir := range []string{".claude", ".codex", ".kiro", ".gemini", ".cursor"} {
			protected = append(protected, filepath.Join(home, dir))
		}
		protected = append(protected, os.Getenv("CODEX_HOME"), os.Getenv("CLAUDE_CONFIG_DIR"))
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return errors.New("cannot resolve the provider directory")
	}
	for _, dir := range protected {
		if dir == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil {
			resolved = dir
		}
		rel, err := filepath.Rel(resolved, filepath.Join(resolvedRoot, name))
		if err == nil && filepath.IsLocal(rel) {
			return errors.New("choose a destination outside personal profiles and Cairn storage")
		}
	}
	return nil
}

func customProfile(key, home, dir string) bool {
	value := os.Getenv(key)
	return value != "" && filepath.Clean(value) != filepath.Join(home, dir)
}

func (w Workspace) verifyGuidance(ctx context.Context, base string, file models.File, note models.Memory) error {
	// Reuse native renderer checks for this proposed guidance file. This
	// explicit promotion is independent of staging an imported rule or skill.
	opts := restoreOptions{to: w.Tool, output: base, transfer: transfer{client: w.Client, preview: true}}
	dest, err := opts.destination(io.Discard)
	if err != nil {
		return err
	}
	if w.Tool == codexTool {
		home, err := os.UserHomeDir()
		if err != nil {
			return errors.New("cannot locate Codex profile")
		}
		profileDir := os.Getenv("CODEX_HOME")
		if profileDir == "" {
			profileDir = filepath.Join(home, ".codex")
		}
		dest.Instructions = codex.New(base).WithHome(profileDir)
	}
	if w.Tool == antigravityTool {
		if err = verifyRuleManifest(base, w.Project); err != nil {
			return err
		}
	}
	item := markdown.Document(w.Tool, file.Path, models.Scope{Project: w.Project}, models.Guidance, file.Data)
	item.Revision, item.Updated = note.Revision, note.Updated
	if w.Tool == antigravityTool {
		item.Extensions["antigravity.client"] = w.Client
	}
	files, err := dest.Render(ctx, w.Project, []models.Artifact{item})
	if err != nil {
		return err
	}
	if len(files) != 1 || files[0].Path != file.Path {
		return errors.New("unexpected provider guidance path")
	}
	return nil
}

func verifyRuleManifest(base, project string) error {
	plan := filesystem.NewPlan(base)
	paths := []string{".gemini/config/rules.json"}
	if project != "" {
		paths = []string{
			".agents/rules.json",
			".agent/rules.json",
			"_agents/rules.json",
			"_agent/rules.json",
			".gemini/config.json",
		}
	}
	for _, name := range paths {
		if _, found, err := plan.Read(name); err != nil || found {
			return errors.New("review custom Antigravity rule discovery before sharing")
		}
	}
	return nil
}
