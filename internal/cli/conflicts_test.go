package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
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
