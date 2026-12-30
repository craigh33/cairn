package cli_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
)

const topicFixture = ".claude/projects/-example-hill/memory/plan.md"

func pendingMemory(t *testing.T, flags ...string) cli.MemoryConflict {
	t.Helper()
	raw := runProject(t, 0, append([]string{"conflicts", "--json"}, flags...)...)
	var list []cli.MemoryConflict
	if json.Unmarshal([]byte(raw), &list) != nil || len(list) != 1 || strings.Contains(raw, "SYNTHETIC_PRIVATE") ||
		strings.Contains(raw, os.Getenv("HOME")) {
		t.Fatal("expected one redacted summary")
	}
	return list[0]
}

func approvalArgs(t *testing.T, args ...string) []string {
	t.Helper()
	all := append([]string{"conflicts"}, args...)
	out := runProject(t, 0, all...)
	_, code, ok := strings.Cut(out, "--approve ")
	if !ok {
		t.Fatal("missing approval code")
	}
	return append(all, "--approve", strings.TrimSpace(code))
}

func privateVersion(t *testing.T, id string) models.Memory {
	t.Helper()
	var n models.Memory
	if json.Unmarshal([]byte(runProject(t, 0, "memory", "show", "--json", id)), &n) != nil {
		t.Fatal("missing memory")
	}
	return n
}

func TestMemoryDecision(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			if driver == "postgres" && os.Getenv("CAIRN_TEST_POSTGRES") == "" {
				t.Skip("requires disposable PostgreSQL")
			}
			home := privateHome(t)
			t.Chdir(home)
			root := filepath.Join(home, ".cairn")
			send := machine(t)
			id := strings.Fields(send(0, "add", "initial"))[0]
			send(0, "push", "--root", root, id)
			path := noteFile(t, home, "review.md", "reviewed base")
			var other string
			for range 2 {
				other = os.Getenv("CAIRN_DATABASE")
				if driver == "postgres" {
					modulePostgres(t)
				} else {
					t.Setenv("CAIRN_DATABASE", filepath.Join(t.TempDir(), "store.sqlite"))
				}
				execute(t, testStore, 0, "sync")
				note := save(t, "--file", path, "--from", "codex").IDs[0]
				execute(t, testStore, 0, "memory", "delete", "--revision", "1", note)
			}
			// Both stores have the same portable revision and reviewed deletion.
			portable := noteFile(t, root, "personal/notes/"+id+".md", "edited")
			write(t, home, "review.md", "restore")
			t.Run("portable", func(t *testing.T) {
				checkDecisionStore(t, other, cli.ReviewedInput{})
			})
			t.Run("reviewed", func(t *testing.T) {
				checkDecisionStore(t, other, cli.ReviewedInput{Path: path, Tool: "codex"})
			})
			checkFile(t, portable, "edited")
			checkFile(t, path, "restore")
		})
	}
}

func checkDecisionStore(t *testing.T, other string, file cli.ReviewedInput) {
	t.Helper()
	ctx := t.Context()
	list, err := cli.Conflicts(ctx, testStore, file)
	if err != nil || len(list) != 1 {
		t.Fatal("expected one conflict", err)
	}
	decision, err := list[0].Decide("incoming", "")
	if err != nil {
		t.Fatal(err)
	}
	replaced := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		cfg.Database = other
		return testStore(ctx, cfg)
	}
	swapped := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if cfg.ReadOnly {
			return testStore(ctx, cfg)
		}
		return replaced(ctx, cfg)
	}
	args := []string{"conflicts", list[0].Key, "--keep", "incoming"}
	if file.Path != "" {
		args = append(args, "--file", file.Path, "--from", file.Tool)
	}
	preview := execute(t, testStore, 0, args...)
	alternative := execute(t, replaced, 0, args...)
	details, code, found := strings.Cut(preview, "--approve ")
	second, _, _ := strings.Cut(alternative, "--approve ")
	if !found || details != second {
		t.Fatal("the stores must present identical versions")
	}
	execute(t, replaced, 1, append(args, "--approve", strings.TrimSpace(code))...)
	if err = decision.Apply(ctx, replaced); err == nil {
		t.Fatal("confirmed a decision from another store")
	}
	if err = decision.Apply(ctx, swapped); err == nil {
		t.Fatal("committed to a different store after reviewing")
	}
	if preview != execute(t, testStore, 0, args...) || alternative != execute(t, replaced, 0, args...) {
		t.Fatal("failed confirmation changed the memory or its agreement")
	}
	if err = decision.Apply(ctx, testStore); err != nil {
		t.Fatal(err)
	}
	if err = decision.Apply(ctx, testStore); err == nil {
		t.Fatal("reused a completed decision")
	}
	remaining, err := cli.Conflicts(ctx, testStore, file)
	if err != nil || len(remaining) != 0 || alternative != execute(t, replaced, 0, args...) {
		t.Fatal("confirmation did not resolve just the reviewed store", err)
	}
}

