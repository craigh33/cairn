package cli

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/service"
)

// GuidanceReview holds an explicit provider export and its private agreement.
type GuidanceReview struct {
	workspace       Workspace
	history         repository.History
	comparison      service.Comparison
	plan            *filesystem.Plan
	folder          os.FileInfo
	destination     string
	before          []byte
	file            models.File
	warning         string
	block, proposed []byte
}

// EditedGuidanceError keeps a read-only comparison out of diagnostic output.
type EditedGuidanceError struct{ Diff string }

func (*EditedGuidanceError) Error() string { return "review the edited provider block before sharing" }

// ShareMemory previews one active block. Generated memory stores are never destinations.
func (w Workspace) ShareMemory(ctx context.Context, db *repository.Notes, note models.Memory) (GuidanceReview, error) {
	if err := w.checkShare(ctx, db, note); err != nil {
		return GuidanceReview{}, err
	}
	target, err := w.guidanceTarget()
	if err != nil {
		return GuidanceReview{}, err
	}
	base, info, err := w.guidanceRoot(target.name)
	if err != nil {
		return GuidanceReview{}, err
	}
	p := GuidanceReview{
		workspace:   w,
		folder:      info,
		destination: base,
		plan:        filesystem.NewPlan(base),
		warning:     target.warning,
	}
	p.before, _, err = p.plan.Read(target.name)
	if err != nil {
		return GuidanceReview{}, err
	}
	if service.Sensitive(models.File{Path: target.name, Data: p.before}) ||
		service.Sensitive(models.File{Path: target.name, Data: []byte(note.Content)}) {
		return GuidanceReview{}, errors.New("redact potentially sensitive guidance before sharing")
	}
	p.block, err = markdown.MemoryBlock(p.before, note.ID)
	if err != nil && len(p.block) > 0 {
		wanted, renderErr := markdown.WithMemory(nil, note)
		if renderErr != nil {
			return GuidanceReview{}, renderErr
		}
		diff := udiff.Unified(target.name, "Private memory", string(p.block)+"\n", string(wanted))
		return GuidanceReview{}, &EditedGuidanceError{
			Diff: "Check the edited block in the provider file. No changes made.\n" + reviewText(diff),
		}
	}
	if err != nil {
		return GuidanceReview{}, err
	}
	data, err := markdown.WithMemory(p.before, note)
	if err != nil {
		return GuidanceReview{}, err
	}
	if len(p.before) == 0 && target.header != "" {
		data = append([]byte(target.header), data...)
	}
	p.file = models.File{Path: target.name, Data: data}
	if service.Sensitive(p.file) {
		return GuidanceReview{}, errors.New("redact potentially sensitive guidance before sharing")
	}
	if err = w.verifyGuidance(ctx, base, p.file, note); err != nil {
		return GuidanceReview{}, err
	}
	if err = p.plan.Add(p.file, p.before); err != nil {
		return GuidanceReview{}, err
	}
	if err = p.compare(ctx, db, note); err != nil {
		return GuidanceReview{}, err
	}
	return p, ctx.Err()
}

func (p *GuidanceReview) compare(
	ctx context.Context,
	db *repository.Notes,
	note models.Memory,
) error {
	var err error
	p.proposed, err = markdown.MemoryBlock(p.file.Data, note.ID)
	if err != nil || len(p.proposed) == 0 {
		return errors.New("cannot verify the proposed guidance block")
	}
	store, err := db.StoreID(ctx)
	if err != nil || store == "" {
		return errors.New("cannot verify the private store, run cairn sync and retry")
	}
	base, err := filepath.EvalSymlinks(p.destination)
	if err != nil {
		return errors.New("cannot resolve the provider directory")
	}
	identity, err := filesystem.DirectoryID(base)
	if err != nil {
		return err
	}
	p.history = repository.History{
		ID: note.ID, Channel: repository.ReviewedFilePrefix + "export-" + p.workspace.Tool,
		Root: digestJSON([]any{store, base, identity, p.file.Path, note.Scope}),
	}
	histories, err := db.SourceHistories(ctx, p.history.Channel, note.ID)
	if err != nil {
		return err
	}
	for _, h := range histories {
		if h.Root == p.history.Root {
			p.history = h
			break
		}
	}
	var previous string
	if len(p.block) > 0 {
		previous = string(digest(p.block))
	}
	p.comparison = service.CompareGuidance(note, p.history.Agreement, previous, string(digest(p.proposed)))
	return nil
}

