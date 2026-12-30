package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/internal/agentskills"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	claudemapper "github.com/craigh33/cairn/internal/mappers/claude"
	codexmapper "github.com/craigh33/cairn/internal/mappers/codex"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
	"github.com/craigh33/cairn/pkg/provider/codex"
	"github.com/craigh33/cairn/pkg/service"
)

const (
	moduleReceipts = "module-skills.json"
	skillFormat    = "agent-skills"
	skillDocument  = "SKILL.md"
	skillTaken     = "Name already in use"
	skillEdited    = "Check local edits and permissions"
	skillStaging   = "Check the skill backup directory and retry sync"
)

// ErrSkillCleanup indicates that an installation could not be safely removed.
var ErrSkillCleanup = errors.New("module skills may still be active, check provider directories for manual cleanup")

type skillReceipt struct {
	Module string `json:"module"`
	Entry  string `json:"entry"`
	Tool   string `json:"tool"`
	Digest string `json:"digest"`
}

type skillInstall struct {
	receipt      skillReceipt
	files        []models.File
	existingOnly bool
}

type skillChange struct {
	previous []models.File
	remove   bool
	blocked  string
	install  *filesystem.Plan
	dest     string
}

type moduleSkills struct {
	home     string
	access   providerAccess
	preview  bool
	receipts map[string]skillReceipt
	wanted   map[string][]skillInstall
	counts   skillCounts
}

type skillCounts struct {
	skipped, blocked, removed int
}

func reconcileModuleSkills(ctx context.Context, prefs config.Settings, db *repository.Notes) (skillCounts, error) {
	private := filesystem.NewPlan(prefs.PrivateDir)
	if !private.Exists(moduleReceipts) && !private.Exists(providerFile) {
		return skillCounts{}, nil
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, "module-skills.lock")
	if err != nil {
		return skillCounts{}, err
	}
	defer lock.Close()
	var s moduleSkills
	before, err := s.reconcilePlan(ctx, prefs, db)
	if err != nil {
		return skillCounts{}, err
	}
	applyErr := s.apply(ctx)
	if len(s.receipts) == 0 && len(before) == 0 {
		return s.counts, applyErr
	}
	data, err := json.Marshal(s.receipts)
	if err == nil && !bytes.Equal(before, data) {
		err = filesystem.ReplacePrivate(prefs.PrivateDir, moduleReceipts, data, before)
	}
	return s.counts, errors.Join(applyErr, err)
}

func (s *moduleSkills) reconcilePlan(ctx context.Context, prefs config.Settings, db *repository.Notes) ([]byte, error) {
	if db == nil {
		access, raw, err := savedAccess(prefs)
		if err != nil {
			return nil, err
		}
		// With no recipients, verified receipts suffice to withdraw managed
		// copies even if the checkout containing the manifest is unavailable.
		if raw != nil && len(access.Providers) == 0 {
			return s.load(prefs)
		}
	}
	var err error
	s.access, _, err = readAccess(prefs)
	if err != nil {
		return nil, err
	}
	return s.plan(ctx, prefs, db)
}

func (s *moduleSkills) plan(ctx context.Context, prefs config.Settings, db *repository.Notes) ([]byte, error) {
	before, err := s.load(prefs)
	if err != nil {
		return nil, err
	}
	lib, err := loadModules(ctx, prefs, db)
	if err != nil {
		return nil, err
	}
	s.desired(ctx, lib, db == nil)
	return before, ctx.Err()
}

func (s *moduleSkills) load(prefs config.Settings) ([]byte, error) {
	before, exists, err := filesystem.NewPlan(prefs.PrivateDir).Read(moduleReceipts)
	if err != nil {
		return nil, err
	}
	s.receipts, s.wanted = map[string]skillReceipt{}, map[string][]skillInstall{}
	if exists && (json.Unmarshal(before, &s.receipts) != nil || s.receipts == nil) {
		return nil, errors.New("review invalid module skill receipts")
	}
	if s.home, err = os.UserHomeDir(); err != nil {
		return nil, err
	}
	for dir := range s.receipts {
		s.wanted[dir] = nil
	}
	return before, nil
}

