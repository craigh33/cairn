package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	heads          = "refs/heads/"
	headRef        = "HEAD"
	plainFile      = "100644"
	executableFile = "100755"
	timeout        = 90 * time.Second
	localProtocol  = "file"
)

// Binding lives in the private profile. A remote or branch is never taken from a portable file.
type Binding struct {
	Remote    string `json:"remote"`
	Base      string `json:"base"`
	Branch    string `json:"branch"`
	Folder    string `json:"folder"`
	Published string `json:"published,omitempty"`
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

type checkout struct {
	dir, protocol, address string
	binding                Binding
	tips                   Tips
	files                  map[string]string
	owned                  map[string]bool
}

// A bare scratch repository never checks out provider files, runs filters or
// touches the user's working directory, index or existing branches.
func openCheckout(ctx context.Context, b Binding) (*checkout, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	g := &checkout{binding: b, protocol: "ssh", address: b.Remote}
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
	dir, err := os.MkdirTemp("", "cairn-backup-*")
	if err != nil {
		return nil, errors.New("cannot prepare private Git workspace")
	}
	g.dir = dir
	if err = g.load(ctx); err != nil {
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

func (g *checkout) lookup(ctx context.Context) (Tips, error) {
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

func (g *checkout) load(ctx context.Context) error {
	if _, err := g.git(ctx, "init", "--bare", "--template=", "."); err != nil {
		return errors.New("cannot initialise a private backup workspace, check Git installation")
	}
	tips, err := g.lookup(ctx)
	if err != nil {
		return err
	}
	g.tips = tips
	g.files = map[string]string{}
	if tips == (Tips{}) {
		return nil
	}
	branch, tip := g.binding.Branch, tips.Head
	if tip == "" {
		branch, tip = g.binding.Base, tips.Base
	}
	if _, err = g.git(
		ctx,
		"fetch",
		"--quiet",
		"--no-tags",
		"--no-recurse-submodules",
		"--no-auto-maintenance",
		"--depth=1",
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
	if _, err = g.git(ctx, "read-tree", tip); err != nil {
		return errors.New("cannot read backup tree")
	}
	raw, err := g.git(ctx, "ls-files", "--stage", "-z")
	if err != nil {
		return errors.New("cannot list backup tree")
	}
	if err = g.index(raw); err != nil {
		return err
	}
	if _, ok := g.files[manifestName]; !ok {
		return nil
	}
	manifest, err := g.blob(ctx, manifestName)
	if err != nil {
		return err
	}
	g.owned, err = ownership(manifest, g.files)
	return err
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

func (g *checkout) blob(ctx context.Context, name string) ([]byte, error) {
	_, id, found := strings.Cut(g.files[name], ",")
	if !found {
		return nil, errors.New("missing backup file")
	}
	raw, err := g.git(ctx, "cat-file", "blob", id)
	if err != nil {
		return nil, errors.New("missing or oversized backup file")
	}
	return raw, nil
}

func ownership(raw []byte, files map[string]string) (map[string]bool, error) {
	var m models.Manifest
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if !json.Valid(raw) || dec.Decode(&m) != nil || m.Validate() != nil {
		return nil, errors.New("invalid backup manifest")
	}
	paths := entryPaths(m.Entries)
	roots := map[string]string{manifestName: manifestName, config.PreferencesFile: config.PreferencesFile}
	bundles := make(map[string]bool)
	for _, entry := range m.Entries {
		key := strings.ToLower(entry.Path)
		if paths[key] > 1 || !safePath(entry.Path) || !strings.HasPrefix(entry.Path, entry.Scope.Prefix()+"/") {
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
