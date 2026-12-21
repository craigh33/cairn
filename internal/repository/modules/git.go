package modules

import (
	"bytes"
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	headRef         = "HEAD"
	fileProtocol    = "file"
	heads           = "refs/heads/"
	tags            = "refs/tags/"
	transferTimeout = 90 * time.Second
)

type gitTree struct {
	dir, repo, protocol string
	ref, commit         string
	ancestors           map[string]bool
	blobs               map[string]blob
}

type blob struct {
	id, mode string
}

func repository(repo string) (string, bool, error) {
	if repo == "" || !printable(repo) || strings.HasPrefix(repo, "local:") {
		return "", false, errors.New("expected a repository address or explicit folder")
	}
	if filepath.IsAbs(repo) || strings.HasPrefix(repo, ".") || !strings.ContainsAny(repo, "/:") {
		dir, err := filepath.Abs(repo)
		info, statErr := os.Lstat(dir)
		if err != nil || statErr != nil || !info.IsDir() {
			return "", false, errors.New("select an existing local directory without links")
		}
		return dir, true, nil
	}
	if !models.ValidRepository(repo) {
		return "", false, errors.New("use owner/repo, HTTPS or SSH without credentials")
	}
	if !strings.Contains(repo, ":") {
		repo = "https://github.com/" + repo
	}
	return repo, false, nil
}

func gitSource(dir string) bool {
	_, err := os.Lstat(filepath.Join(dir, ".git"))
	if !errors.Is(err, os.ErrNotExist) {
		return true
	}
	for _, name := range []string{headRef, "objects", "refs"} {
		if _, err = os.Lstat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

func fetchGit(ctx context.Context, address, ref string, local bool) (*gitTree, error) {
	if !models.ValidRef(ref) {
		return nil, errors.New("invalid Git ref")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return nil, errors.New("install Git to read a remote repository")
	}
	dir, err := os.MkdirTemp("", "cairn-modules-*")
	if err != nil {
		return nil, errors.New("cannot prepare isolated source directory")
	}
	g := &gitTree{dir: dir, repo: address, protocol: "ssh"}
	if local {
		g.protocol = fileProtocol
		name := filepath.ToSlash(address)
		if !strings.HasPrefix(name, "/") {
			name = "/" + name
		}
		g.repo = (&url.URL{Scheme: fileProtocol, Path: name}).String()
	} else if strings.HasPrefix(address, "https://") {
		g.protocol = "https"
	}
	if err = g.fetch(ctx, ref); err != nil {
		_ = os.RemoveAll(dir)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}
	return g, nil
}

func (g *gitTree) fetch(ctx context.Context, ref string) error {
	if _, err := g.run(ctx, "init", "--bare", "--template=", "."); err != nil {
		return errors.New("cannot initialise private Git storage")
	}
	var err error
	if g.ref, err = g.resolve(ctx, ref); err != nil {
		return err
	}
	if _, err = g.run(
		ctx,
		"fetch",
		"--quiet",
		"--no-tags",
		"--no-recurse-submodules",
		"--no-auto-maintenance",
		"--",
		g.repo,
		g.ref,
	); err != nil {
		return errors.New("cannot fetch revision within limits, check network, access and ref")
	}
	hash, err := g.run(ctx, "rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return errors.New("expected a Git commit")
	}
	g.commit = strings.TrimSpace(string(hash))
	history, err := g.run(ctx, "rev-list", "--max-count=100000", g.commit)
	if err != nil {
		return errors.New("cannot verify Git history")
	}
	g.ancestors = map[string]bool{}
	for ancestor := range strings.FieldsSeq(string(history)) {
		g.ancestors[ancestor] = true
	}
	tree, err := g.run(ctx, "ls-tree", "-rz", "--full-tree", g.commit)
	if err != nil {
		return errors.New("cannot read Git tree within inventory limits")
	}
	g.blobs = map[string]blob{}
	for line := range strings.SplitSeq(string(tree), "\x00") {
		if line == "" {
			continue
		}
		meta, name, ok := strings.Cut(line, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return errors.New("invalid Git tree")
		}
		g.blobs[name] = blob{mode: fields[0], id: fields[2]}
	}
	return nil
}

func (g *gitTree) resolve(ctx context.Context, ref string) (string, error) {
	const sha1Digits, sha256Digits = 40, 64
	if (len(ref) == sha1Digits || len(ref) == sha256Digits) && strings.Trim(ref, "0123456789abcdefABCDEF") == "" {
		return strings.ToLower(ref), nil
	}
	if strings.HasPrefix(ref, heads) || strings.HasPrefix(ref, tags) {
		return ref, nil
	}
	args := []string{"ls-remote", "--symref", "--", g.repo}
	if ref == "" || ref == headRef {
		args = append(args, headRef)
	} else {
		args = append(args, heads+ref, tags+ref)
	}
	raw, err := g.run(ctx, args...)
	if err != nil {
		return "", errors.New("cannot reach Git repository, check network, host and access")
	}
	return resolveRef(string(raw), ref)
}

func resolveRef(raw, ref string) (string, error) {
	var found string
	for line := range strings.SplitSeq(raw, "\n") {
		left, right, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		if right == headRef && strings.HasPrefix(left, "ref: "+heads) {
			branch := strings.TrimPrefix(left, "ref: ")
			if models.ValidRef(branch) {
				return branch, nil
			}
		}
		if right == heads+ref || right == tags+ref {
			if found != "" {
				return "", errors.New("ambiguous ref, choose refs/heads or refs/tags")
			}
			found = right
		}
	}
	if found == "" {
		return "", errors.New("missing Git ref, select an existing branch, tag or commit")
	}
	return found, nil
}

func (g *gitTree) run(ctx context.Context, args ...string) ([]byte, error) {
	return gittransport.Run(ctx, g.dir, g.protocol, nil, args...)
}

func (g *gitTree) file(ctx context.Context, name string) ([]byte, bool, error) {
	b, ok := g.blobs[name]
	if !ok {
		return nil, false, nil
	}
	if b.mode != "100644" && b.mode != "100755" {
		return nil, false, errors.New("expected a regular Git blob")
	}
	data, err := g.run(ctx, "cat-file", "blob", b.id)
	if err != nil || len(data) > maxFile || bytes.HasPrefix(data, []byte("version https://git-lfs.github.com/spec/")) {
		return nil, false, errors.New("unavailable, oversized or LFS-backed Git blob")
	}
	return data, true, nil
}

// Materialize only the named bundle for shared validation by agentskills.
// No checkout, attribute expansion, filters or repository helpers are used.
func (g *gitTree) materialize(ctx context.Context, dir string) error {
	plan := filesystem.NewPlan(filepath.Join(g.dir, "selected"))
	paths := map[string]string{}
	var size int
	for name, b := range g.blobs {
		if !strings.HasPrefix(name, dir+"/") {
			continue
		}
		if !safePath(name) || !reserve(paths, name) || len(paths) > maxFiles {
			return errors.New("invalid or oversized Git skill")
		}
		data, ok, err := g.file(ctx, name)
		size += len(data)
		if err != nil || !ok || size > maxTotal {
			return errors.New("review missing, linked or oversized skill files")
		}
		file := models.File{Path: path.Clean(name), Data: data, Executable: b.mode == "100755"}
		if err = plan.Add(file, nil); err != nil {
			return errors.New("conflicting skill paths")
		}
	}
	if err := plan.Apply(""); err != nil {
		return errors.New("cannot prepare private skill inventory")
	}
	return nil
}
