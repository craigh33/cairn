package gittransport

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/craigh33/cairn/internal/filesystem"
)

// Head identifies the direct local branch and the commit it presently names.
type Head struct {
	Ref, Commit string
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
	raw, err := repo.git(
		ctx,
		"for-each-ref",
		"--count=1",
		"--format=%(refname)%00%(objectname)%00%(objecttype)%00%(symref)",
		"--",
		ref,
	)
	fields := strings.Split(raw, "\x00")
	if err != nil || len(fields) != 4 || fields[0] != ref || !objectID(fields[1]) || fields[2] != commitType ||
		fields[3] != "" {
		return Head{}, ErrNoBranch
	}
	return Head{Ref: ref, Commit: fields[1]}, nil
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
