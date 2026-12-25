package backup_test

import (
	"errors"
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
