package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	managedKey           = "cairn.managed"
	sharedInstructions   = "AGENTS.md"
	unverifiedActivation = "unresolved"
)

// Adoption is a read-only inventory of personal and project configuration
// eligible for the portable library. Notes are handled by private sync.
type Adoption struct {
	Items         []models.Artifact
	Notices       []string
	Project, Repo string

	workspace Workspace
	enabled   []string
}

// AdoptionScope resolves the explicit binding or the nearest Git marker.
// Inspect only ancestors, stopping before the user's home or volume root.
func (w Workspace) AdoptionScope() (Workspace, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Workspace{}, errors.New("cannot locate home")
	}
	if w.Project == "" && w.Repo == "" {
		w.Repo = nearestRepository(home)
		if w.Repo == "" {
			return w, nil
		}
		// Use the same stable label as a standard Claude memory directory.
		w.Project = topicProject("", checkoutTopics(w.Repo))
	}
	if !models.ValidName(w.Project) || !filepath.IsAbs(w.Repo) || filepath.Dir(w.Repo) == w.Repo ||
		checkNotePath(w.Repo) != nil {
		return Workspace{}, errors.New("select an existing project directory without links")
	}
	info, err := os.Lstat(w.Repo)
	if err != nil || !info.IsDir() {
		return Workspace{}, errors.New("cannot read the project directory")
	}
	if err = w.checkGuidanceLocation(w.Repo, home, sharedInstructions, info); err != nil {
		return Workspace{}, err
	}
	return w, nil
}

func checkoutTopics(repo string) string {
	key := regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(repo, "-")
	return filepath.Join("projects", key, "memory")
}

func nearestRepository(home string) string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	wd, err = filepath.EvalSymlinks(wd)
	if err != nil {
		return ""
	}
	if path, resolveErr := filepath.EvalSymlinks(home); resolveErr == nil {
		home = path
	}
	for dir := wd; dir != home && dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		marker, statErr := os.Lstat(filepath.Join(dir, ".git"))
		if statErr == nil && (marker.IsDir() || marker.Mode().IsRegular()) {
			return dir
		}
		if !errors.Is(statErr, os.ErrNotExist) {
			break
		}
	}
	return ""
}

// Adoption finds new items across enabled agents. A broken profile or skill
// cannot block the remaining readers or replace existing portable entries.
func (w Workspace) Adoption(ctx context.Context, enabled []string) (Adoption, error) {
	a := adoptionScan{Adoption: Adoption{workspace: w, enabled: slices.Clone(enabled)}}
	if err := ctx.Err(); err != nil {
		return Adoption{}, err
	}
	if w.Root == "" || profile().CheckPath(w.Root) != nil {
		return Adoption{}, errors.New("choose a portable library")
	}
	manifest, _, err := dotfiles.Load(filesystem.NewPlan(w.Root))
	if err != nil {
		return Adoption{}, err
	}
	if err = a.scan(ctx, Workspace{}); err != nil {
		return Adoption{}, err
	}
	project, err := w.AdoptionScope()
	if err != nil {
		a.Notices = append(a.Notices, "Project skipped · "+err.Error())
	} else if project.Repo != "" {
		a.Project, a.Repo = project.Project, project.Repo
		if err = a.scan(ctx, project); err != nil {
			return Adoption{}, err
		}
	}
	a.filter(manifest)
	return a.Adoption, ctx.Err()
}

type adoptionScan struct{ Adoption }

func (a *adoptionScan) scan(ctx context.Context, w Workspace) error {
	sources, err := w.Detect(ctx, a.enabled)
	if err != nil {
		return err
	}
	for _, source := range sources {
		if err = ctx.Err(); err != nil {
			return err
		}
		if source.NeedsProject {
			continue
		}
		label := source.Scope + " · " + source.Tool + " · "
		if source.Status == "unavailable" || source.Status == "access denied" {
			a.Notices = append(a.Notices, label+source.Reason)
			continue
		}
		if !source.Configured && !source.Shared {
			continue
		}
		o := transfer{from: source.Tool, repo: w.Repo, project: w.Project}
		switch source.Tool {
		case kiroTool:
			o.client = "v3"
		case antigravityTool:
			o.client = "cli"
		}
		a.read(ctx, o, label)
	}
	return ctx.Err()
}

func (a *adoptionScan) read(ctx context.Context, o transfer, label string) {
	if !safeProfile(o.from) {
		a.Notices = append(a.Notices, label+"choose a profile without links")
		return
	}
	var diagnostics strings.Builder
	reader, err := o.reader(&diagnostics)
	if err != nil {
		a.Notices = append(a.Notices, label+err.Error())
		return
	}
	scope := models.Scope{Project: o.project}
	var items []models.Artifact
	switch provider := reader.(type) {
	case claude.Provider:
		items, err = provider.Scan(ctx, scope)
		if err != nil {
			a.Notices = append(a.Notices, label+err.Error())
			return
		}
	default:
		docs, docErr := reader.Instructions(ctx, scope)
		if docErr != nil {
			a.Notices = append(a.Notices, label+"instructions and rules skipped · "+docErr.Error())
		} else {
			a.Items = append(a.Items, docs...)
		}
		items, err = reader.Skills(ctx, scope)
		if err != nil {
			a.Notices = append(a.Notices, label+"skills skipped · "+err.Error())
			items = nil
		}
	}
	if diagnostics.Len() > 0 && (o.project == "" || o.from == claudeTool) {
		for warning := range strings.SplitSeq(strings.TrimSpace(diagnostics.String()), "\n") {
			a.Notices = append(a.Notices, label+warning)
		}
	}
	for _, item := range items {
		if item.Kind == models.Bundle && len(item.Files) == 1 && item.Files[0].Path == "SKILL.md" &&
			string(item.Files[0].Data) == agentSkill {
			continue
		}
		a.Items = append(a.Items, item)
	}
}

