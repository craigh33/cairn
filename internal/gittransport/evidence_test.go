package gittransport_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/pkg/models"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := gittransport.Run(t.Context(), dir, "file", nil, args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

func checkout(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires git")
	}
	dir := t.TempDir()
	git(t, dir, "init", "--template=", "-b", "main", ".")
	git(t, dir, "config", "user.name", "fixture")
	git(t, dir, "config", "user.email", "fixture@example.org")
	git(t, dir, "commit", "--allow-empty", "-m", "base")
	return dir
}

// Exercise the real Git commands without spending the one-second deadline on process startup.
func observe(
	t *testing.T,
	dir string,
	e models.Expiry,
	pin gittransport.Evidence,
) (gittransport.Evidence, bool, error) {
	t.Helper()
	var id gittransport.Evidence
	var confirmed bool
	var err error
	synctest.Test(t, func(t *testing.T) {
		id, confirmed, err = gittransport.Observe(t.Context(), dir, e, pin)
	})
	return id, confirmed, err
}

func TestObserveRelease(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	e := models.Expiry{Release: "v1"}
	git(t, dir, "branch", e.Release)
	git(t, dir, "tag", "v1/other")
	id, confirmed, err := observe(t, dir, e, gittransport.Evidence{})
	if err == nil || confirmed || id.Checkout == "" || id.Source != "" {
		t.Fatal("accepted a branch or prefix instead of an exact tag", id, err)
	}
	git(t, dir, "tag", "-d", "v1/other")
	git(t, dir, "symbolic-ref", "refs/tags/v1", "refs/heads/main")
	if _, confirmed, err = observe(t, dir, e, id); err == nil || confirmed {
		t.Fatal("accepted a symbolic tag alias")
	}
	git(t, dir, "symbolic-ref", "--delete", "refs/tags/v1")
	git(t, dir, "tag", "-a", e.Release, "-m", "release")
	got, confirmed, err := observe(t, dir, e, id)
	if err != nil || !confirmed || got.Source != git(t, dir, "rev-parse", "HEAD") {
		t.Fatal("annotated tag", got, err)
	}
	git(t, dir, "tag", "-a", "stable", "-m", "stable", "refs/tags/v1")
	if nested, ok, err := observe(
		t,
		dir,
		models.Expiry{Release: "stable"},
		id,
	); err != nil || !ok ||
		nested.Source != got.Source {
		t.Fatal("nested tag", nested, err)
	}
	git(t, dir, "tag", "-f", e.Release, "HEAD^{tree}")
	if _, confirmed, err = observe(t, dir, e, id); err == nil || confirmed {
		t.Fatal("accepted a tag pointing to a tree")
	}
	git(t, dir, "tag", "-f", e.Release, "HEAD")
	if _, confirmed, err = observe(t, dir, e, id); err != nil || !confirmed {
		t.Fatal("lightweight tag", err)
	}
}

func TestObserveMerge(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	e := models.Expiry{Branch: "feature/change", Target: "main"}
	git(t, dir, "checkout", "-b", e.Branch)
	git(t, dir, "commit", "--allow-empty", "-m", "change")
	git(t, dir, "checkout", e.Target)
	id, confirmed, err := observe(t, dir, e, gittransport.Evidence{})
	if err != nil || confirmed || id.Source == "" || id.Target == "" {
		t.Fatal("unmerged", id, err)
	}
	git(t, dir, "branch", "-D", e.Branch)
	if _, confirmed, err = observe(t, dir, e, id); err == nil || confirmed {
		t.Fatal("deleting an unmerged branch is insufficient")
	}
	git(t, dir, "branch", e.Branch, id.Target)
	if _, confirmed, err = observe(t, dir, e, id); err == nil || confirmed {
		t.Fatal("accepted a rewritten source")
	}
	git(t, dir, "branch", "-f", e.Branch, id.Source)
	git(t, dir, "merge", "--ff-only", e.Branch)
	if _, confirmed, err = observe(t, dir, e, id); err != nil || !confirmed {
		t.Fatal("fast-forward", err)
	}
}