func (s *moduleSkills) desired(ctx context.Context, lib moduleLibrary, offline bool) {
	for _, sub := range lib.items {
		if !sub.trusted || sub.Grant.Store != s.access.Store || !sub.Choice.Enabled || !sub.Choice.Skills {
			continue
		}
		if offline {
			s.retain(sub)
			continue
		}
		s.collect(ctx, sub)
	}
}

// During an outage only the installation receipts are available.
func (s *moduleSkills) retain(sub subscription) {
	for dest, receipt := range s.receipts {
		if receipt.Module == sub.key() && s.allowed(sub, receipt.Entry, receipt.Tool) {
			s.wanted[dest] = append(s.wanted[dest], skillInstall{receipt: receipt})
		}
	}
}

func (s *moduleSkills) allowed(sub subscription, id, tool string) bool {
	for _, reader := range skillReaders(tool) {
		if !slices.Contains(sub.Choice.Providers, reader) || !slices.Contains(s.access.Providers, reader) ||
			!s.access.Filters[reader].Skills.Allows(sub.key(), sub.key()+"/"+id) {
			return false
		}
	}
	return skillRoot(tool) != ""
}

// Cursor also reads the Claude user directory. All four of these clients
// can discover a Codex personal skill in the shared Agent Skills root.
func skillReaders(tool string) []string {
	switch tool {
	case codexTool:
		return []string{codexTool, cursorTool, kiroTool, antigravityTool}
	case claudeTool:
		return []string{claudeTool, cursorTool}
	default:
		return []string{tool}
	}
}

func skillRoot(tool string) string {
	switch tool {
	case claudeTool:
		return ".claude/skills"
	case codexTool:
		return ".agents/skills"
	case kiroTool:
		return ".kiro/skills"
	case cursorTool:
		return ".cursor/skills"
	case antigravityTool:
		return ".gemini/config/skills"
	default:
		return ""
	}
}

func (s *moduleSkills) collect(ctx context.Context, sub subscription) {
	if sub.State.Removed {
		return
	}
	for id, entry := range sub.State.Current.Entries {
		if entry.Kind != models.Bundle || sub.State.Excluded[id] {
			continue
		}
		item, ok := portableBundle(entry)
		if !ok {
			s.counts.skipped++
			continue
		}
		var served []string
		// Rollback can change the approved version while a replacement awaits review.
		_, pending := sub.State.Pending[id]
		for _, tool := range []string{codexTool, claudeTool, cursorTool, kiroTool, antigravityTool} {
			prior := s.receipts[path.Join(skillRoot(tool), path.Base(item.Path))]
			if !slices.Contains(sub.Choice.Providers, tool) || slices.Contains(served, tool) ||
				pending && (prior.Module != sub.key() || prior.Entry != id || prior.Tool != tool) {
				continue
			}
			if !s.allowed(sub, id, tool) || !s.stage(ctx, sub.key(), tool, item, pending) {
				s.counts.skipped++
				continue
			}
			served = append(served, skillReaders(tool)...)
		}
	}
}

func portableBundle(entry service.ModuleEntry) (models.Artifact, bool) {
	item := models.Artifact{Entry: entry.Entry}
	if item.Scope != (models.Scope{}) || item.Activation != "" || item.Validate() != nil ||
		path.Base(item.Path) == agentName || item.Source.Format != skillFormat {
		return item, false
	}
	for _, f := range entry.Files {
		file := models.File{Path: f.Path, Data: f.Data, Executable: f.Executable}
		if service.Sensitive(file) || !models.ValidPath(file.Path) {
			return item, false
		}
		item.Files = append(item.Files, file)
		if file.Path != skillDocument {
			continue
		}
		meta, err := agentskills.Parse(path.Base(item.Path), file.Data)
		if err != nil || meta.Compatibility != "" {
			return item, false
		}
		for k := range meta.Extra {
			if k != "license" && k != "metadata" {
				return item, false
			}
		}
	}
	// A generic source label does not rule out a native execution policy.
	defaults := models.Artifact{Files: item.Files}
	return item, agentskills.ValidateReferences(item.Files) == nil &&
		agentskills.VerifyPolicy(defaults, claudemapper.ApplyPolicy) == nil &&
		agentskills.VerifyPolicy(defaults, codexmapper.ApplyPolicy) == nil
}

