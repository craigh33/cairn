package gittransport

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Evidence ties locally observed commits to a single checkout and its Git metadata.
type Evidence struct {
	Checkout string `json:"checkout"`
	GitDir   string `json:"git_dir"`
	Common   string `json:"common"`
	Source   string `json:"source,omitempty"`
	Target   string `json:"target,omitempty"`
}

// Observe checks an exact local tag or both local heads without fetching objects.
// A repository identity is returned even when a requested tag does not yet exist.
func Observe(ctx context.Context, dir string, e models.Expiry, pin Evidence) (Evidence, bool, error) {
	if !filepath.IsAbs(dir) || !e.Git() {
		return Evidence{}, false, errors.New("invalid Git condition")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	repo := localRepo(dir)
	id, err := repo.identity(ctx)
	if err != nil ||
		pin != (Evidence{}) && (pin.Checkout != id.Checkout || pin.GitDir != id.GitDir || pin.Common != id.Common) {
		return Evidence{}, false, errors.New("checkout unavailable or changed")
	}
	observed := id
	err = repo.refs(ctx, e, &observed)
	confirmed := err == nil
	if confirmed && e.Release == "" {
		confirmed, err = repo.branch(ctx, pin, observed)
	}
	after, identityErr := repo.identity(ctx)
	if identityErr != nil || id != after || ctx.Err() != nil {
		return Evidence{}, false, errors.New("checkout changed while checking expiry")
	}
	return observed, confirmed, err
}

type localRepo string

const commitType = "commit"

func (r localRepo) git(ctx context.Context, args ...string) (string, error) {
	options := []string{
		"--git-dir=" + filepath.Join(string(r), ".git"),
		"-c",
		"core.commitGraph=false",
		"-c",
		"core.fsmonitor=false",
	}
	raw, err := run(ctx, string(r), "", nil, append(options, args...)...)
	return strings.TrimSuffix(string(raw), "\n"), err
}

func (r localRepo) identity(ctx context.Context) (Evidence, error) {
	var id Evidence
	marker, err := os.Lstat(filepath.Join(string(r), ".git"))
	if err != nil || !marker.IsDir() && !marker.Mode().IsRegular() {
		return id, errors.New("missing checkout")
	}
	if id.Checkout, err = filesystem.DirectoryID(string(r)); err != nil {
		return id, err
	}
	raw, err := r.git(ctx, "rev-parse", "--absolute-git-dir", "--path-format=absolute", "--git-common-dir")
	gitDir, common, ok := strings.Cut(raw, "\n")
	if err != nil || !ok || !filepath.IsAbs(gitDir) || !filepath.IsAbs(common) {
		return id, errors.New("cannot identify Git directories")
	}
	if id.GitDir, err = filesystem.DirectoryID(gitDir); err != nil {
		return id, err
	}
	id.Common, err = filesystem.DirectoryID(common)
	return id, err
}

func (r localRepo) refs(ctx context.Context, e models.Expiry, id *Evidence) error {
	source, target := "refs/heads/"+e.Branch, "refs/heads/"+e.Target
	args := []string{
		"for-each-ref",
		"--count=2",
		"--format=%(refname)%00%(objectname)%00%(objecttype)%00%(symref)",
		"--",
	}
	if e.Release != "" {
		source = "refs/tags/" + e.Release
		args = append(args, source)
	} else {
		args = append(args, source, target)
	}
	raw, err := r.git(ctx, args...)
	if err != nil {
		return errors.New("local refs unavailable")
	}
	for line := range strings.SplitSeq(raw, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 4 || fields[3] != "" || !objectID(fields[1]) {
			continue
		}
		name, oid, kind := fields[0], fields[1], fields[2]
		switch {
		case name == source && e.Release != "" && kind == "tag":
			id.Source, err = r.git(ctx, "rev-parse", "--verify", "--end-of-options", oid+"^{commit}")
			if err != nil || !objectID(id.Source) {
				return errors.New("missing local tag commit")
			}
		case name == source && kind == commitType:
			id.Source = oid
		case name == target && kind == commitType:
			id.Target = oid
		}
	}
	if id.Source == "" || e.Release == "" && id.Target == "" {
		return errors.New("local ref or commit unavailable")
	}
	return nil
}

func (r localRepo) branch(ctx context.Context, pin, id Evidence) (bool, error) {
	if pin.Checkout != "" && (!r.descends(ctx, pin.Source, id.Source) || !r.descends(ctx, pin.Target, id.Target)) {
		return false, errors.New("branch history changed")
	}
	if id.Source == id.Target {
		return true, nil
	}
	return r.merged(ctx, id.Source, id.Target)
}

func objectID(id string) bool {
	_, err := hex.DecodeString(id)
	return err == nil && (len(id) == 40 || len(id) == 64)
}

func (r localRepo) descends(ctx context.Context, pin, tip string) bool {
	if !objectID(pin) {
		return false
	}
	if pin == tip {
		return true
	}
	ok, err := r.merged(ctx, pin, tip)
	return err == nil && ok
}

func (r localRepo) merged(ctx context.Context, source, target string) (bool, error) {
	_, err := r.git(ctx, "merge-base", "--is-ancestor", source, target)
	if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
		return false, nil
	}
	return err == nil, err
}
