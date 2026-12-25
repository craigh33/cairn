package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Destinations returns the portable opt-in list independently of activation restrictions.
func Destinations(item models.Artifact) []string {
	if value := item.Extensions[managedKey]; value != "" && item.Kind != models.Note {
		return strings.Split(value, ",")
	}
	return nil
}

// Updates holds a single scope's active file changes and machine-local receipts.
type Updates struct {
	Review

	Notices []string
	Matches []string

	receipts *filesystem.Plan
}

type pendingFiles struct {
	Updates

	checkout     string
	reviewLegacy bool
	workspace    Workspace
	prefs        config.Settings
	items        []models.Artifact
	owners       map[string]fileOwner
}

// Pending compares the portable records to the last approved local output.
func (w Workspace) Pending(ctx context.Context) (Updates, error) {
	p, err := w.pending(ctx)
	if err != nil {
		return Updates{}, err
	}
	snapshot := p
	p.check = func(ctx context.Context) error {
		now, readErr := w.pending(ctx)
		if readErr != nil || !reflect.DeepEqual(snapshot, now) {
			return errors.New("configuration or destination changed, review again")
		}
		return nil
	}
	return p.Updates, nil
}

// NeedsApproval includes unchanged files that have no trusted local baseline yet.
func (u Updates) NeedsApproval() bool { return len(u.Files()) > 0 || len(u.receipts.Paths()) > 0 }

// Apply records receipts only after the active file writes have succeeded.
func (u Updates) Apply() error {
	if err := u.Review.Apply(); err != nil {
		return err
	}
	if err := applyPlan(u.receipts); err != nil {
		return errors.New("files applied, review again to save local baselines")
	}
	return nil
}

func (w Workspace) startUpdates() (pendingFiles, error) {
	var p pendingFiles
	prefs, err := config.ReadSettings(w.Root)
	if err != nil {
		return p, err
	}
	root, err := w.ManagedRoot()
	if err != nil {
		return p, err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return p, err
	}
	p.workspace, p.prefs = w, prefs
	p.Review = Review{plan: filesystem.NewPlan(root), Destination: root}
	p.receipts = filesystem.NewPlan(prefs.PrivateDir)
	p.owners = map[string]fileOwner{}
	return p, nil
}

func (w Workspace) pending(ctx context.Context) (pendingFiles, error) {
	p, err := w.startUpdates()
	if err != nil {
		return p, err
	}
	if w.Project != "" && (w.Project != p.prefs.Machine.Project || w.Repo != p.prefs.Machine.Repository) {
		return p, errors.New("confirm this project directory on this machine first")
	}
	p.reviewLegacy = w.Project != ""
	p.items, err = w.Inventory(ctx)
	if err != nil {
		return p, err
	}
	for _, item := range p.items {
		if item.Scope.Project != w.Project {
			continue
		}
		for _, tool := range Destinations(item) {
			if err = p.queue(ctx, item, tool); err != nil {
				return p, err
			}
		}
	}
	return p, ctx.Err()
}

func checkPrivateState(dir string) error {
	for cur := dir; cur != filepath.Dir(cur); cur = filepath.Dir(cur) {
		_, err := os.Lstat(cur)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || checkNotePath(cur) != nil {
			return errors.New("choose private storage without links")
		}
		return nil
	}
	return errors.New("cannot resolve private storage")
}

func (p *pendingFiles) queue(ctx context.Context, item models.Artifact, tool string) error {
	return p.queueWithReceipt(ctx, item, tool, item.ID)
}

func (p *pendingFiles) queueWithReceipt(ctx context.Context, item models.Artifact, tool, id string) error {
	label := item.Path + " → " + tool + " · "
	if !slices.Contains(p.prefs.Portable.Providers, tool) {
		p.Notices = append(p.Notices, label+"provider disabled")
		return nil
	}
	w := p.workspace
	w.Tool = tool
	files, err := w.ManagedFiles(ctx, item)
	if err != nil {
		p.Notices = append(p.Notices, label+err.Error())
		return ctx.Err()
	}
	group, err := p.compare(ctx, id, tool, files)
	if err != nil {
		p.Notices = append(p.Notices, label+err.Error())
		return ctx.Err()
	}
	rebind := slices.ContainsFunc(group, func(c comparison) bool { return c.legacy })
	for _, entry := range group {
		match := tool + " · " + entry.file.Path
		if rebind {
			if !entry.legacy {
				continue
			}
			entry.file.Data = entry.old
			entry.stamp.Data = digest(entry.old)
			match += " · Confirm 0.4 copy for this checkout. Press r again to review changes."
		}
		if err = p.stageManagedFile(id, item.Path, entry); err != nil {
			return err
		}
		if err = p.receipts.Add(entry.stamp, entry.prior); err != nil {
			return err
		}
		p.Matches = append(p.Matches, match)
	}
	return nil
}

type fileOwner struct {
	id, path string
	file     models.File
}