// Details shows the reviewed export and any changes since the previous agreement.
func (p *GuidanceReview) Details() string {
	note := p.comparison.Local
	details := fmt.Sprintf(
		"%s · %s\n%s\n%s\n%s\n",
		reviewScope(note.Scope),
		p.workspace.Tool,
		p.destination,
		p.warning,
		p.comparison.Reason,
	)
	if len(p.plan.Paths()) == 0 {
		return reviewText(
			details + "The block already matches. Save the agreement privately without changing the file.\n" + p.file.Path + "\n" + note.Content,
		)
	}
	next := p.proposed
	if len(p.block) == 0 {
		next = bytes.TrimPrefix(p.file.Data, p.before)
	}
	return reviewText(details + udiff.Unified("a/"+p.file.Path, "b/"+p.file.Path, string(p.block), string(next)))
}

// Changed reports whether the file or its private agreement needs confirmation.
func (p *GuidanceReview) Changed() bool {
	return len(p.plan.Paths()) > 0 || !reflect.DeepEqual(p.comparison.Next, p.history.Agreement)
}

// Files returns the files to be changed. A matching block can need only private confirmation.
func (p *GuidanceReview) Files() []models.File { return p.plan.Preview() }

// Apply reserves the destination across homes before checking both copies again.
func (p *GuidanceReview) Apply(ctx context.Context, db *repository.Notes) error {
	root, err := os.OpenRoot(p.destination)
	if err != nil {
		return errors.New("cannot open provider directory")
	}
	defer root.Close()
	info, err := root.Stat(".")
	if err != nil || !os.SameFile(p.folder, info) {
		return errors.New("provider directory changed, review again")
	}
	const lock, mode = ".cairn-guidance.lock", 0o700
	if err = root.Mkdir(lock, mode); err != nil {
		return errors.New("cannot reserve provider directory, check for another export or .cairn-guidance.lock")
	}
	writeErr := p.publish(ctx, db)
	if err = root.Remove(lock); err != nil {
		return errors.Join(writeErr, errors.New("check the exported file and .cairn-guidance.lock"))
	}
	return writeErr
}

func (p *GuidanceReview) publish(ctx context.Context, db *repository.Notes) error {
	if err := p.plan.BindRoot(); err != nil {
		return err
	}
	defer p.plan.Release()
	fresh, err := p.workspace.ShareMemory(ctx, db, p.comparison.Local)
	if err != nil || !os.SameFile(p.folder, fresh.folder) || !reflect.DeepEqual(p.history, fresh.history) ||
		!bytes.Equal(p.before, fresh.before) || !reflect.DeepEqual(p.file, fresh.file) || p.plan.CheckRoot() != nil {
		return errors.New("guidance, memory or storage changed, review again")
	}
	if !p.Changed() {
		return nil
	}
	if err = applyPlan(p.plan); err != nil {
		return err
	}
	saved, found, err := p.plan.Read(p.file.Path)
	if err != nil || !found || !bytes.Equal(saved, p.file.Data) || p.plan.CheckRoot() != nil {
		return errors.New("cannot verify the exported guidance, review again")
	}
	if err = db.CommitComparison(ctx, p.history, p.comparison); err != nil {
		return errors.New("guidance matches but private tracking failed, review the same export again")
	}
	return nil
}

func (w Workspace) checkShare(ctx context.Context, db *repository.Notes, note models.Memory) error {
	if note.Expiry != nil {
		return errors.New("a guidance file cannot preserve a memory expiry")
	}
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
	current, err := db.Get(ctx, note.ID)
	if err != nil || !reflect.DeepEqual(current, note) {
		return errors.New("memory changed, cancel and reopen Memories")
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