func (s *moduleSkills) stage(ctx context.Context, module, tool string, item models.Artifact, existingOnly bool) bool {
	for _, consumer := range skillReaders(tool) {
		_, err := userHook(consumer)
		if err != nil || len(item.Targets) > 0 && !slices.Contains(item.Targets, consumer) {
			return false
		}
	}
	var rendered []models.File
	var err error
	switch tool {
	case claudeTool:
		rendered, err = claude.New(s.home).RenderSkill(ctx, item)
	case codexTool:
		rendered, err = codex.New(s.home).WithHome(filepath.Join(s.home, ".codex")).RenderSkill(ctx, item)
	default:
		rendered, err = agentskills.Render(item, skillRoot(tool))
	}
	if err != nil {
		return false
	}
	name := path.Base(item.Path)
	dest := path.Join(skillRoot(tool), name)
	for i := range rendered {
		rendered[i].Path = strings.TrimPrefix(rendered[i].Path, dest+"/")
	}
	receipt := skillReceipt{Module: module, Entry: item.ID, Tool: tool, Digest: skillDigest(rendered)}
	s.wanted[dest] = append(s.wanted[dest], skillInstall{receipt: receipt, files: rendered, existingOnly: existingOnly})
	return true
}

func skillDigest(files []models.File) string {
	assets := make([]service.ModuleFile, 0, len(files))
	for _, f := range files {
		assets = append(assets, service.ModuleFile(f))
	}
	slices.SortFunc(assets, func(a, b service.ModuleFile) int { return strings.Compare(a.Path, b.Path) })
	return digestJSON(assets)
}

// A provider can discover the same name in more than one personal directory.
func (s *moduleSkills) conflicts(
	ctx context.Context,
	root *os.Root,
	dir string,
	next skillReceipt,
	installed bool,
) bool {
	readers := skillReaders(next.Tool)
	for _, tool := range config.Providers() {
		if tool == next.Tool || !slices.ContainsFunc(skillReaders(tool), func(reader string) bool {
			return slices.Contains(readers, reader)
		}) {
			continue
		}
		other := path.Join(skillRoot(tool), path.Base(dir))
		if !installed && slices.ContainsFunc(s.wanted[other], func(candidate skillInstall) bool {
			return candidate.receipt.Module != next.Module || candidate.receipt.Entry != next.Entry
		}) {
			return true
		}
		if _, err := root.Lstat(other); errors.Is(err, os.ErrNotExist) {
			continue
		}
		prior := s.receipts[other]
		if _, owned := s.owned(ctx, root, other, prior); !owned {
			return true
		}
		// Only a preview can anticipate withdrawal. Apply must observe the removal.
		if s.preview && len(s.wanted[other]) == 0 {
			continue
		}
		if len(s.wanted[other]) == 0 || prior.Module != next.Module || prior.Entry != next.Entry {
			return true
		}
	}
	return false
}

// Inspect the same destination in previews and again under the reconciliation lock.
func (s *moduleSkills) inspect(ctx context.Context, root *os.Root, dir string) skillChange {
	prior, recorded := s.receipts[dir]
	wanted := s.wanted[dir]
	c := skillChange{remove: recorded && !slices.ContainsFunc(wanted, func(next skillInstall) bool {
		return prior.Module == next.receipt.Module && prior.Entry == next.receipt.Entry &&
			prior.Tool == next.receipt.Tool
	})}
	if _, err := root.Lstat(dir); !errors.Is(err, os.ErrNotExist) {
		if !recorded {
			return skillChange{blocked: skillTaken}
		}
		var owned bool
		c.previous, owned = s.owned(ctx, root, dir, prior)
		if !owned {
			c.blocked = skillEdited
			return c
		}
	}
	switch {
	case len(wanted) > 1:
		c.blocked = skillTaken
		return c
	case len(wanted) == 0 || len(wanted[0].files) == 0:
		return c
	case wanted[0].existingOnly && len(c.previous) == 0:
		return c
	case s.conflicts(ctx, root, dir, wanted[0].receipt, len(c.previous) > 0 && !c.remove):
		c.blocked = skillTaken
		return c
	case len(c.previous) > 0 && prior == wanted[0].receipt:
		return c
	}
	c.dest = dir
	if len(c.previous) > 0 {
		c.dest = path.Join(".local/state/cairn/backups/skills", uuid.NewString(), ".next")
	}
	plan := filesystem.NewPlan(s.home)
	for _, f := range wanted[0].files {
		f.Path = path.Join(c.dest, f.Path)
		if err := plan.Add(f, nil); err != nil {
			c.blocked = skillEdited
			if c.dest != dir {
				c.blocked = skillStaging
			}
			return c
		}
	}
	c.install = plan
	return c
}