func TestResolveNativeConflicts(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "SYNTHETIC_PRIVATE base")
	if r := runRefresh(t); r.New != 1 {
		t.Fatal(r)
	}
	if err := os.Rename(filepath.Join(home, topicFixture), filepath.Join(home, "offline")); err != nil {
		t.Fatal(err)
	}
	missing := pendingMemory(t)
	if !missing.Blocked {
		t.Fatal("missing file offered a deletion")
	}
	runProject(t, 1, "conflicts", missing.Key, "--keep", "incoming")
	id := missing.ID
	write(t, home, topicFixture, "SYNTHETIC_PRIVATE base")
	runProject(t, 0, "memory", "update", "--revision", "1", id, "my edit")
	if r := runRefresh(t); len(r.Conflicts) != 0 || r.Unchanged != 1 {
		t.Fatal("local edit prompted", r)
	}
	write(t, home, topicFixture, "source edit")
	if r := runRefresh(t); len(r.Conflicts) != 1 {
		t.Fatal(r)
	}
	m := pendingMemory(t)
	out := runProject(t, 0, "conflicts", m.Key)
	for _, part := range []string{"my edit", "source edit", "SYNTHETIC_PRIVATE base", "projects/hill-"} {
		if !strings.Contains(out, part) {
			t.Fatal("missing review context", part)
		}
	}
	runProject(t, 0, "conflicts", m.Key, "--keep", "defer")
	stale := approvalArgs(t, m.Key, "--keep", "incoming")
	write(t, home, topicFixture, "later edit")
	runProject(t, 1, stale...)
	args := approvalArgs(t, m.Key, "--keep", "mine")
	runProject(t, 0, args...)
	if r := runRefresh(t); len(r.Conflicts) != 0 || privateVersion(t, id).Content != "my edit" {
		t.Fatal(r)
	}
	write(t, home, topicFixture, "third edit")
	args = approvalArgs(t, m.Key, "--keep", "incoming")
	runProject(t, 0, "memory", "update", "--revision", "2", id, "intervening local edit")
	runProject(t, 1, args...)
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "incoming")...)
	if got := privateVersion(t, id); got.Content != "third edit" || got.Revision != 4 {
		t.Fatal("incorrect version")
	}
	write(t, home, topicFixture, "clean update")
	if r := runRefresh(t); r.Updated != 1 {
		t.Fatal(r)
	}
}

func TestDeleteRestore(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "first")
	runRefresh(t)
	if err := os.Remove(filepath.Join(home, topicFixture)); err != nil {
		t.Fatal(err)
	}
	m := pendingMemory(t)
	write(t, home, topicFixture, "first")
	runProject(t, 0, "memory", "delete", "--revision", "1", m.ID)
	if r := runRefresh(t); len(r.Conflicts) != 0 || r.New != 0 {
		t.Fatal(r)
	}
	write(t, home, topicFixture, "later")
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "mine")...)
	if r := runRefresh(t); r.New != 0 || len(r.Conflicts) != 0 {
		t.Fatal(r)
	}
	write(t, home, topicFixture, "restore this")
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "incoming")...)
	if n := privateVersion(t, m.ID); n.Revision != 2 || n.Content != "restore this" {
		t.Fatal("stale revision after restoration")
	}
}

