package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Push is a review of one specific non-forced update to the user's chosen branch.
type Push struct {
	service.BackupChanges

	Diff     *service.BackupChanges `json:"diff,omitempty"`
	Tips     Tips                   `json:"tips"`
	Approval string                 `json:"approval"`
}

// CheckApproval covers removals in both the next commit and the complete pull request.
func (p Push) CheckApproval(current, approved string, remove bool) error {
	if err := p.BackupChanges.CheckApproval(current, approved, remove); err != nil {
		return err
	}
	if p.Diff != nil {
		return p.Diff.CheckApproval(current, approved, remove)
	}
	return nil
}

// Preview fetches into a temporary bare repository and never updates a remote.
func Preview(ctx context.Context, b Binding, files Inventory) (Push, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	g, err := openCheckout(ctx, b, forPush)
	if err != nil {
		return Push{}, err
	}
	defer g.close()
	p, _, err := g.plan(ctx, files)
	return p, err
}

func (g *checkout) plan(ctx context.Context, inventory Inventory) (Push, map[string]string, error) {
	if g.binding.Published != "" && g.binding.Published != g.tips.Head {
		return Push{}, nil, errors.New(
			"backup branch moved, reconcile the remote and review the binding with cairn repo set",
		)
	}
	var manifest []byte
	remaining := gittransport.MaxTransfer
	for _, f := range inventory.Files {
		if len(f.Data) > gittransport.MaxOutput || len(f.Data) > remaining {
			return Push{}, nil, errors.New("backup exceeds restore limits, reduce file sizes before pushing")
		}
		remaining -= len(f.Data)
		if f.Path == manifestName {
			manifest = f.Data
		}
	}
	if err := inventory.validate(); err != nil {
		return Push{}, nil, err
	}
	unrelated := make(map[string]string)
	for name, fingerprint := range g.files {
		if !g.owned[name] {
			unrelated[name] = fingerprint
		}
	}
	claimed, err := ownership(manifest, unrelated, map[string]string{})
	if err != nil {
		return Push{}, nil, err
	}
	if len(claimed) > 0 {
		return Push{}, nil, errors.New("backup would include an unrelated file, review the working branch")
	}
	proposed := make(map[string]string, len(inventory.Files))
	modes := map[bool]string{false: plainFile, true: executableFile}
	for _, f := range inventory.Files {
		hash, err := gittransport.Run(ctx, g.dir, g.protocol, f.Data, "hash-object", "--no-filters", "-w", "--stdin")
		if err != nil {
			return Push{}, nil, errors.New("cannot stage reviewed backup")
		}
		proposed[f.Path] = modes[f.Executable] + "," + strings.TrimSpace(string(hash))
	}
	push, err := g.preview(ctx, inventory, manifest, proposed)
	return push, proposed, err
}

func (g *checkout) preview(
	ctx context.Context,
	inventory Inventory,
	manifest []byte,
	proposed map[string]string,
) (Push, error) {
	changes, err := service.CompareBackup(g.files, proposed, g.owned)
	if err != nil {
		return Push{}, err
	}
	p := Push{BackupChanges: changes, Tips: g.tips}
	reviewed := []any{g.binding, g.tips, inventory.Digest()}
	diff := changes
	if g.base.files != nil {
		diff, err = service.CompareBackup(g.base.files, proposed, g.base.owned)
		if err != nil {
			return Push{}, err
		}
	}
	if g.reviewPush {
		remaining := g.remaining
		for _, f := range inventory.Files {
			if !g.checked[proposed[f.Path]+":"+f.Path] {
				remaining -= len(f.Data)
			}
		}
		if remaining < 0 || g.commits == maxReviewCommits && !changes.Empty() {
			return Push{}, errors.New("update would exceed review limits, start a new branch from the current base")
		}
		owned, checkErr := g.ownedFiles(ctx, manifest, proposed)
		if checkErr != nil || len(owned) != len(proposed) {
			return Push{}, errors.New("review includes files outside the backup manifest")
		}
		p.Diff = &diff
		reviewed = append(reviewed, diff)
	}
	data, err := json.Marshal(reviewed)
	if err != nil {
		return Push{}, errors.New("cannot bind backup approval")
	}
	digest := sha256.Sum256(data)
	p.Approval = hex.EncodeToString(digest[:])
	return p, nil
}

// Publish rechecks the branch and file inventory. It calls verify, if supplied,
// after checking Git tips and before pushing or accepting an unchanged review.
// It never uses force or a base-branch fallback.
func Publish(
	ctx context.Context,
	b Binding,
	files Inventory,
	approval string,
	remove bool,
	verify func() error,
) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	g, err := openCheckout(ctx, b, forPush)
	if err != nil {
		return "", err
	}
	defer g.close()
	p, proposed, err := g.plan(ctx, files)
	if err != nil {
		return "", err
	}
	if err = p.CheckApproval(p.Approval, approval, remove); err != nil {
		return "", err
	}
	if p.Empty() && b.Review {
		return g.send(ctx, p.Tips.Head, verify)
	}
	if p.Empty() && p.Tips.Head != "" {
		return p.Tips.Head, nil
	}
	commit, err := g.commit(ctx, p.BackupChanges, proposed)
	if err != nil {
		return "", err
	}
	return g.send(ctx, commit, verify)
}

