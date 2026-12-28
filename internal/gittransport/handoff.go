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
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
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

// Worktree compares the index, file contents and untracked files without invoking
// filters or recording paths. The caller sets the deadline. An empty digest
// means the comparison is unavailable.
func Worktree(ctx context.Context, dir string) string {
	const (
		limit    = 2048
		maxBytes = 16 << 20
	)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return ""
	}
	defer root.Close()
	plan := filesystem.NewPlan(dir)
	sum := sha256.New()
	remaining, count := int64(maxBytes), 0
	repo := localRepo(dir)
	index, err := repo.git(ctx, "--work-tree="+dir, "ls-files", "-z", "--stage")
	if err != nil {
		return ""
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
		return ""
	}
	tracked := strings.Count(index, "\x00")
	if tracked+strings.Count(others, "\x00") > limit {
		return ""
	}
	for records := index + others; records != ""; {
		if ctx.Err() != nil || remaining <= 0 {
			return ""
		}
		var record string
		record, records, _ = strings.Cut(records, "\x00")
		name := record
		if count < tracked {
			_, name, _ = strings.Cut(record, "\t")
		}
		data, exists, readErr := plan.ReadLimit(name, remaining)
		if readErr != nil {
			return ""
		}
		var mode os.FileMode
		if exists {
			info, statErr := root.Lstat(name)
			if statErr != nil || !info.Mode().IsRegular() {
				return ""
			}
			mode = info.Mode()
		}
		remaining -= int64(len(data))
		fmt.Fprintf(sum, "%t %s\x00%t %o %x\n", count < tracked, record, exists, mode, sha256.Sum256(data))
		count++
	}
	if ctx.Err() != nil {
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil))
}