func TestConflictAfterLibraryMove(t *testing.T) {
	home, _ := switchHome(t)
	root, moved := filepath.Join(home, ".cairn"), filepath.Join(home, "moved")
	send := machine(t)
	id := strings.Fields(send(0, "add", "first"))[0]
	send(0, "push", "--root", root, id)
	runRefresh(t)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "private")
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	send(0, "update", "--revision", "1", id, "second")
	send(0, "push", "--root", root, id)
	if err := os.Rename(root, moved); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_ROOT", moved)
	m := pendingMemory(t)
	if m.ID != id || m.Reason != "deleted locally" || m.Blocked {
		t.Fatal("expected a reviewable deletion", m)
	}
	if r := runRefresh(t); r.New != 0 || len(r.Conflicts) != 1 {
		t.Fatal("changed copy bypassed review", r)
	}
	runProject(t, 1, "memory", "show", id)
	stale := approvalArgs(t, m.Key, "--keep", "incoming")
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "mine")...)
	runProject(t, 1, stale...)
	if r := runRefresh(t); r.Unchanged != 1 || len(r.Conflicts) != 0 {
		t.Fatal("did not retain deletion", r)
	}
	// The copy acknowledged with Mine must stay deleted after another move.
	again := filepath.Join(home, "again")
	if err := os.Rename(moved, again); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CAIRN_ROOT", again)
	if r := runRefresh(t); r.Unchanged != 1 || len(r.Conflicts) != 0 {
		t.Fatal("forgot the reviewed version", r)
	}
	write(t, again, "personal/notes/"+id+".md", "third")
	m = pendingMemory(t)
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "incoming")...)
	if n := privateVersion(t, id); n.Content != "third" || n.Revision != 3 {
		t.Fatal("restore did not advance the deleted revision", n.Revision)
	}
}

func TestSourceHistory(t *testing.T) {
	home, _ := switchHome(t)
	path := noteFile(t, home, "decision.md", "Imported choice")
	id := save(t, "--file", path, "--from", "codex").IDs[0]
	root := filepath.Join(home, "export")
	runProject(t, 0, "config", "export", root, "--private", id, "--apply")
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Changed choice")
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	runProject(t, 1, "memory", "restore", root)
	runProject(t, 1, "memory", "pull", "--root", root, id)
	t.Setenv("CAIRN_ROOT", root)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	for range 2 {
		if r := runRefresh(t); r.New != 0 || len(r.Conflicts) != 1 || r.Conflicts[0] != id {
			t.Fatal("deleted import bypassed review", r)
		}
		runProject(t, 1, "memory", "show", id)
		if strings.Contains(startWithStore(t, "codex", switchStore), id) {
			t.Fatal("delivered a deleted import")
		}
	}
	m := pendingMemory(t)
	if m.ID != id || m.Reason != "deleted locally" || m.Blocked {
		t.Fatal(m)
	}
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "incoming")...)
	if r := runRefresh(t); r.New != 0 || len(r.Conflicts) != 0 {
		t.Fatal("lost deletion decision", r)
	}
	if n := privateVersion(t, id); n.Revision != 3 || n.Content != "Imported choice" {
		t.Fatal("incorrect restored revision")
	}
}

