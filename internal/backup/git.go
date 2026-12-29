package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	heads            = "refs/heads/"
	headRef          = "HEAD"
	plainFile        = "100644"
	executableFile   = "100755"
	timeout          = 90 * time.Second
	localProtocol    = "file"
	maxReviewCommits = 100
)

// Binding lives in the private profile. A remote or branch is never taken from a portable file.
type Binding struct {
	Remote    string `json:"remote"`
	Base      string `json:"base"`
	Branch    string `json:"branch"`
	Folder    string `json:"folder"`
	Published string `json:"published,omitempty"`
	Review    bool   `json:"review,omitempty"`
}

// Validate limits writes to a dedicated branch and a .cairn subtree.
func (b Binding) Validate() error {
	if b.Remote == "" || strings.IndexFunc(b.Remote, unicode.IsControl) >= 0 ||
		(!filepath.IsAbs(b.Remote) && (!models.ValidRepository(b.Remote) || strings.HasPrefix(b.Remote, "local:"))) {
		return errors.New("use a credential-free HTTPS or SSH address or an absolute local bare repository path")
	}
	for _, branch := range []string{b.Base, b.Branch} {
		if branch == "" || !models.ValidRef(branch) || strings.HasPrefix(branch, "refs/") ||
			strings.EqualFold(branch, headRef) {
			return errors.New("choose valid Git branch names")
		}
	}
	if strings.EqualFold(b.Base, b.Branch) {
		return errors.New("choose a backup branch distinct from the base branch")
	}
	if !safePath(b.Folder) || path.Base(b.Folder) != ".cairn" {
		return errors.New("choose a relative .cairn destination")
	}
	return nil
}

// Tips pins the reviewed base and working branch, including their absence.
type Tips struct {
	Base string `json:"base_commit,omitempty"`
	Head string `json:"head_commit,omitempty"`
}

type checkoutMode uint8

const (
	forPush checkoutMode = iota
	forSync
	forRestore
	forBaseRestore
)

type checkout struct {
	tree

	dir, protocol, address string
	binding                Binding
	reviewPush             bool
	sync                   bool
	verifyFetch            bool
	verifyPush             bool
	tips                   Tips
	base                   tree
	checked                map[string]bool
	remaining              int
	commits                int
}

type tree struct {
	files     map[string]string
	owned     map[string]bool
	unrelated map[string]string
}

// A bare scratch repository never checks out provider files, runs filters or
// touches the user's working directory, index or existing branches.
func openCheckout(ctx context.Context, b Binding, mode checkoutMode) (*checkout, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	g := &checkout{binding: b, protocol: "ssh", address: b.Remote, sync: mode == forSync}
	if g.sync {
		mode = forPush
	}
	g.reviewPush = b.Review && mode == forPush
	switch {
	case filepath.IsAbs(b.Remote):
		if err := g.localAddress(); err != nil {
			return nil, err
		}
	case !strings.Contains(b.Remote, ":"):
		g.protocol, g.address = "https", "https://github.com/"+b.Remote
	case strings.HasPrefix(b.Remote, "https://"):
		g.protocol = "https"
	}
	g.verifyFetch = g.protocol != localProtocol && (b.Review || mode == forPush)
	g.verifyPush = g.verifyFetch && mode == forPush
	dir, err := os.MkdirTemp("", "cairn-backup-*")
	if err != nil {
		return nil, errors.New("cannot prepare private Git workspace")
	}
	g.dir = dir
	if err = g.load(ctx, mode); err != nil {
		g.close()
		return nil, err
	}
	return g, nil
}

func (g *checkout) localAddress() error {
	for _, name := range []string{"", "objects", "refs", headRef} {
		info, err := os.Lstat(filepath.Join(g.address, name))
		if err != nil || (name != headRef && !info.IsDir()) || (name == headRef && !info.Mode().IsRegular()) {
			return errors.New("select a local bare Git repository without links")
		}
	}
	raw := filepath.ToSlash(g.address)
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	g.address = (&url.URL{Scheme: localProtocol, Path: raw}).String()
	g.protocol = localProtocol
	return nil
}

func (g *checkout) close() { _ = os.RemoveAll(g.dir) }

func (g *checkout) git(ctx context.Context, args ...string) ([]byte, error) {
	return gittransport.Run(ctx, g.dir, g.protocol, nil, args...)
}

func (g *checkout) reviewAddress(ctx context.Context) error {
	if !g.verifyFetch {
		return nil
	}
	data, err := g.git(ctx, "remote", "get-url", "--all", g.address)
	if err != nil || string(data) != g.address+"\n" {
		return errors.New("cannot verify the backup source, check Git URL rewrites")
	}
	if g.verifyPush {
		data, err = g.git(ctx, "remote", "get-url", "--push", "--all", g.address)
		if err != nil || string(data) != g.address+"\n" {
			return errors.New("cannot verify the reviewed destination, check Git URL rewrites and push URLs")
		}
	}
	return nil
}

