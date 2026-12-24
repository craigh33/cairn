package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/aymanbagabas/go-udiff"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/obsidian"
	"github.com/craigh33/cairn/pkg/service"
)

// VaultPublication is the exact single-file change reviewed by the user.
type VaultPublication struct {
	connection    VaultPlan
	note          models.Memory
	file          models.File
	before        []byte
	plan, receipt *filesystem.Plan
	folder        os.FileInfo
	resolving     bool
}

// CanPublish reports whether a connection covers a memory's scope.
func (p VaultPlan) CanPublish(n models.Memory) bool {
	return n.Expiry == nil && p.Connected() && p.prior.Storage == p.prefs.StorageID() &&
		n.Scope == (models.Scope{Project: p.prior.Project})
}

func (p VaultPlan) checkFolder() (os.FileInfo, error) {
	dir, err := vaultFolder(p.prefs, p.prior.Folder)
	if err != nil || dir != p.prior.Folder || obsidian.CheckFolder(dir) != nil {
		return nil, errors.New("connected folder unavailable or redirected")
	}
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return nil, errors.New("connected folder unavailable")
	}
	return info, nil
}

// PreparePublication reads only the selected record and its destination.
// The optional expected record pins a selection made earlier in the terminal.
func (p VaultPlan) PreparePublication(
	ctx context.Context,
	open OpenStore,
	id string,
	expected *models.Memory,
) (VaultPublication, error) {
	return p.publication(ctx, open, id, expected, false)
}

func (p VaultPlan) publication(
	ctx context.Context,
	open OpenStore,
	id string,
	expected *models.Memory,
	resolving bool,
) (VaultPublication, error) {
	if open == nil {
		return VaultPublication{}, errors.New("private storage unavailable")
	}
	if !p.Connected() {
		return VaultPublication{}, errors.New("connect an Obsidian folder first")
	}
	if err := p.verify(); err != nil {
		return VaultPublication{}, err
	}
	cfg := p.prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return VaultPublication{}, err
	}
	defer db.DB.Close()
	n, err := service.NewMemories(db).Get(ctx, id)
	if err != nil {
		return VaultPublication{}, err
	}
	if expected != nil && !reflect.DeepEqual(*expected, n) {
		return VaultPublication{}, errors.New("memory changed, reopen Memories")
	}
	if !p.CanPublish(n) {
		if n.Expiry != nil {
			return VaultPublication{}, errors.New("a vault file cannot preserve a memory expiry")
		}
		return VaultPublication{}, errors.New("choose a memory in the connected scope and storage")
	}
	folder, err := p.checkFolder()
	if err != nil {
		return VaultPublication{}, err
	}
	pub := VaultPublication{
		connection: p,
		resolving:  resolving,
		note:       n,
		folder:     folder,
		plan:       filesystem.NewPlan(p.Folder()),
		receipt:    filesystem.NewPlan(p.prefs.PrivateDir),
	}
	if n.Source.Tool == obsidian.Tool {
		err = pub.imported(ctx, db)
	} else {
		err = pub.copy()
	}
	if err != nil {
		return VaultPublication{}, err
	}
	if err = pub.plan.Add(pub.file, pub.before); err != nil {
		return VaultPublication{}, err
	}
	return pub, ctx.Err()
}

func (p *VaultPublication) imported(ctx context.Context, db *repository.Notes) error {
	v := p.connection.prior
	name := p.note.Extensions["native.path"]
	expected := vaultMemory(v, models.File{Path: name})
	if !slices.Contains(v.Notes, name) || expected.ID != p.note.ID || expected.Path != p.note.Path {
		return errors.New("the original note is outside the current selection")
	}
	preview, err := obsidian.Scan(ctx, v.Folder, []string{name})
	if err != nil || len(preview.Files) != 1 {
		return errors.New("original vault note missing or unsafe, review in Obsidian")
	}
	p.before = preview.Files[0].Data
	agreed, err := db.SourceDigest(ctx, vaultRoot(v), p.note.ID)
	if err != nil {
		return err
	}
	if !p.resolving && agreed != string(digest(p.before)) {
		return errors.New("vault changed or has no baseline, sync and compare both copies")
	}
	p.file, err = obsidian.Publication(p.note, p.before)
	return err
}

