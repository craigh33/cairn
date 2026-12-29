package gittransport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Head identifies the direct local branch and the commit it presently names.
type Head struct {
	Ref, Commit string
	Birth       string `json:"-"` // Optional digest of the original branch reflog.
}

// ErrNoBranch distinguishes a detached, unborn or missing branch from unavailable Git.
var ErrNoBranch = errors.New("check out a local branch with a commit to use a branch handoff")

// CurrentHead checks the exact symbolic HEAD without guessing from matching tips.
func CurrentHead(ctx context.Context, dir string) (Head, error) {
	repo := localRepo(dir)
	ref, err := repo.git(ctx, "symbolic-ref", "--quiet", "--no-recurse", "HEAD")
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
			return Head{}, ErrNoBranch
		}
		return Head{}, errors.New("local Git metadata unavailable")
	}
	if !strings.HasPrefix(ref, "refs/heads/") || !utf8.ValidString(ref) ||
		strings.IndexFunc(ref, unicode.IsControl) >= 0 {
		return Head{}, ErrNoBranch
	}
	// Resolve the reflog directory before Git confirms the active branch.
	common, commonErr := repo.git(ctx, "rev-parse", "--path-format=absolute", "--git-common-dir")
	raw, err := repo.git(
		ctx,
		"for-each-ref",
		"--count=1",
		"--format=%(refname)%00%(objectname)%00%(objecttype)%00%(symref)%00%(HEAD)",
		"--",
		ref,
	)
	fields := strings.Split(raw, "\x00")
	if err != nil || len(fields) != 5 || fields[0] != ref || !objectID(fields[1]) || fields[2] != commitType ||
		fields[3] != "" || fields[4] != "*" {
		return Head{}, ErrNoBranch
	}
	head := Head{Ref: ref, Commit: fields[1]}
	if commonErr == nil && filepath.IsAbs(common) {
		head.Birth = head.branchBirth(ctx, common)
	}
	return head, nil
}

// Read only the two object IDs so no author details or log messages enter the digest.
func (h Head) branchBirth(ctx context.Context, common string) string {
	if ctx.Err() != nil {
		return ""
	}
	root, err := os.OpenRoot(common)
	if err != nil {
		return ""
	}
	defer root.Close()
	name := "logs/" + h.Ref
	info, err := root.Lstat(name)
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := root.Open(name)
	if err != nil {
		return ""
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		return ""
	}
	birth := reflogBirth(file)
	if birth == "" {
		return ""
	}
	n := len(h.Commit)
	ids := make([]byte, 2*(n+1))
	if _, err = io.ReadFull(file, ids); err != nil || ctx.Err() != nil {
		return ""
	}
	first := string(ids[n+1 : 2*n+1])
	if string(ids[:n+1]) != strings.Repeat("0", n)+" " || ids[len(ids)-1] != ' ' || !objectID(first) {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(birth+" "+first)))
}

type worktreeBudget struct {
	files int
	bytes int64
}

var errWorktree = errors.New("worktree comparison unavailable (2,048 files, 16 MiB max). Check Git and links")

// Worktree compares the index, file contents and submodules without invoking
// filters or recording paths. An incomplete comparison returns no digest.
func Worktree(ctx context.Context, dir string) (string, error) {
	const (
		limit    = 2048
		maxBytes = 16 << 20
	)
	budget := worktreeBudget{files: limit, bytes: maxBytes}
	digest, err := budget.digest(ctx, dir)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return digest, err
}

func (b *worktreeBudget) digest(ctx context.Context, dir string) (string, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", errWorktree
	}
	defer root.Close()
	plan := filesystem.NewPlan(dir)
	sum := sha256.New()
	repo := localRepo(dir)
	index, err := repo.git(ctx, "--work-tree="+dir, "ls-files", "-z", "--stage")
	if err != nil {
		return "", errWorktree
	}
	others, err := repo.git(
		ctx,
		"--work-tree="+dir,
		"-c",
		"core.excludesFile="+os.DevNull,
		"ls-files",
		"-z",
		"--others",
		"--exclude-standard",
	)
	if err != nil {
		return "", errWorktree
	}
	tracked := strings.Count(index, "\x00")
	b.files -= tracked + strings.Count(others, "\x00")
	if b.files < 0 {
		return "", errWorktree
	}
	records := index + others
	for count := 0; records != ""; count++ {
		if ctx.Err() != nil {
			return "", errWorktree
		}
		var record string
		record, records, _ = strings.Cut(records, "\x00")
		name := record
		var stage string
		if count < tracked {
			stage, name, _ = strings.Cut(record, "\t")
		}
		state, readErr := b.entry(ctx, root, plan, name, stage)
		if readErr != nil {
			return "", readErr
		}
		fmt.Fprintf(sum, "%t %s\x00%s\n", count < tracked, record, state)
	}
	return hex.EncodeToString(sum.Sum(nil)), nil
}

func (b *worktreeBudget) entry(
	ctx context.Context,
	root *os.Root,
	plan *filesystem.Plan,
	name, stage string,
) (string, error) {
	if strings.HasPrefix(stage, "160000 ") {
		state, err := b.submodule(ctx, root, name, stage)
		if err != nil {
			return "", fmt.Errorf("submodule %q: %w", name, err)
		}
		return state, nil
	}
	// ReadLimit treats zero as unlimited. Probe for one byte at the boundary.
	data, exists, err := plan.ReadLimit(name, max(1, b.bytes))
	if err != nil || int64(len(data)) > b.bytes {
		return "", errWorktree
	}
	var mode os.FileMode
	if exists {
		info, statErr := root.Lstat(name)
		if statErr != nil || !info.Mode().IsRegular() {
			return "", errWorktree
		}
		mode = info.Mode()
	}
	b.bytes -= int64(len(data))
	return fmt.Sprintf("%t %o %x", exists, mode, sha256.Sum256(data)), nil
}

func (b *worktreeBudget) submodule(ctx context.Context, root *os.Root, name, stage string) (string, error) {
	if !strings.HasSuffix(stage, " 0") {
		return "", errors.New("resolve the Git index conflict and retry")
	}
	if !models.ValidPath(name) {
		return "", errors.New("check the submodule path and retry")
	}
	for part := name; part != "."; part = path.Dir(part) {
		info, err := root.Lstat(part)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.IsDir() || path.Base(part) == ".git" {
			return "", errors.New("check for links and restore the submodule directory")
		}
	}
	dir, err := root.Open(name)
	if errors.Is(err, os.ErrNotExist) {
		return "absent", nil
	}
	if err != nil {
		return "", errors.New("check submodule directory permissions and retry")
	}
	defer dir.Close()
	marker, err := root.Lstat(name + "/.git")
	if errors.Is(err, os.ErrNotExist) {
		if _, err = dir.ReadDir(1); errors.Is(err, io.EOF) {
			return "empty", nil
		}
		return "", errors.New("preserve local files, then initialize the submodule or leave its directory empty")
	}
	if err != nil || !marker.IsDir() && !marker.Mode().IsRegular() {
		return "", errors.New("repair the submodule Git metadata and retry")
	}
	child := filepath.Join(root.Name(), name)
	head, err := localRepo(child).git(ctx, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil || !objectID(head) {
		return "", errors.New("check out a valid submodule commit and retry")
	}
	digest, err := b.digest(ctx, child)
	if err != nil {
		return "", err
	}
	return head + " " + digest, nil
}
