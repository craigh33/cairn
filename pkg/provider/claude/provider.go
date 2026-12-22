// Package claude discovers local Claude Code content.
package claude

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/craigh33/cairn/internal/agentskills"
	mapper "github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Provider reads from an explicit home or repository root.
type Provider struct {
	root, config string
	diagnostics  io.Writer
	skipped      *omissions
}

// New selects a root without reading any files or opening a database.
func New(root string) Provider { return Provider{root: root} }

type omissions struct {
	instructions, rules int
	skills              agentskills.Skipped
	details             []string
}

func (o *omissions) add(name, reason string) {
	const maxDetails = 20
	if len(o.details) >= maxDetails {
		if len(o.details) == maxDetails {
			o.details = append(o.details, "Additional skipped entries omitted.")
		}
		return
	}
	const hidden = "[path hidden]"
	for part := range strings.SplitSeq(name, "/") {
		if part != ".claude" && (!models.ValidName(part) || strings.HasPrefix(strings.ToLower(part), "sk-")) {
			name = hidden
			break
		}
	}
	const maxPath = 160
	if len(name) > maxPath || service.Sensitive(models.File{Path: name, Data: []byte(name)}) {
		name = hidden
	}
	lower := strings.ToLower(name)
	for _, marker := range []string{"secret", "token", "password", "credential", "private", "api-key", "api_key", "id_rsa"} {
		if strings.Contains(lower, marker) {
			name = hidden
			break
		}
	}
	o.details = append(o.details, "  "+name+" · "+reason)
}

func (o *omissions) write(w io.Writer) error {
	for _, issue := range []struct {
		count   int
		message string
	}{
		{o.instructions, "Skipped Claude instructions (%d). Check links and permissions."},
		{o.rules, "Skipped Claude rules (%d). Check links, permissions and rule headers."},
		{o.skills.Directories, "Skipped Claude skill directories (%d). Check links and permissions."},
		{o.skills.Bundles, "Skipped Claude skills (%d). Check bundle links, files and SKILL.md headers."},
	} {
		if issue.count > 0 {
			if _, err := fmt.Fprintf(w, issue.message+"\n", issue.count); err != nil {
				return errors.New("cannot write Claude diagnostics")
			}
		}
	}
	if len(o.details) > 0 {
		if _, err := fmt.Fprintln(w, strings.Join(o.details, "\n")); err != nil {
			return errors.New("cannot write Claude diagnostics")
		}
	}
	return nil
}

// Scan inventories readable configuration for review. It skips unreadable entries,
// reports counts through WithDiagnostics and refuses linked profile roots.
func (p Provider) Scan(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	for _, level := range scope.Levels() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		dir := filepath.Join(p.root, level.Directory, ".claude")
		if scope.Project == "" && p.config != "" {
			dir = p.config
		}
		if err := checkDirectory(dir); err != nil && !errors.Is(err, os.ErrNotExist) {
			if scope.Project == "" && p.config != "" {
				return nil, errors.New("CLAUDE_CONFIG_DIR must be a readable directory without links")
			}
			return nil, errors.New("check .claude and its parent directories for links or missing access")
		}
	}
	p.skipped = &omissions{}
	items, err := p.Instructions(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("instructions and rules: %w", err)
	}
	skills, err := p.Skills(ctx, scope)
	if err != nil {
		return nil, fmt.Errorf("skills: %w", err)
	}
	if p.diagnostics != nil {
		if err := p.skipped.write(p.diagnostics); err != nil {
			return nil, err
		}
	}
	return append(items, skills...), ctx.Err()
}

// Skills returns authored bundles in the selected scope, skipping unsupported
// top-level links without following them or accepting links inside a bundle.
func (p Provider) Skills(ctx context.Context, scope models.Scope) ([]models.Artifact, error) {
	base, dir := p.root, ".claude/skills"
	if p.config != "" && scope.Project == "" {
		base, dir = p.config, "skills"
	}
	var omit func(string, string)
	if p.skipped != nil {
		omit = p.skipped.add
	}
	items, skipped, err := agentskills.Ancestors(ctx, base, "claude", dir, scope, omit)
	if err != nil {
		return nil, err
	}
	if skipped.Links > 0 && p.diagnostics != nil {
		const warning = "Skipped Claude skill links (%d). Review the original folders and scan their provider.\n"
		if _, err = fmt.Fprintf(p.diagnostics, warning, skipped.Links); err != nil {
			return nil, errors.New("cannot write Claude diagnostics")
		}
	}
	valid := items[:0]
	for i := range items {
		if p.config != "" && scope.Project == "" {
			name := path.Base(items[i].Path)
			relative := path.Join(".claude/skills", name)
			items[i].ID = models.StableID("claude", scope, relative)
			items[i].Extensions["native.path"] = relative
		}
		if err := mapper.ApplyPolicy(&items[i]); err != nil {
			if p.skipped == nil {
				return nil, err
			}
			skipped.Bundles++
			p.skipped.add(path.Join(items[i].Scope.Directory, dir, path.Base(items[i].Path), "SKILL.md"), err.Error())
			continue
		}
		valid = append(valid, items[i])
	}
	items = valid
	if p.skipped != nil {
		p.skipped.skills = skipped
	}
	if scope.Project != "" && p.config != "" {
		p.warnPersonal(items)
	}
	return items, nil
}

// WithConfigDir selects an explicit personal configuration directory.
func (p Provider) WithConfigDir(dir string) Provider { p.config = dir; return p }

// WithDiagnostics reports skipped files and links. Scan includes safe relative names only.
func (p Provider) WithDiagnostics(w io.Writer) Provider { p.diagnostics = w; return p }

func (p Provider) warnPersonal(items []models.Artifact) {
	for i, item := range items {
		dir := filepath.Join(p.config, "skills", path.Base(item.Path))
		if !safeDirectory(dir) {
			continue
		}
		if info, err := os.Lstat(filepath.Join(dir, "SKILL.md")); err == nil && info.Mode().IsRegular() {
			items[i].Warnings = append(
				items[i].Warnings,
				"A personal skill has the same name and can shadow this project skill.",
			)
		}
	}
}