func TestReviewedMergeExpiry(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Original"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	const at = "2001-04-28T18:59:00Z"
	t.Run("expire elsewhere", func(t *testing.T) {
		t.Chdir(privateHome(t))
		t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
		runProject(t, 0, "sync", "--to", "local", "--apply")
		runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", at)...)
	})
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Local edit")
	m := pendingMemory(t)
	merged := noteFile(t, home, "merged.md", "Combined")
	preview := runProject(t, 0, "conflicts", m.Key, "--merge", merged)
	if strings.Count(preview, at) != 2 || !strings.Contains(preview, "Permanent") {
		t.Fatal("missing incoming or merged expiry", preview)
	}
	runProject(t, 0, approvalArgs(t, m.Key, "--merge", merged)...)
	for range 2 {
		runProject(t, 0, "sync")
		n := privateVersion(t, id)
		if n.Expiry == nil || n.Expiry.At != at || n.Content != "Combined" ||
			!strings.Contains(runProject(t, 0, "memory", "archive"), n.Content) {
			t.Fatal("merged note left the archive")
		}
		if startWithStore(t, "codex", switchStore) != "{}" || startWithStore(t, "codex", unavailable) != "{}" {
			t.Fatal("delivered expired text")
		}
	}
}

func TestReviewedMerge(t *testing.T) {
	for _, tool := range []string{"codex", "cursor", "kiro", "antigravity"} {
		t.Run(tool, func(t *testing.T) {
			home, _ := switchHome(t)
			path := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE initial")
			flags := []string{"--file", path, "--from", tool, "--project", "example"}
			n := save(t, flags...)
			id := n.IDs[0]
			runProject(t, 0, "memory", "update", "--revision", "1", id, "my decision")
			write(t, home, "review.md", "external decision")
			if r := runRefresh(t); len(r.Conflicts) > 0 {
				t.Fatal("read an unapproved path")
			}
			m := pendingMemory(t, flags...)
			if m.Reason != "both changed" || m.ID != id {
				t.Fatal("wrong source")
			}
			merged := noteFile(t, home, "merged.md", "combined")
			args := append([]string{m.Key, "--merge", merged}, flags...)
			stale := approvalArgs(t, args...)
			write(t, home, "merged.md", "revised")
			runProject(t, 1, stale...)
			runProject(t, 0, approvalArgs(t, args...)...)
			if privateVersion(t, id).Content != "revised" {
				t.Fatal("merge not saved")
			}
			if out := runProject(
				t,
				0,
				append([]string{"conflicts", "--json"}, flags...)...); strings.TrimSpace(
				out,
			) != "[]" {
				t.Fatal("acknowledgement lost")
			}
			raw, err := os.ReadFile(path)
			if err != nil || string(raw) != "external decision" {
				t.Fatal("wrote source file")
			}
		})
	}
}

func TestTwoMachineConflict(t *testing.T) {
	home, _ := switchHome(t)
	root := filepath.Join(home, ".cairn")
	a := machine(t)
	id := strings.Fields(a(0, "add", "first"))[0]
	a(0, "push", "--root", root, id)
	runRefresh(t)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "second machine edit")
	a(0, "update", "--revision", "1", id, "first machine edit")
	a(0, "push", "--root", root, id)
	m := pendingMemory(t)
	runProject(t, 0, approvalArgs(t, m.Key, "--keep", "incoming")...)
	if n := privateVersion(t, id); n.Content != "first machine edit" || n.Revision != 3 {
		t.Fatal("private clock went backwards")
	}
	if r := runRefresh(t); len(r.Conflicts) != 0 {
		t.Fatal(r)
	}
	a(0, "update", "--revision", "2", id, "later source revision")
	a(0, "push", "--root", root, id)
	if r := runRefresh(t); r.Updated != 1 || privateVersion(t, id).Content != "later source revision" {
		t.Fatal("source clock diverged", r)
	}
}