// Codex and Antigravity can render the same project bundle. Keep one write
// and a separate reviewed receipt per client. Different owners still conflict.
func (p *pendingFiles) stageManagedFile(id, source string, entry comparison) error {
	name := strings.ToLower(entry.file.Path)
	if owner, ok := p.owners[name]; ok {
		if owner.id == id && strings.HasPrefix(name, ".agents/skills/") && reflect.DeepEqual(owner.file, entry.file) {
			return nil
		}
		return fmt.Errorf("both %s and %s target %s, detach one first", owner.path, source, entry.file.Path)
	}
	p.owners[name] = fileOwner{id, source, entry.file}
	return p.plan.Add(entry.file, entry.old)
}

type comparison struct {
	file, stamp models.File
	old, prior  []byte
	legacy      bool
}

const recallReceipt = "builtin-cairn"

func (w Workspace) managedReceipt(destination, id, tool, file, checkout string) string {
	key := strings.Join([]string{w.Root, destination, w.Project, id, tool, file}, "\x00")
	if checkout != "" {
		key += "\x00" + checkout
	}
	return fmt.Sprintf("managed/%x.sha256", sha256.Sum256([]byte(key)))
}

func (p *pendingFiles) compare(ctx context.Context, id, tool string, files []models.File) ([]comparison, error) {
	if p.workspace.Project != "" && p.checkout == "" {
		var err error
		p.checkout, err = p.workspace.managedCheckout(ctx)
		if err != nil {
			return nil, err
		}
	}
	var group []comparison
	var originals []models.File
	for _, file := range files {
		old, found, err := p.plan.Read(file.Path)
		if err != nil {
			return nil, err
		}
		name := p.workspace.managedReceipt(p.Destination, id, tool, file.Path, p.checkout)
		prior, known, err := p.receipts.Read(name)
		changed := found && !bytes.Equal(old, file.Data)
		legacy := err == nil && p.reviewLegacy && changed && !known
		baseline := prior
		if legacy {
			path := p.workspace.managedReceipt(p.Destination, id, tool, file.Path, "")
			baseline, _, err = p.receipts.Read(path)
		}
		original := file
		switch {
		case err != nil:
			return nil, err
		case !found && known, changed && !bytes.Equal(baseline, digest(old)):
			return nil, fmt.Errorf("%s differs from the last approved copy or has no local baseline", file.Path)
		case found && !file.Executable && executableAt(p.Destination, file.Path):
			return nil, errors.New("review executable mode before updating")
		case found:
			original.Data = old
		}
		originals = append(originals, original)
		group = append(group, comparison{file, models.File{Path: name, Data: digest(file.Data)}, old, prior, legacy})
	}
	return group, p.plan.CheckSkills(originals)
}

func (w Workspace) managedCheckout(ctx context.Context) (string, error) {
	if identity, err := gittransport.Checkout(ctx, w.Repo); err == nil {
		return digestJSON(identity), nil
	}
	// Manually managed folders may have no Git metadata or an unresolved worktree pointer.
	dir, err := filesystem.DirectoryID(w.Repo)
	if err != nil {
		return "", err
	}
	name := filepath.Join(w.Repo, ".git")
	info, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return digestJSON(dir), ctx.Err()
	}
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("cannot verify the project directory")
	}
	marker, err := filesystem.FileID(name)
	if err != nil {
		return "", err
	}
	return digestJSON([]string{dir, marker}), ctx.Err()
}

func executableAt(dir, name string) bool {
	const executable = 0o111
	info, err := os.Lstat(filepath.Join(dir, name))
	return err != nil || info.Mode()&executable != 0
}

func digest(data []byte) []byte { return fmt.Appendf(nil, "%x", sha256.Sum256(data)) }

// recordAdoption remembers only exact native matches for the newly approved items.
// A missing, changed or unsupported destination gets no authority to overwrite.
func (w Workspace) recordAdoption(ctx context.Context, items []models.Artifact) error {
	prefs, err := config.ReadSettings(w.Root)
	if err != nil {
		return err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return err
	}
	p := pendingFiles{workspace: w, Updates: Updates{receipts: filesystem.NewPlan(prefs.PrivateDir)}}
	for _, item := range items {
		if item.Scope.Project != w.Project {
			continue
		}
		w.Tool = item.Source.Tool
		files, renderErr := w.ManagedFiles(ctx, item)
		if renderErr != nil {
			continue
		}
		root, rootErr := w.ManagedRoot()
		if rootErr != nil {
			return rootErr
		}
		p.Review = Review{Destination: root, plan: filesystem.NewPlan(root)}
		group, checkErr := p.compare(ctx, item.ID, w.Tool, files)
		if checkErr != nil {
			continue
		}
		for _, entry := range group {
			if entry.old == nil || !bytes.Equal(entry.old, entry.file.Data) {
				continue
			}
			if err = p.receipts.Add(entry.stamp, entry.prior); err != nil {
				return err
			}
		}
	}
	return applyPlan(p.receipts)
}

// RecordMatches seeds the local receipts for an approved adoption.
func (a Adoption) RecordMatches(ctx context.Context, ids []string) error {
	w := Workspace{Root: a.workspace.Root}
	stored, err := w.Inventory(ctx)
	if err != nil {
		return err
	}
	selected, err := service.Select(stored, ids)
	if err != nil {
		return err
	}
	if err = w.recordAdoption(ctx, selected); err != nil {
		return err
	}
	if a.Project != "" {
		w.Project, w.Repo = a.Project, a.Repo
		return w.recordAdoption(ctx, selected)
	}
	return nil
}
