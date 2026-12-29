package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

func machine(t *testing.T) func(int, ...string) string {
	t.Helper()
	dir := t.TempDir()
	open := func(ctx context.Context, _ config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, filepath.Join(dir, "notes.sqlite"))
	}
	return func(expected int, args ...string) string {
		t.Helper()
		var out, diagnostics bytes.Buffer
		if got := cli.Execute(
			t.Context(),
			append([]string{"memory"}, args...),
			"dev",
			&out,
			&diagnostics,
			open,
		); got != expected {
			t.Fatalf("%s exit %d: %s", args[0], got, diagnostics.String())
		}
		return out.String()
	}
}

func TestNoteExchange(t *testing.T) {
	t.Parallel()
	a, b := machine(t), machine(t)
	root := t.TempDir()
	id := strings.Fields(a(0, "add", "--project", "demo", "first"))[0]
	a(0, "add", "private note")
	a(0, "push", "--root", root, "--dry-run", id)
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal("dry run persisted a note")
	}
	a(0, "push", "--root", root, id)
	if a(0, "push", "--root", root, id) != "" {
		t.Fatal("unexpected repeat")
	}
	b(0, "pull", "--root", root, id)
	b(0, "pull", "--root", root, id)
	if b(0, "list") != "" {
		t.Fatal("leaked personal note")
	}
	b(0, "update", "--revision", "1", id, "second")
	b(0, "update", "--revision", "2", id, "third")
	b(0, "push", "--root", root, id)
	a(0, "pull", "--root", root, id)
	if !strings.Contains(a(0, "show", id), "r3  third") {
		t.Fatal("missing remote update")
	}
	a(0, "update", "--revision", "3", id, "local")
	b(0, "update", "--revision", "3", id, "other")
	b(0, "push", "--root", root, id)
	a(1, "push", "--root", root, id)
	a(1, "pull", "--root", root, id)
	if !strings.Contains(a(0, "show", id), "local") {
		t.Fatal("lost local edit")
	}
	if !strings.Contains(b(0, "show", id), "other") {
		t.Fatal("lost other edit")
	}
}

func TestPullAfterConflict(t *testing.T) {
	home, _ := switchHome(t)
	root := filepath.Join(home, ".cairn")
	send := machine(t)
	id := strings.Fields(send(0, "add", "first"))[0]
	send(0, "push", "--root", root, id)
	runProject(t, 0, "memory", "pull", id)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "private edit")
	runProject(t, 1, "memory", "pull", id)
	send(0, "update", "--revision", "1", id, "remote edit")
	send(0, "push", "--root", root, id)
	m := pendingMemory(t)
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "incoming")...)
	runProject(t, 0, "memory", "pull", id)
	if n := privateVersion(t, id); n.Revision != 3 || n.Content != "remote edit" {
		t.Fatal("repeat pull changed the resolved revision")
	}
	send(0, "update", "--revision", "2", id, "next change")
	send(0, "push", "--root", root, id)
	runProject(t, 0, "memory", "pull", id)
	if n := privateVersion(t, id); n.Revision != 4 || n.Content != "next change" {
		t.Fatal("pull compared source revision against the private clock")
	}
	runProject(t, 0, "memory", "delete", "--revision", "4", id)
	runProject(t, 1, "memory", "pull", id)
	runProject(t, 1, "memory", "show", id)
}

func TestMixedCheckout(t *testing.T) {
	t.Parallel()
	root, repo := t.TempDir(), t.TempDir()
	write(t, repo, "CLAUDE.md", "Instruction")
	write(t, repo, "review.md", "Reviewed text")
	guide := importOne(t, repo, root, "claude", "")
	file := filepath.Join(repo, "review.md")
	args := []string{"--root", root, "--file", file, "--project", "demo", "--from", "codex"}
	id := scan(t, args)[0].ID
	transfer(t, 0, append(append([]string{"import"}, args...), id)...)
	a := machine(t)
	a(1, "pull", "--root", root, guide)
	a(0, "pull", "--root", root, id)
	if !strings.Contains(a(0, "show", "--json", id), `"tool":"codex"`) {
		t.Fatal("lost origin")
	}
	a(0, "update", "--revision", "1", id, "updated")
	write(t, root, "projects/demo/notes/review.md", "unrelated local edit")
	a(1, "push", "--root", root, id)
	if !strings.Contains(transfer(t, 0, "inventory", "--root", root), guide) {
		t.Fatal("lost guidance")
	}
	secret := strings.Fields(a(0, "add", "password=synthetic-private-value"))[0]
	if a(1, "push", "--root", root, "--dry-run", secret) != "" {
		t.Fatal("leaked note")
	}
}