func (g *checkout) lookup(ctx context.Context) (Tips, error) {
	if err := g.reviewAddress(ctx); err != nil {
		return Tips{}, err
	}
	data, err := g.git(ctx, "ls-remote", "--heads", "--", g.address)
	if err != nil {
		return Tips{}, errors.New("cannot read backup branches, check Git access and retry")
	}
	var tips Tips
	for line := range strings.SplitSeq(string(data), "\n") {
		id, name, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		switch name {
		case heads + g.binding.Base:
			tips.Base = id
		case heads + g.binding.Branch:
			tips.Head = id
		}
	}
	if len(data) > 0 && tips == (Tips{}) {
		return Tips{}, errors.New("base branch not found, review the repository binding")
	}
	return tips, nil
}

func (g *checkout) load(ctx context.Context, mode checkoutMode) error {
	if _, err := g.git(ctx, "init", "--bare", "--template=", "."); err != nil {
		return errors.New("cannot initialise a private backup workspace, check Git installation")
	}
	if g.verifyFetch {
		// Git can interpret a literal URL as a remote name. Resolve the exact argument used for transfers.
		if _, err := g.git(ctx, "config", "--local", "remote."+g.address+".url", g.address); err != nil {
			return errors.New("cannot configure the reviewed Git remote")
		}
	}
	tips, err := g.lookup(ctx)
	if err != nil {
		return err
	}
	g.tips = tips
	if g.reviewPush {
		if tips.Base == "" {
			return errors.New("a pull request needs an existing base branch")
		}
		g.checked = make(map[string]bool)
		g.remaining = gittransport.MaxTransfer
	}
	branch, tip := g.binding.Branch, tips.Head
	if mode == forBaseRestore || mode == forPush && tip == "" {
		branch, tip = g.binding.Base, tips.Base
	}
	if tip == "" {
		return nil
	}
	depth := 1
	reviewHistory := g.reviewPush && tip != tips.Base
	if reviewHistory {
		depth += maxReviewCommits
	}
	if err = g.reviewAddress(ctx); err != nil {
		return err
	}
	if _, err = g.git(
		ctx,
		"fetch",
		"--quiet",
		"--no-tags",
		"--no-recurse-submodules",
		"--no-auto-maintenance",
		"--depth="+strconv.Itoa(depth),
		"--",
		g.address,
		heads+branch,
	); err != nil {
		return errors.New("cannot fetch backup branch within limits, check access and retry")
	}
	rev, err := g.git(ctx, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil || strings.TrimSpace(string(rev)) != tip {
		return errors.New("remote moved, preview again")
	}
	if reviewHistory {
		return g.reviewHistory(ctx)
	}
	return g.readTree(ctx, tip)
}

// Check each commit, including reverted edits that would still be visible in the PR history.
func (g *checkout) reviewHistory(ctx context.Context) error {
	history, err := g.git(ctx, "rev-list", "--reverse", "--topo-order", "--parents",
		"--max-count="+strconv.Itoa(maxReviewCommits+1), g.tips.Base+".."+g.tips.Head, "--")
	if err != nil {
		return errors.New("cannot verify review history, start a new branch from the current base")
	}
	if err = g.readTree(ctx, g.tips.Base); err != nil {
		return err
	}
	g.base = g.tree
	known := map[string]bool{g.tips.Base: true}
	for line := range strings.SplitSeq(strings.TrimSpace(string(history)), "\n") {
		commit := strings.Fields(line)
		if len(commit) < 2 || len(known) > maxReviewCommits {
			return errors.New("review history is incomplete or too long, start a new branch from the current base")
		}
		for _, parent := range commit[1:] {
			if !known[parent] {
				return errors.New("review branch diverged, start a new branch from the current base")
			}
		}
		if err = g.readTree(ctx, commit[0]); err != nil {
			return err
		}
		if !maps.Equal(g.base.unrelated, g.unrelated) {
			return errors.New("review branch changes unrelated files, choose a dedicated backup branch")
		}
		known[commit[0]] = true
	}
	g.commits = len(known) - 1
	return nil
}

func (g *checkout) readTree(ctx context.Context, tip string) error {
	g.tree = tree{files: make(map[string]string), unrelated: make(map[string]string)}
	if _, err := g.git(ctx, "read-tree", tip); err != nil {
		return errors.New("cannot read backup tree")
	}
	raw, err := g.git(ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return errors.New("cannot list backup tree")
	}
	if err = g.index(raw); err != nil {
		return err
	}
	var manifest []byte
	var preserved map[string]bool
	if g.sync && g.reviewPush {
		preserved = make(map[string]bool)
	}
	if _, ok := g.files[manifestName]; ok {
		manifest, err = g.blob(ctx, g.files[manifestName])
		if err != nil {
			return err
		}
		g.owned, err = g.ownedFiles(ctx, manifest, g.files, preserved)
		if err != nil {
			return err
		}
	}
	if g.reviewPush {
		err = g.reviewFiles(ctx, manifest)
	}
	// Review the backup history, then leave standalone copies out of sync.
	for name := range preserved {
		delete(g.owned, name)
	}
	return err
}

// Apply the portable file rules to each distinct path and revision only once.
func (g *checkout) reviewFiles(ctx context.Context, manifest []byte) error {
	var files Inventory
	for name, fingerprint := range g.files {
		if !g.owned[name] {
			g.unrelated[g.binding.Folder+"/"+name] = fingerprint
			continue
		}
		key := fingerprint + ":" + name
		if g.checked[key] {
			continue
		}
		data := manifest
		if name != manifestName {
			var err error
			data, err = g.blob(ctx, fingerprint)
			if err != nil {
				return err
			}
		}
		g.remaining -= len(data)
		if g.remaining < 0 {
			return errors.New("review history exceeds backup limits, start a new branch from the current base")
		}
		g.checked[key] = true
		files.Files = append(files.Files, models.File{Path: name, Data: data})
	}
	return files.validate()
}

func (g *checkout) index(raw []byte) error {
	folder := g.binding.Folder
	folded := strings.ToLower(folder)
	names := make(map[string]bool)
	for line := range bytes.SplitSeq(raw, []byte{0}) {
		if len(line) == 0 {
			continue
		}
		meta, name, ok := strings.Cut(string(line), "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return errors.New("invalid backup index")
		}
		key := strings.ToLower(name)
		if key == folded || strings.HasPrefix(folded, key+"/") {
			return errors.New("backup folder collides with an existing file")
		}
		relative, under := strings.CutPrefix(name, folder+"/")
		if !under {
			if strings.HasPrefix(key, folded+"/") {
				return errors.New("backup folder differs from an existing path only by case")
			}
			if g.reviewPush {
				g.unrelated[name] = meta
			}
			continue
		}
		if !safePath(relative) || names[strings.ToLower(relative)] ||
			!slices.Contains([]string{plainFile, executableFile}, fields[0]) {
			return errors.New("unsafe or linked file in remote backup")
		}
		names[strings.ToLower(relative)] = true
		g.files[relative] = fields[0] + "," + fields[1]
	}
	return nil
}

func (g *checkout) blob(ctx context.Context, fingerprint string) ([]byte, error) {
	_, id, found := strings.Cut(fingerprint, ",")
	if !found {
		return nil, errors.New("missing backup file")
	}
	raw, err := g.git(ctx, "cat-file", "blob", id)
	if err != nil {
		return nil, errors.New("missing or oversized backup file")
	}
	return raw, nil
}

// A project preference file has no manifest entry. Verify its scope and
// schema before treating a pre-existing file as replaceable or removable.
func (g *checkout) ownedFiles(
	ctx context.Context, raw []byte, files map[string]string, preserved map[string]bool,
) (map[string]bool, error) {
	var m models.Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) || dec.Decode(&m) != nil || m.Validate() != nil {
		return nil, errors.New("invalid backup manifest")
	}
	roots := make(map[string]string)
	if g.sync && preserved == nil {
		return ownership(m.Entries, files, roots)
	}
	paths := entryPaths(m.Entries, nil)
	for name, fingerprint := range files {
		project := path.Base(path.Dir(name))
		if paths[strings.ToLower(name)] > 0 || !models.ValidName(project) ||
			name != (dotfiles.PreferenceCopies{Project: project}).Path() {
			continue
		}
		data, err := g.blob(ctx, fingerprint)
		if err != nil {
			return nil, err
		}
		_, valid := dotfiles.DecodePreferences(data, project)
		if !valid || !strings.HasPrefix(fingerprint, plainFile+",") {
			return nil, errors.New("review invalid project preferences in the backup")
		}
		roots[strings.ToLower(name)] = name
		if preserved != nil {
			preserved[name] = true
		}
	}
	return ownership(m.Entries, files, roots)
}

func ownership(entries []models.Entry, files, roots map[string]string) (map[string]bool, error) {
	paths := entryPaths(entries, roots)
	roots[manifestName], roots[config.PreferencesFile] = manifestName, config.PreferencesFile
	bundles := make(map[string]bool)
	for _, entry := range entries {
		key := strings.ToLower(entry.Path)
		if roots[key] != "" || paths[key] > 1 || !safePath(entry.Path) ||
			!strings.HasPrefix(entry.Path, entry.Scope.Prefix()+"/") {
			return nil, errors.New("unsafe path in backup manifest")
		}
		roots[key] = entry.Path
		bundles[entry.Path] = entry.Kind == models.Bundle
	}
	owned := make(map[string]bool)
	for name := range files {
		key := strings.ToLower(name)
		if paths[key] != 0 && roots[key] == "" {
			return nil, errors.New("backup directory collides with a remote file")
		}
		for part := name; part != "."; part = path.Dir(part) {
			root := roots[strings.ToLower(part)]
			if root == "" {
				continue
			}
			descendant := part != name
			if root != part || bundles[root] != descendant {
				return nil, errors.New("remote file conflicts with a backup path")
			}
			owned[name] = true
			break
		}
	}
	return owned, nil
}
