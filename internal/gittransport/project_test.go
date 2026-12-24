package gittransport_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/craigh33/cairn/internal/gittransport"
)

func TestRemotes(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	ctx := t.Context()
	git(t, dir, "remote", "add", "origin", "https://example.org/team/garden.git")
	base, err := gittransport.Remotes(ctx, dir)
	if err != nil || len(base.Remotes) != 1 || base.Ignored {
		t.Fatal(base, err)
	}
	for _, tc := range []struct {
		address        string
		match, ignored bool
	}{
		{"git@EXAMPLE.org:team/garden.git", true, false},
		{"ssh://git@example.org:22/team/garden", true, false},
		{"https://example.org:443/team/garden/", true, false},
		{"https://example.org/Team/garden", false, false},
		{"https://example.org/fork/garden.git", false, false},
		{"https://example.org/parent/team/garden", false, false},
		{"ssh://git@example.org:2222/team/garden.git", false, false},
		{"https://user:private@example.org/team/garden", false, true},
		{"https://example.org/team/garden?token=private", false, true},
		{"file:///home/example/team/garden", false, true},
		{"../team/garden", false, true},
	} {
		git(t, dir, "config", "remote.origin.url", tc.address)
		got, err := gittransport.Remotes(ctx, dir)
		if err != nil || got.Ignored != tc.ignored || slices.Equal(got.Remotes, base.Remotes) != tc.match {
			t.Error(tc.address, got, err)
		}
	}
}

func TestRemotesLocal(t *testing.T) {
	dir := checkout(t)
	file := filepath.Join(t.TempDir(), "extra")
	if err := os.WriteFile(
		file,
		[]byte("[remote \"mirror\"]\nurl = https://example.org/private/upstream.git\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "config", "include.path", file)
	t.Setenv("GIT_CONFIG_GLOBAL", file)
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "remote.origin.url")
	t.Setenv("GIT_CONFIG_VALUE_0", "https://example.org/other/fork")
	got, err := gittransport.Remotes(t.Context(), dir)
	if err != nil || len(got.Remotes) != 0 || got.Ignored {
		t.Fatal("read an unreviewed remote", got, err)
	}
}

func TestCheckout(t *testing.T) {
	t.Parallel()
	dir := checkout(t)
	ctx := t.Context()
	main, err := gittransport.Checkout(ctx, dir)
	if err != nil || main.Common == "" || main.GitDir != main.Common {
		t.Fatal(main, err)
	}
	linked := filepath.Join(t.TempDir(), "linked")
	git(t, dir, "worktree", "add", "--detach", linked)
	other, err := gittransport.Checkout(ctx, linked)
	if err != nil || other.Common != main.Common || other.GitDir == main.GitDir || other.Checkout == main.Checkout {
		t.Fatal(other, err)
	}
}