func (s *moduleSkills) apply(ctx context.Context) error {
	if len(s.wanted) == 0 {
		return ctx.Err()
	}
	root, err := os.OpenRoot(s.home)
	if err != nil {
		return errors.New("cannot open provider home")
	}
	defer root.Close()
	var cleanup error
	// Withdraw obsolete destinations before checking names for new installations.
	dirs := slices.SortedFunc(maps.Keys(s.wanted), func(a, b string) int {
		return len(s.wanted[a]) - len(s.wanted[b])
	})
	for _, dir := range dirs {
		wanted := s.wanted[dir]
		if err = ctx.Err(); err != nil {
			return err
		}
		c := s.inspect(ctx, root, dir)
		if c.remove {
			switch {
			case c.blocked == skillEdited, len(c.previous) > 0 && !withdrawSkill(root, dir, c.previous):
				cleanup = ErrSkillCleanup
				s.counts.blocked++
				continue
			case len(c.previous) > 0:
				s.counts.removed++
			}
			delete(s.receipts, dir)
		}
		if c.blocked != "" {
			s.counts.blocked++
			continue
		}
		if c.install != nil {
			if !c.apply(ctx, root, dir, wanted[0].files) {
				s.counts.blocked++
				continue
			}
			s.receipts[dir] = wanted[0].receipt
		}
	}
	return errors.Join(cleanup, ctx.Err())
}

func (s *moduleSkills) owned(ctx context.Context, root *os.Root, dir string, prior skillReceipt) ([]models.File, bool) {
	if skillRoot(prior.Tool) == "" || path.Dir(dir) != skillRoot(prior.Tool) || !models.ValidName(path.Base(dir)) ||
		path.Base(dir) == agentName {
		return nil, false
	}
	files, _, err := agentskills.Read(ctx, root, dir)
	if err != nil || skillDigest(files) != prior.Digest ||
		filesystem.NewPlan(s.home).CheckBundle(dir, files, true) != nil {
		return nil, false
	}
	return files, true
}

func withdrawSkill(root *os.Root, dir string, files []models.File) bool {
	for _, file := range files {
		if err := root.Remove(path.Join(dir, file.Path)); err != nil {
			return false
		}
	}
	for _, file := range files {
		for p := path.Dir(file.Path); p != "."; p = path.Dir(p) {
			_ = root.Remove(path.Join(dir, p))
		}
	}
	return root.Remove(dir) == nil
}

func (c *skillChange) apply(ctx context.Context, root *os.Root, dir string, files []models.File) bool {
	plan, dest := c.install, c.dest
	if ctx.Err() != nil || applyPlan(plan) != nil || plan.CheckBundle(dest, files, true) != nil {
		return false
	}
	if dest == dir {
		return true
	}
	if c.remove {
		return !plan.Exists(dir) && root.Rename(dest, dir) == nil
	}
	// Verify the complete replacement before moving the working bundle out of discovery.
	backup := path.Join(path.Dir(dest), path.Base(dir))
	if ctx.Err() != nil || plan.CheckBundle(dir, c.previous, true) != nil || root.Rename(dir, backup) != nil {
		return false
	}
	if err := root.Rename(dest, dir); err != nil {
		if !plan.Exists(dir) {
			_ = root.Rename(backup, dir)
		}
		return false
	}
	return true
}
