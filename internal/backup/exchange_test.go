package backup_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/backup"
	"github.com/craigh33/cairn/pkg/models"
)

func TestDescriptions(t *testing.T) {
	t.Parallel()
	const manifest = `{"version":1,"entries":[{
		"id":"checks","kind":"rule","scope":{"project":"cedar","directory":"backend"},
		"source":{"tool":"claude","format":"markdown"},"path":"projects/cedar/rules/checks.md",
		"revision":1,"updated":"2026-12-12T00:00:00Z","activation":"**/*.go"
	}]}`
	inv := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(manifest)}}}
	got := inv.Descriptions()["entry/checks"]
	for _, want := range []string{"claude", "markdown", "cedar", `directory "backend"`, `activation "**/*.go"`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %q", want, got)
		}
	}
}

func TestExchange(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	b := remote(t, true)
	x, err := backup.OpenExchange(ctx, b, false)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	inv := backup.Inventory{Files: []models.File{{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)}}}
	rev, err := x.Stage(ctx, inv)
	if err != nil {
		t.Fatal(err)
	}
	if err = x.Send(ctx, func() error { return errors.New("consent revoked") }); err == nil {
		t.Fatal("published after cancellation")
	}
	if err = x.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if err = x.Send(ctx, ctx.Err); err != nil {
		t.Fatal(err)
	}
	if got := git(t, b.Remote, "rev-parse", b.Branch); got != rev {
		t.Fatal("unexpected revision", got, rev)
	}
	if got := git(t, b.Remote, "show", b.Branch+":.tmux.conf"); got != "keep" {
		t.Fatal("unrelated dotfile lost", got)
	}
	if err = x.Send(ctx, ctx.Err); err == nil {
		t.Fatal("reused a moved remote tip")
	}
	tree := git(t, b.Remote, "rev-parse", rev+"^{tree}")
	child := git(t, b.Remote, "commit-tree", tree, "-p", rev, "-m", "later edit")
	unrelated := git(t, b.Remote, "commit-tree", tree, "-m", "different history")
	git(t, b.Remote, "update-ref", "refs/heads/"+b.Branch, child, rev)
	advanced, err := backup.OpenExchange(ctx, b, true)
	if err != nil {
		t.Fatal(err)
	}
	defer advanced.Close()
	if !advanced.Includes(ctx, rev) || advanced.Includes(ctx, unrelated) {
		t.Fatal("incorrect publication ancestry")
	}
	git(t, b.Remote, "update-ref", "-d", "refs/heads/"+b.Branch, child)
	if _, err = backup.OpenExchange(ctx, b, true); err == nil {
		t.Fatal("recreated a missing branch")
	}
}

func TestOpenExchangePreferences(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	b := remote(t, true)
	const name = "projects/garden/preferences.toml"
	const data = "version=1\nproject='garden'\n[[rules]]\nsource='codex'\ntext='Check formatting'"
	files := backup.Inventory{Files: []models.File{
		{Path: "cairn.json", Data: []byte(`{"version":1,"entries":[]}`)},
		{Path: name, Data: []byte(data)},
	}}
	b.Review = true
	preview, err := backup.Preview(ctx, b, files)
	if err != nil || preview.Diff == nil || len(preview.Diff.Added) != 2 {
		t.Fatal(preview, err)
	}
	if _, err = backup.Publish(ctx, b, files, preview.Approval, false, nil); err != nil {
		t.Fatal(err)
	}
	x, err := backup.OpenExchange(ctx, b, true)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	if len(x.Remote.Files) != 1 || x.Remote.Files[0].Path != "cairn.json" {
		t.Fatal("received project preferences", x.Remote)
	}
	files.Files[1] = models.File{Path: "settings.toml", Data: []byte("version=1\n")}
	if _, err = x.Stage(ctx, files); err != nil {
		t.Fatal(err)
	}
	if err = x.Send(ctx, ctx.Err); err != nil {
		t.Fatal(err)
	}
	if got := git(t, b.Remote, "show", b.Branch+":"+b.Folder+"/"+name); got != data {
		t.Fatal("removed backed-up preference", got)
	}
	dir := filepath.Dir(b.Remote)
	git(t, dir, "fetch", b.Remote, b.Branch)
	git(t, dir, "read-tree", "FETCH_HEAD")
	git(t, dir, "rm", "--cached", ".tmux.conf")
	tree := git(t, dir, "write-tree")
	commit := git(t, dir, "commit-tree", tree, "-p", "FETCH_HEAD", "-m", "unrelated deletion")
	git(t, dir, "push", b.Remote, commit+":refs/heads/"+b.Branch)
	if _, err = backup.OpenExchange(ctx, b, true); err == nil || !strings.Contains(err.Error(), "unrelated files") {
		t.Fatal("expected rejection of unrelated changes", err)
	}
}

func TestIncludes(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX stand-in SSH client")
	}
	b := remote(t, true)
	next := git(t, b.Remote, "commit-tree", "main^{tree}", "-p", b.Base, "-m", "later edit")
	git(t, b.Remote, "branch", b.Branch, next)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("PATH", home+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FIXTURE_REMOTE", b.Remote)
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte(backupSSH), 0o700); err != nil {
		t.Fatal(err)
	}
	b.Remote = "git@example.invalid:fixture/dotfiles.git"
	config := filepath.Join(home, ".gitconfig")
	const fetchRewrite = "[url \"git@example.invalid:private/\"]\ninsteadOf = git@example.invalid:fixture/\n"
	x, err := backup.OpenExchange(t.Context(), b, false)
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	before, err := os.ReadFile(filepath.Join(home, "calls"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(config, []byte(fetchRewrite), 0o600); err != nil {
		t.Fatal(err)
	}
	included := x.Includes(t.Context(), x.Tips.Base)
	after, err := os.ReadFile(filepath.Join(home, "calls"))
	if err != nil || included || string(before) != string(after) {
		t.Fatal("checked interrupted sync against a rewritten address", err)
	}
}