func TestObserveHistory(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	e := models.Expiry{Branch: "feature", Target: "main"}
	git(t, dir, "checkout", "-b", e.Branch)
	git(t, dir, "commit", "--allow-empty", "-m", "change")
	git(t, dir, "checkout", e.Target)
	git(t, dir, "commit", "--allow-empty", "-m", "other")
	id, confirmed, err := observe(t, dir, e, gittransport.Evidence{})
	if err != nil || confirmed {
		t.Fatal("unmerged", err)
	}
	git(t, dir, "replace", "--graft", id.Target, id.Source)
	if _, confirmed, err = observe(t, dir, e, id); err != nil || confirmed {
		t.Fatal("trusted a replacement commit", err)
	}
	grafts := filepath.Join(dir, ".git", "info", "grafts")
	if err = os.MkdirAll(filepath.Dir(grafts), 0o700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(grafts, []byte(id.Target+" "+id.Source+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, confirmed, err = observe(t, dir, e, id); err != nil || confirmed {
		t.Fatal("trusted a grafted parent", err)
	}
	if err = os.Remove(grafts); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "merge", "--no-ff", "-m", "merge", e.Branch)
	if _, confirmed, err = observe(t, dir, e, id); err != nil || !confirmed {
		t.Fatal("merge", err)
	}
	git(t, dir, "checkout", "--detach")
	git(t, dir, "branch", "-f", e.Target, id.Source)
	if _, confirmed, err = observe(t, dir, e, id); err == nil || confirmed {
		t.Fatal("accepted a rewritten target")
	}
}

func TestObserveCheckout(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	e := models.Expiry{Release: "release"}
	git(t, dir, "tag", e.Release)
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, dir, "worktree", "add", "--detach", linked)
	id, confirmed, err := observe(t, linked, e, gittransport.Evidence{})
	if err != nil || !confirmed || id.GitDir == id.Common {
		t.Fatal("linked worktree", id, err)
	}
	if got, confirmed, err := observe(
		t,
		dir,
		e,
		id,
	); err == nil || confirmed ||
		got != (gittransport.Evidence{}) {
		t.Fatal("accepted another checkout with the same common directory")
	}
	if err = os.Rename(linked, linked+"-old"); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "clone", "--local", dir, linked)
	if got, confirmed, err := observe(
		t,
		linked,
		e,
		id,
	); err == nil || confirmed ||
		got != (gittransport.Evidence{}) {
		t.Fatal("accepted a replacement clone")
	}
}

func TestObserveLocal(t *testing.T) {
	dir := checkout(t)
	e := models.Expiry{Release: "release"}
	git(t, dir, "tag", e.Release)
	other := checkout(t)
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_NO_LAZY_FETCH", "0")
	t.Setenv("GIT_ALLOW_PROTOCOL", "file")
	id, confirmed, err := observe(t, dir, e, gittransport.Evidence{})
	if err != nil || !confirmed {
		t.Fatal("inherited checkout", err)
	}
	remote := filepath.Join(t.TempDir(), "remote")
	git(t, dir, "clone", "--bare", "--no-hardlinks", dir, remote)
	git(t, dir, "config", "remote.origin.url", remote)
	git(t, dir, "config", "remote.origin.promisor", "true")
	git(t, dir, "config", "remote.origin.partialclonefilter", "blob:none")
	object := filepath.Join(dir, ".git", "objects", id.Source[:2], id.Source[2:])
	if err = os.Rename(object, object+".missing"); err != nil {
		t.Fatal(err)
	}
	if _, confirmed, err = observe(t, dir, e, id); err == nil || confirmed {
		t.Fatal("fetched a missing commit")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if got, confirmed, err := gittransport.Observe(
		cancelled,
		dir,
		e,
		id,
	); err == nil || confirmed ||
		got != (gittransport.Evidence{}) {
		t.Fatal("ignored cancellation")
	}
}