func TestPullRollback(t *testing.T) {
	t.Parallel()
	ctx, root := t.Context(), t.TempDir()
	send := machine(t)
	id := strings.Fields(send(0, "add", "initial"))[0]
	send(0, "push", "--root", root, id)
	file := filepath.Join(t.TempDir(), "receiver.sqlite")
	open := func(ctx context.Context, _ config.Config) (*repository.Notes, error) {
		return sqlite.Open(ctx, file)
	}
	db, err := open(ctx, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.DB.Close() })
	pull := func(want int) {
		t.Helper()
		var out, diag bytes.Buffer
		args := []string{"memory", "pull", "--root", root, id}
		if got := cli.Execute(ctx, args, "dev", &out, &diag, open); got != want {
			t.Fatalf("pull exit %d, want %d: %s", got, want, diag.String())
		}
	}
	write(t, root, "personal/notes/"+id+".md", "password=synthetic-private-value")
	pull(1)
	if notes, e := db.ListAll(ctx); e != nil || len(notes) != 0 {
		t.Fatal("sensitive note reached the private store", e)
	}
	write(t, root, "personal/notes/"+id+".md", "initial")
	pull(0)
	send(0, "update", "--revision", "1", id, "next")
	send(0, "push", "--root", root, id)
	// Fail the final write after the history and private note have been staged.
	if _, err = db.DB.ExecContext(ctx, `CREATE TRIGGER stop_transfer BEFORE UPDATE ON cairn_note_baselines
 BEGIN SELECT RAISE(ABORT, 'interrupted'); END`); err != nil {
		t.Fatal(err)
	}
	pull(1)
	checkPull(t, db, root, id, "initial", 1)
	if _, err = db.DB.ExecContext(ctx, "DROP TRIGGER stop_transfer"); err != nil {
		t.Fatal(err)
	}
	pull(0)
	pull(0)
	checkPull(t, db, root, id, "next", 2)
}

func checkPull(t *testing.T, db *repository.Notes, root, id, body string, revision int64) {
	t.Helper()
	ctx := t.Context()
	note, err := db.Get(ctx, id)
	if err != nil || note.Revision != revision || note.Content != body {
		t.Fatal("private note out of step with agreement", err)
	}
	histories, err := db.SourceHistories(ctx, repository.PortableSource, id)
	if err != nil || len(histories) != 1 || histories[0].Version != revision ||
		histories[0].Agreement.Base.Content != body {
		t.Fatal("incorrect transfer history", err)
	}
	hash, err := db.Baseline(ctx, root, id)
	if err != nil || hash == "" || hash != histories[0].Agreement.Accepted {
		t.Fatal("transfer fingerprint does not match history", err)
	}
}

func TestEquivalentPortableRevision(t *testing.T) {
	for _, action := range []string{"pull", "sync"} {
		t.Run(action, func(t *testing.T) {
			home, _ := switchHome(t)
			root := filepath.Join(home, ".cairn")
			send := machine(t)
			id := strings.Fields(send(0, "add", "original"))[0]
			send(0, "push", "--root", root, id)
			runProject(t, 0, "memory", "pull", id)
			// While the receiver is offline the sender edits and reverts.
			send(0, "update", "--revision", "1", id, "temporary")
			send(0, "update", "--revision", "2", id, "original")
			send(0, "push", "--root", root, id)
			if action == "sync" {
				runRefresh(t)
			} else {
				runProject(t, 0, "memory", "pull", id)
			}
			if n := privateVersion(t, id); n.Revision != 3 || n.Content != "original" {
				t.Fatalf("newer identical checkout left private revision at %d", n.Revision)
			}
			if r := runRefresh(t); r.Unchanged != 1 || r.Updated != 0 {
				t.Fatal("identical repeat changed the private note", r)
			}
			runProject(t, 0, "memory", "update", "--revision", "3", id, "legitimate edit")
			runProject(t, 0, "memory", "push", id)
			send(0, "pull", "--root", root, id)
			if !strings.Contains(send(0, "show", id), "r4  legitimate edit") {
				t.Fatal("receiver could not share the next edit")
			}
		})
	}
}

func TestNoteExchangePaths(t *testing.T) {
	other := privateHome(t)
	file := noteFile(t, other, "choice.md", "Incoming choice")
	incoming := save(t, "--from", "claude", "--file", file).IDs[0]
	independent := save(t, "--from", "codex", "--file", noteFile(t, other, "work.md", "Project")).IDs[0]
	runProject(t, 0, "sync", "--to", "local", "--apply")

	home := privateHome(t)
	local := save(t, "--from", "codex", "--file", noteFile(t, home, "Choice.md", "Local choice")).IDs[0]
	t.Setenv("CAIRN_ROOT", filepath.Join(other, ".cairn"))
	runProject(t, 1, "memory", "pull", incoming)
	runProject(t, 1, "memory", "push", local)
	if r := runRefresh(t); r.New != 1 || len(r.Conflicts) != 1 || r.Conflicts[0] != incoming {
		t.Fatal(r)
	}
	if c := pendingMemory(t); !c.Blocked || c.ID != incoming {
		t.Fatal("expected a blocked path conflict")
	}
	runProject(t, 1, "memory", "show", incoming)
	runProject(t, 0, "memory", "pull", independent)
	if privateVersion(t, local).Content != "Local choice" || privateVersion(t, independent).Content != "Project" {
		t.Fatal("changed a private note or lost an independent transfer")
	}
	runProject(t, 0, "memory", "backup", filepath.Join(home, "backup"))
}