// Reject profile links even when reading project settings from that profile.
// Missing profiles are normal when the only signal was a shared file.
func safeProfile(tool string) bool {
	home, err := os.UserHomeDir()
	if err != nil || checkNotePath(home) != nil {
		return false
	}
	var dir string
	switch tool {
	case codexTool:
		dir = cmp.Or(os.Getenv("CODEX_HOME"), filepath.Join(home, ".codex"))
	case claudeTool:
		dir = cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude"))
	default:
		return true
	}
	_, err = canonical(dir)
	return filepath.IsAbs(dir) && err == nil && checkNotePath(filepath.Dir(dir)) == nil
}

func adoptionPath(e models.Entry) string {
	if e.Scope.Project != "" && e.Extensions["native.path"] == sharedInstructions {
		return e.Scope.Prefix() + "/" + sharedInstructions
	}
	return e.Path
}

func (a *adoptionScan) filter(manifest models.Manifest) {
	existing := map[string]models.Entry{}
	for _, entry := range manifest.Entries {
		existing[entry.Path] = entry
		existing[entry.ID] = entry
		existing[adoptionPath(entry)] = entry
	}
	items := a.Items
	a.Items = nil
	groups := map[string][]models.Artifact{}
	var keys []string
	for _, item := range items {
		key := adoptionPath(item.Entry)
		if _, ok := groups[key]; !ok {
			keys = append(keys, key)
		}
		groups[key] = append(groups[key], item)
	}
	for _, key := range keys {
		item, err := adoptionChoice(groups[key])
		if err != nil {
			a.Notices = append(a.Notices, key+" · "+err.Error())
			continue
		}
		previous, ok := existing[key]
		if !ok {
			previous, ok = existing[item.ID]
		}
		if !ok {
			previous, ok = existing[item.Path]
		}
		if ok {
			a.compare(item, previous)
			continue
		}
		if filesystem.NewPlan(a.workspace.Root).Exists(item.Path) {
			a.Notices = append(a.Notices, item.Path+" · file already exists outside the manifest")
			continue
		}
		item.Extensions[managedKey] = item.Source.Tool
		a.Items = append(a.Items, item)
	}
}

func adoptionChoice(group []models.Artifact) (models.Artifact, error) {
	item := group[0]
	for _, other := range group[1:] {
		if item.Extensions["native.path"] != other.Extensions["native.path"] ||
			!reflect.DeepEqual(item.Files, other.Files) {
			return models.Artifact{}, errors.New("conflicting sources, review individually in Providers")
		}
		// The same .agents bundle can be visible to Antigravity. Preserve
		// the Codex reader's full policy, including disabled/manual use.
		if other.Source.Tool == codexTool || item.Activation == unverifiedActivation {
			item = other
		}
	}
	if len(group) > 1 {
		item.Warnings = append(item.Warnings, "Shared file. Other agents may also read this source.")
	}
	if item.Activation == unverifiedActivation {
		return models.Artifact{}, errors.New("unverified activation, review in Providers")
	}
	if item.Kind != models.Bundle && len(item.Files) == 1 && bytes.Contains(item.Files[0].Data, []byte("<!-- cairn:")) {
		return models.Artifact{}, errors.New("contains a promoted memory, review in Providers")
	}
	if _, err := service.Select([]models.Artifact{item}, []string{item.ID}); err != nil {
		return models.Artifact{}, err
	}
	return item, nil
}

func (a *adoptionScan) compare(item models.Artifact, previous models.Entry) {
	item.Extensions = maps.Clone(item.Extensions)
	if value, ok := previous.Extensions[managedKey]; ok {
		item.Extensions[managedKey] = value
	}
	plan := filesystem.NewPlan(a.workspace.Root)
	if item.ID != previous.ID || dotfiles.Import(plan, []models.Artifact{item}) != nil {
		a.Notices = append(a.Notices, item.Path+" · differs from portable library, kept both copies")
		return
	}
	a.Notices = append(a.Notices, item.Extensions["native.path"]+" · already in the portable library")
}

// Prepare previews one dotfiles update and rechecks source contents and policy
// before committing. The caller can cancel the review without changing files.
func (a Adoption) Prepare(ctx context.Context, ids []string) (Review, error) {
	if err := ctx.Err(); err != nil {
		return Review{}, err
	}
	ids = slices.Clone(ids)
	selected, err := service.Select(a.Items, ids)
	if err != nil {
		return Review{}, err
	}
	if err = profile().CheckPath(a.workspace.Root); err != nil {
		return Review{}, err
	}
	review := Review{plan: filesystem.NewPlan(a.workspace.Root), Destination: a.workspace.Root}
	if err = dotfiles.Import(review.plan, selected); err != nil {
		return Review{}, err
	}
	selected = cloneSelection(selected)
	review.check = func(ctx context.Context) error {
		fresh, scanErr := a.workspace.Adoption(ctx, a.enabled)
		if scanErr != nil {
			return fmt.Errorf("cannot recheck adoption: %w", scanErr)
		}
		current, selectErr := service.Select(fresh.Items, ids)
		if selectErr != nil || a.Repo != fresh.Repo || !reflect.DeepEqual(current, selected) {
			return errors.New("source changed, review the configuration again")
		}
		return nil
	}
	return review, nil
}