// A private receipt pins the first filename across title edits. Existing
// files without an exact receipt are never adopted, even with identical text.
func (p *VaultPublication) copy() error {
	v := p.connection.prior
	file, err := obsidian.Publication(p.note, nil)
	if err != nil {
		return err
	}
	key := models.StableID(obsidian.Tool, p.note.Scope, v.Storage+"\x00"+vaultSource(v)+"\x00"+p.note.ID)
	stamp := "published/" + key + ".txt"
	prior, known, err := p.receipt.Read(stamp)
	if err != nil {
		return err
	}
	hash, name, _ := strings.Cut(string(prior), "\n")
	if known {
		if !models.ValidPath(name) || strings.Contains(name, "/") || !strings.HasSuffix(name, ".md") ||
			strings.HasPrefix(name, ".") {
			return errors.New("invalid private publication receipt")
		}
		file.Path = name
	}
	if slices.Contains(v.Notes, file.Path) {
		return errors.New("this file is now an import, review the selected vault memory")
	}
	old, exists, err := p.plan.Read(file.Path)
	if err != nil {
		return err
	}
	if known != exists || exists && hash != string(digest(old)) {
		return errors.New("vault file missing, unrelated or edited, compare the copies before publishing")
	}
	p.before, p.file = old, file
	return p.receipt.Add(models.File{Path: stamp, Data: []byte(string(digest(file.Data)) + "\n" + file.Path)}, prior)
}

// Changed reports whether the reviewed operation would alter a vault file.
func (p *VaultPublication) Changed() bool {
	return len(p.plan.Paths()) != 0 || p.note.Source.Tool == obsidian.Tool && string(p.file.Data) != p.note.Content
}

// Details shows the exact Markdown diff and disclosure before confirmation.
func (p *VaultPublication) Details() string {
	scope := "Personal"
	if p.note.Scope.Project != "" {
		scope = "Project " + p.note.Scope.Project
	}
	header := fmt.Sprintf("%s · Obsidian · %s\n", scope, p.file.Path)
	if !p.Changed() {
		return header + "Already up to date"
	}
	if len(p.plan.Paths()) == 0 {
		return header + "The file already matches. Restore the original properties and formatting in your private copy.\n" +
			udiff.Unified(
				"private",
				"restored",
				p.note.Content,
				string(p.file.Data),
			)
	}
	from := "/dev/null"
	if p.before != nil {
		from = "a/" + p.file.Path
	}
	return header + "Vault sync may share this file with other devices or people.\n" +
		udiff.Unified(from, "b/"+p.file.Path, string(p.before), string(p.file.Data))
}

// Apply checks consent, storage, file identity and both revisions again.
// A failed write cannot advance either baseline.
func (p *VaultPublication) Apply(ctx context.Context, open OpenStore) error {
	if !p.Changed() {
		return nil
	}
	review, err := p.connection.publication(ctx, open, p.note.ID, &p.note, p.resolving)
	if err != nil {
		return err
	}
	if !os.SameFile(p.folder, review.folder) || !bytes.Equal(p.before, review.before) ||
		p.file.Path != review.file.Path ||
		!bytes.Equal(p.file.Data, review.file.Data) {
		return errors.New("publication changed, review again")
	}
	if len(p.plan.Paths()) == 0 {
		return p.record(ctx, open)
	}
	if err = p.checkWrite(); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if err = p.plan.ApplyExisting(filepath.Join(p.connection.prefs.PrivateDir, "backups"), p.folder); err != nil {
		return err
	}
	if p.note.Source.Tool != obsidian.Tool {
		err = applyPlan(p.receipt)
	} else {
		err = p.record(ctx, open)
	}
	if err != nil {
		return errors.New("vault file written but private tracking failed, compare both copies before retrying")
	}
	return nil
}

func (p *VaultPublication) checkWrite() error {
	const ownerWrite = 0o200
	target := filepath.Join(p.connection.Folder(), filepath.FromSlash(p.file.Path))
	parent, err := os.Stat(filepath.Dir(target))
	if err != nil || parent.Mode().Perm()&ownerWrite == 0 {
		return errors.New("destination directory is read-only")
	}
	if p.before != nil {
		info, statErr := os.Lstat(target)
		if statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&ownerWrite == 0 {
			return errors.New("destination note is read-only or unavailable")
		}
	}
	return checkPrivateState(filepath.Join(p.connection.prefs.PrivateDir, "backups"))
}

func (p *VaultPublication) record(ctx context.Context, open OpenStore) error {
	db, err := open(ctx, p.connection.prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	root := vaultRoot(p.connection.prior)
	n := p.note
	if string(p.file.Data) == n.Content {
		return db.ConfirmVaultAgreement(ctx, root, n)
	}
	n.Revision++
	n.Updated = time.Now().UTC()
	n.Content = string(p.file.Data)
	return db.SaveVaultAgreement(ctx, root, service.Change{Memory: n, Expected: p.note.Revision}, nil)
}

// SavedNote refreshes the terminal after publication restored the raw properties and line endings.
func (p *VaultPublication) SavedNote(ctx context.Context, open OpenStore) (models.Memory, error) {
	cfg := p.connection.prefs.Config
	cfg.ReadOnly = true
	db, err := open(ctx, cfg)
	if err != nil {
		return models.Memory{}, err
	}
	defer db.DB.Close()
	return db.Get(ctx, p.note.ID)
}