func (g *checkout) send(ctx context.Context, commit string, verify func() error) (string, error) {
	if tips, lookupErr := g.lookup(ctx); lookupErr != nil || tips != g.tips {
		return "", errors.New("backup repository changed, preview again")
	}
	if verify != nil {
		if err := verify(); err != nil {
			return "", err
		}
	}
	if commit == g.tips.Head {
		return commit, nil
	}
	if err := g.reviewAddress(ctx); err != nil {
		return "", err
	}
	if _, err := g.git(
		ctx,
		"push",
		"--no-verify",
		"--porcelain",
		"--recurse-submodules=no",
		"--",
		g.address,
		commit+":"+heads+g.binding.Branch,
	); err != nil {
		return "", errors.New("push rejected, inspect branch and authentication, then preview again")
	}
	return commit, nil
}

func (g *checkout) commit(ctx context.Context, d service.BackupChanges, files map[string]string) (string, error) {
	for _, name := range d.Removed {
		_, id, _ := strings.Cut(g.files[name], ",")
		removal := "0 " + strings.Repeat("0", len(id)) + "\t" + path.Join(g.binding.Folder, name) + "\x00"
		if _, err := gittransport.Run(
			ctx,
			g.dir,
			g.protocol,
			[]byte(removal),
			"update-index",
			"-z",
			"--index-info",
		); err != nil {
			return "", errors.New("cannot stage backup removal")
		}
	}
	for _, names := range [][]string{d.Added, d.Changed} {
		for _, name := range names {
			spec := files[name] + "," + path.Join(g.binding.Folder, name)
			if _, err := g.git(ctx, "update-index", "--add", "--cacheinfo", spec); err != nil {
				return "", errors.New("cannot stage backup file")
			}
		}
	}
	tree, err := g.git(ctx, "write-tree")
	if err != nil {
		return "", errors.New("cannot prepare backup tree")
	}
	args := []string{"-c", "user.name=Cairn", "-c", "user.email=cairn@localhost", "-c", "commit.gpgsign=false",
		"commit-tree", strings.TrimSpace(string(tree)), "-m", "chore: back up portable Cairn configuration"}
	parent := g.tips.Head
	if parent == "" {
		parent = g.tips.Base
	}
	if parent != "" {
		args = append(args, "-p", parent)
	}
	result, err := g.git(ctx, args...)
	if err != nil {
		return "", errors.New("cannot create backup commit")
	}
	return strings.TrimSpace(string(result)), nil
}

// ErrWorkingBranchMissing indicates that the base can be reviewed separately.
var ErrWorkingBranchMissing = errors.New("working branch missing, choose the base branch to review merged files")

// Restore inspects one configured branch without checking it out. Only files
// belonging to the manifest are materialised in private temporary storage.
func Restore(ctx context.Context, b Binding, branch string) (Inventory, string, error) {
	mode := forRestore
	if branch == b.Base {
		mode = forBaseRestore
	} else if branch != b.Branch {
		return Inventory{}, "", errors.New("choose the configured working or base branch")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	g, err := openCheckout(ctx, b, mode)
	if err != nil {
		return Inventory{}, "", err
	}
	defer g.close()
	tip := g.tips.Head
	if mode == forBaseRestore {
		tip = g.tips.Base
	} else if tip == "" && g.tips.Base != "" {
		return Inventory{}, "", ErrWorkingBranchMissing
	}
	if !g.owned[manifestName] {
		return Inventory{}, "", errors.New("selected branch has no portable configuration")
	}
	inv, _, err := g.inventory(ctx)
	if err != nil {
		return Inventory{}, "", err
	}
	return inv, tip, nil
}

func (g *checkout) inventory(ctx context.Context) (Inventory, config.Preferences, error) {
	var inv Inventory
	var size int
	for name, fingerprint := range g.files {
		if !g.owned[name] {
			continue
		}
		data, readErr := g.blob(ctx, fingerprint)
		size += len(data)
		if readErr != nil || size > gittransport.MaxTransfer {
			return Inventory{}, config.Preferences{}, errors.New("cannot restore backup within file limits")
		}
		inv.Files = append(
			inv.Files,
			models.File{Path: name, Data: data, Executable: strings.HasPrefix(fingerprint, executableFile+",")},
		)
	}
	if err := inv.validate(); err != nil {
		return Inventory{}, config.Preferences{}, err
	}
	dir := filepath.Join(g.dir, "restore")
	if err := writeFiles(ctx, dir, inv); err != nil {
		return Inventory{}, config.Preferences{}, err
	}
	prefs, err := config.ReadSettings(dir)
	if err != nil {
		return Inventory{}, config.Preferences{}, err
	}
	clean, err := Build(ctx, prefs, Selection{All: true, Sync: g.sync}, nil)
	return clean, prefs.Portable, err
}