func TestReviewedFileRestoration(t *testing.T) {
	home, _ := switchHome(t)
	path := noteFile(t, home, "decision.md", "original")
	flags := []string{"--from", "codex", "--file", path}
	id := save(t, flags...).IDs[0]
	runProject(t, 0, "memory", "update", "--revision", "1", id, "private")
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	for _, args := range [][]string{{"import", "--private", "--dry-run"}, {"import", "--private"}} {
		execute(t, testStore, 1, append(args, flags...)...)
	}
	if r := runRefresh(t); r.New != 0 || len(r.Conflicts) != 0 {
		t.Fatal("automatic restore", r)
	}
	m := pendingMemory(t, flags...)
	if m.ID != id || m.Reason != "deleted locally" || m.Blocked {
		t.Fatal("could not restore original file")
	}
	args := append([]string{m.Key, "--keep", "incoming"}, flags...)
	stale := approvalArgs(t, args...)
	write(t, home, "decision.md", "revised")
	runProject(t, 1, stale...)
	runProject(t, 0, approvalArgs(t, args...)...)
	if got := privateVersion(t, id); got.Content != "revised" || got.Revision != 3 {
		t.Fatal("wrong restored revision")
	}
	if result := save(t, flags...); result.Unchanged != 1 {
		t.Fatal(result)
	}
}

func TestReviewedFileSameName(t *testing.T) {
	home, _ := switchHome(t)
	first := noteFile(t, home, "first/decision.md", "original")
	second := noteFile(t, home, "second/decision.md", "different")
	flags := []string{"--from", "codex", "--file", second}
	id := save(t, "--from", "codex", "--file", first).IDs[0]
	runProject(t, 1, append([]string{"conflicts", "--json"}, flags...)...)
	execute(t, testStore, 1, append([]string{"import", "--private"}, flags...)...)
	if n := privateVersion(t, id); n.Content != "original" {
		t.Fatal("changed original")
	}
	runProject(t, 0, "memory", "delete", "--revision", "1", id)
	execute(t, testStore, 1, append([]string{"import", "--private"}, flags...)...)
	runProject(t, 1, append([]string{"conflicts", "--json"}, flags...)...)
}

func TestReviewedFileRestoreBlockedByAnotherProvider(t *testing.T) {
	home, _ := switchHome(t)
	path := noteFile(t, home, "decision.md", "original")
	flags := []string{"--from", "codex", "--file", path}
	id := save(t, flags...).IDs[0]
	runProject(t, 0, "memory", "delete", "--revision", "1", id)
	other := save(t, "--from", "kiro", "--file", path).IDs[0]
	m := pendingMemory(t, flags...)
	if !m.Blocked || m.ID != id {
		t.Fatal("duplicate path offered for restoration")
	}
	runProject(t, 1, append([]string{"conflicts", m.Key, "--keep", "incoming"}, flags...)...)
	if n := privateVersion(t, other); n.Source.Tool != "kiro" || n.Content != "original" {
		t.Fatal("other provider note changed")
	}
}

func TestResolveNativeExpiry(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "Original")
	runProject(t, 0, "sync", "--to", "codex", "--claude-topics", "--apply")
	prefs := checkSyncProviders(t, "codex")
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	notes, err := db.ListAll(t.Context())
	if err != nil || len(notes) != 1 {
		t.Fatal("expected one topic", err)
	}
	id := notes[0].ID
	approvedSource(t, "memory", "expiry", id, "--at", "2100-01-01T00:00:00Z")
	before := privateVersion(t, id)
	for _, choice := range []string{"mine", "incoming"} {
		write(t, home, topicFixture, "Topic edit "+choice)
		runRefresh(t)
		m := pendingMemory(t)
		if m.Blocked {
			t.Fatal(m.Reason)
		}
		runProject(t, 0, approvalArgs(t, m.Key, "--keep", choice)...)
		for range 2 {
			if r := runRefresh(t); len(r.Conflicts) != 0 {
				t.Fatal("review did not settle")
			}
		}
		after := privateVersion(t, id)
		want := "Topic edit incoming"
		if choice == "mine" {
			want = before.Content
		}
		if after.Content != want || after.Expiry == nil || *after.Expiry != *before.Expiry ||
			after.Scope != before.Scope ||
			!strings.Contains(startWithStore(t, "codex", switchStore), want) {
			t.Fatal("lost the reviewed topic or expiry")
		}
	}
}
