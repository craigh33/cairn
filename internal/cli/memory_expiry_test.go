package cli_test

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func TestExpiryPlan(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary workaround"))[0]
	runProject(t, 0, "memory", "add", "Other decision")
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	runProject(t, 0, "skill", "enable", "codex", "--apply")
	const at = "2100-02-17T09:15:00+05:30"
	args := []string{"memory", "expiry", id, "--at", at}
	preview := runProject(t, 0, args...)
	if !strings.Contains(preview, at) || !strings.Contains(preview, "codex, claude") ||
		!strings.Contains(preview, "restored copy") {
		t.Fatal("incomplete preview", preview)
	}
	if strings.Contains(preview, home) || strings.Contains(preview, "Temporary workaround") ||
		privateVersion(t, id).Expiry != nil {
		t.Fatal("preview disclosed or changed the note")
	}
	stale := reviewedSource(t, args...)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 1, stale...)
	runProject(t, 0, reviewedSource(t, args...)...)
	before := privateVersion(t, id)
	if before.Revision != 2 || before.Expiry == nil || before.Expiry.At != at {
		t.Fatal("missing expiry", before)
	}
	synctest.Test(t, func(t *testing.T) {
		end := time.Date(2100, time.February, 17, 3, 45, 0, 0, time.UTC)
		time.Sleep(time.Until(end) - time.Nanosecond)
		if !strings.Contains(startWithStore(t, "codex", unavailable), before.Content) {
			t.Fatal("expired before the exact instant")
		}
		time.Sleep(time.Nanosecond)
		got := startWithStore(t, "codex", unavailable)
		if strings.Contains(got, before.Content) || !strings.Contains(got, "Other decision") {
			t.Fatal("incorrect offline context at expiry", got)
		}
	})
	for _, got := range []string{runProject(t, 0, "memory", "list"), runProject(t, 0, "memory", "search", "Temporary"),
		runProject(t, 0, "skill", "recall", "codex", "Temporary"), startWithStore(t, "codex", switchStore), startWithStore(t, "codex", unavailable)} {
		if strings.Contains(got, before.Content) {
			t.Fatal("clock rollback returned an expired note", got)
		}
	}
	runProject(t, 0, "memory", "update", "--revision", "2", id, "Edited workaround")
	if !strings.Contains(runProject(t, 0, "memory", "archive"), "Edited workaround") {
		t.Fatal("an edit left the archive")
	}
	backup := filepath.Join(home, "archive")
	runProject(t, 0, "memory", "backup", backup)
	checkFile(t, filepath.Join(backup, before.Path), "Edited workaround")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2110-01-01T00:00:00Z")...)
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Edited workaround") ||
		startWithStore(t, "claude", unavailable) != "{}" {
		t.Fatal("extension ignored current recipients")
	}
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--reactivate")...)
	if n := privateVersion(t, id); n.Expiry != nil || n.Revision != 5 {
		t.Fatal("reactivation did not create a permanent revision")
	}
}

func TestExpiryPlanCommandRecall(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Maple"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, "skill", "enable", "codex", "--apply")
	past := runProject(t, 0, "memory", "expiry", id, "--at", "2020-01-01T00:00:00Z")
	if strings.Contains(past, "codex") || !strings.Contains(past, "Archive immediately") {
		t.Fatal(past)
	}
	future := runProject(t, 0, "memory", "expiry", id, "--at", "2100-01-01T00:00:00Z")
	if !strings.Contains(future, "Startup delivery · codex") ||
		!strings.Contains(future, "Explicit command recall · codex") {
		t.Fatal(future)
	}
	approvedSource(t, "memory", "expiry", id, "--at", "2020-01-01T00:00:00Z")
	write(t, home, ".codex/hooks.json", "{}")
	reactivate := []string{"memory", "expiry", id, "--reactivate"}
	if got := runProject(t, 0, reactivate...); !strings.Contains(got, "Explicit command recall · codex") {
		t.Fatal(got)
	}
	var p struct {
		Recipients []string `json:"eligible"`
		Commands   []string `json:"command_recipients"`
	}
	raw := runProject(t, 0, append(reactivate, "--json")...)
	if json.Unmarshal([]byte(raw), &p) != nil || len(p.Recipients) != 0 || strings.Join(p.Commands, ",") != "codex" {
		t.Fatal(raw)
	}
	runProject(t, 0, "filters", "codex", "--pause", "--apply")
	if got := runProject(t, 0, reactivate...); strings.Contains(got, "codex") {
		t.Fatal(got)
	}
}

func TestExpiryCommand(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary guidance"))[0]
	args := []string{"memory", "expiry", id, "--at", "2020-01-01T00:00:00Z"}
	runProject(t, 0, reviewedSource(t, args...)...)
	reader, output := io.Pipe()
	if err := reader.Close(); err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	for _, command := range [][]string{
		{"memory", "expiry", id, "--reactivate"},
		{"memory", "expiry", id, "--reactivate", "--json"},
		{"memory", "archive"},
		{"memory", "archive", "--json"},
	} {
		cmd := cli.Command("test", output, io.Discard, switchStore, nil)
		cmd.SetArgs(command)
		if code := cli.ExitCode(cmd.ExecuteContext(t.Context()), io.Discard); code != 1 {
			t.Errorf("%v returned %d on write failure", command, code)
		}
	}
}

func TestExpiryPlanRestore(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		id := strings.Fields(execute(t, testStore, 0, "memory", "add", "Old workaround"))[0]
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "New workaround")
		approvedSource(t, "memory", "expiry", id, "--at", "2020-01-01T00:00:00Z")
		restore := []string{"memory", "history", id, "--restore", "1"}
		if preview := execute(
			t,
			testStore,
			0,
			restore...); !strings.Contains(preview, "stays in Archive") ||
			strings.Contains(preview, "after sync · codex") {
			t.Fatal(preview)
		}
		approvedSource(t, restore...)
		if got := execute(t, testStore, 0, "memory", "archive"); !strings.Contains(got, "Old workaround") {
			t.Fatal(got)
		}
		if before := startWithStore(t, "codex", unavailable); before != "{}" {
			t.Fatal(before)
		}
		if got := execute(t, testStore, 0, "agent", "context", "codex", "--json"); strings.Contains(got, id) {
			t.Fatal(got)
		}
		reactivate := []string{"memory", "expiry", id, "--reactivate"}
		stale := reviewedSource(t, reactivate...)
		t.Run("retire", func(t *testing.T) {
			privateHome(t)
			t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
			execute(t, testStore, 0, "memory", "pull", id)
			approvedSource(t, "memory", "retire", id)
		})
		execute(t, testStore, 1, stale...)
		execute(t, testStore, 1, reactivate...)
		execute(t, testStore, 0, "sync")
		execute(t, testStore, 1, reactivate...)
	})
}

func TestPrepareExpiry(t *testing.T) {
	path := os.Getenv("PATH")
	home, repo := switchHome(t)
	t.Setenv("PATH", path)
	write(t, repo, ".git/HEAD", "ref: refs/heads/main\n")
	sourceGit(t, repo, "init", "--template=")
	sourceGit(t, repo, "commit", "-q", "--allow-empty", "-m", "start")
	sourceGit(t, repo, "branch", "v1")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Temporary paths"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	p, err := cli.PrepareExpiry(t.Context(), prefs, switchStore, id, 1, models.Expiry{Release: "v1"})
	if err != nil || !p.Status.Unresolved || p.Status.Expired {
		t.Fatal("a same-name branch was treated as a tag", p.Status, err)
	}
	if err = p.Apply(t.Context(), switchStore); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Temporary paths") {
		t.Fatal("a missing release expired a note")
	}
	sourceGit(t, repo, "tag", "-a", "v1", "-m", "release")
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("offline delivery ignored a local release")
	}
	sourceGit(t, repo, "tag", "-d", "v1")
	if strings.Contains(runProject(t, 0, "agent", "search", "Temporary"), "Temporary paths") {
		t.Fatal("lost evidence revived an archived note")
	}
	var archive []models.Entry
	if err = json.Unmarshal(
		[]byte(runProject(t, 0, "memory", "archive", "--json")),
		&archive,
	); err != nil || len(archive) != 1 ||
		archive[0].ID != id {
		t.Fatal("archive did not retain the note")
	}
	raw, err := os.ReadFile(filepath.Join(home, ".cairn", "cairn.json"))
	if err != nil || strings.Contains(string(raw), home) || strings.Contains(string(raw), "checkout") {
		t.Fatal("copied a private checkout binding into the library", err)
	}
	fresh := privateHome(t)
	t.Chdir(fresh)
	if err = os.CopyFS(filepath.Join(fresh, ".cairn"), os.DirFS(filepath.Join(home, ".cairn"))); err != nil {
		t.Fatal(err)
	}
	runRefresh(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	restored := checkSyncProviders(t, "codex")
	n := privateVersion(t, id)
	s := cli.MemoryExpiries(t.Context(), restored, []models.Memory{n})[id]
	if !s.Unresolved || !s.Withheld || s.Expired || startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("restored note inherited Git authority or became permanent", s)
	}
	project := filepath.Join(fresh, "garden")
	write(t, project, ".git/HEAD", "ref: refs/heads/main\n")
	sourceGit(t, project, "init", "--template=")
	sourceGit(t, project, "commit", "-q", "--allow-empty", "-m", "second machine")
	t.Chdir(project)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
	args := []string{"memory", "expiry", id, "--release", "v1"}
	stale := reviewedSource(t, args...)
	sourceGit(t, project, "tag", "v1")
	runProject(t, 1, stale...)
	sourceGit(t, project, "tag", "-d", "v1")
	runProject(t, 0, reviewedSource(t, args...)...)
	after := privateVersion(t, id)
	if after.Revision != n.Revision || after.Expiry == nil || *after.Expiry != *n.Expiry {
		t.Fatal("reviewing a checkout changed the portable expiry")
	}
	checkFile(t, filepath.Join(fresh, ".cairn", "cairn.json"), string(raw))
	if !strings.Contains(startWithStore(t, "codex", unavailable), n.Content) {
		t.Fatal("reviewed checkout did not restore delivery")
	}
	sourceGit(t, project, "tag", "v1")
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("reviewed checkout did not expire the memory")
	}
	sourceGit(t, project, "tag", "-d", "v1")
	runProject(t, 1, args...)
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("review revived an expired generation")
	}
}

func TestExpiryPlanReplacement(t *testing.T) {
	path := os.Getenv("PATH")
	home, repo := switchHome(t)
	t.Setenv("PATH", path)
	write(t, repo, ".git/HEAD", "ref: refs/heads/main\n")
	sourceGit(t, repo, "init", "--template=")
	sourceGit(t, repo, "commit", "-q", "--allow-empty", "-m", "start")
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Temporary paths"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	args := []string{"memory", "expiry", id, "--release", "v1"}
	runProject(t, 0, reviewedSource(t, args...)...)
	before := privateVersion(t, id)
	stale := reviewedSource(t, args...)
	t.Chdir(home)
	if err := os.Rename(repo, repo+"-old"); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, home, "clone", "--local", repo+"-old", repo)
	t.Chdir(repo)
	runProject(t, 1, stale...)
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("replacement checkout inherited approval")
	}
	runProject(t, 0, reviewedSource(t, args...)...)
	if privateVersion(t, id).Revision != before.Revision ||
		!strings.Contains(startWithStore(t, "codex", unavailable), before.Content) {
		t.Fatal("could not rebind the replacement checkout")
	}
}

func TestExpiryPlanExtension(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary path"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2099-01-01T00:00:00Z")...)
	args := []string{"memory", "expiry", id, "--at", "2101-01-01T00:00:00Z"}
	stale := reviewedSource(t, args...)
	var incoming models.Memory
	t.Run("extend elsewhere", func(t *testing.T) {
		t.Chdir(privateHome(t))
		t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
		runProject(t, 0, "sync", "--to", "local", "--apply")
		runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2101-01-01T01:00:00+01:00")...)
		incoming = privateVersion(t, id)
	})
	runProject(t, 1, stale...)
	runProject(t, 0, "sync")
	if !pendingMemory(t).Blocked || startWithStore(t, "codex", switchStore) != "{}" {
		t.Fatal("extension bypassed local review")
	}
	runProject(t, 0, reviewedSource(t, args...)...)
	for range 2 {
		if r := runRefresh(t); len(r.Conflicts) != 0 {
			t.Fatal(r)
		}
		n := privateVersion(t, id)
		if n.Expiry == nil || *n.Expiry != *incoming.Expiry || n.Revision != incoming.Revision ||
			!n.Updated.Equal(
				incoming.Updated,
			) || !strings.Contains(startWithStore(t, "codex", unavailable), n.Content) {
			t.Fatal("approved extension failed to converge")
		}
	}
}

func TestExpiryPlanChangedDeadlineText(t *testing.T) {
	home, _ := switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary path"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "memory", "expiry", id, "--at", "2099-01-01T00:00:00Z")
	before := privateVersion(t, id)
	t.Run("publisher", func(t *testing.T) {
		t.Chdir(privateHome(t))
		t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
		runProject(t, 0, "sync", "--to", "local", "--apply")
		approvedSource(t, "memory", "expiry", id, "--at", "2101-01-01T01:00:00+01:00")
		runProject(t, 0, "memory", "update", "--revision", "3", id, "Changed path")
	})
	runRefresh(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	deadline := models.Expiry{At: "2101-01-01T00:00:00Z"}
	_, err = cli.PrepareExpiry(t.Context(), prefs, switchStore, id, 0, deadline)
	if err == nil || !strings.Contains(err.Error(), "publish the expiry separately") {
		t.Fatal("expected recovery instructions for changed text", err)
	}
	if !reflect.DeepEqual(before, privateVersion(t, id)) || !pendingMemory(t).Blocked {
		t.Fatal("the conflicting revision must stay blocked")
	}
}

func TestExpiryPlanEarlierDeadline(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Temporary path"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2099-01-01T00:00:00Z")...)
	if !strings.Contains(runProject(t, 0, "agent", "search", "Temporary"), "Temporary path") {
		t.Fatal("missing active project memory")
	}
	t.Run("second machine", func(t *testing.T) {
		next := privateHome(t)
		t.Chdir(next)
		t.Setenv("CAIRN_ROOT", filepath.Join(home, ".cairn"))
		runProject(t, 0, "sync")
		runProject(t, 0, "sync", "--to", "local", "--apply")
		runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2020-01-01T00:00:00Z")...)
	})
	if r := runRefresh(t); r.Updated != 1 || len(r.Conflicts) > 0 {
		t.Fatal(r)
	}
	if strings.Contains(runProject(t, 0, "agent", "search", "Temporary"), "Temporary path") ||
		!strings.Contains(runProject(t, 0, "memory", "archive"), "Temporary path") {
		t.Fatal("earlier portable expiry did not stop project recall")
	}
}

func TestExpiryPlanShared(t *testing.T) {
	path := os.Getenv("PATH")
	checkout := func(t *testing.T, root string) string {
		t.Helper()
		home, repo := switchHome(t)
		t.Setenv("CAIRN_ROOT", root)
		t.Setenv("PATH", path)
		write(t, repo, ".git/HEAD", "ref: refs/heads/main\n")
		sourceGit(t, repo, "init", "--template=")
		sourceGit(t, repo, "commit", "-q", "--allow-empty", "-m", "start")
		sourceGit(t, repo, "checkout", "-b", "topic")
		sourceGit(t, repo, "commit", "-q", "--allow-empty", "-m", "topic")
		sourceGit(t, repo, "branch", "other")
		runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
		return filepath.Join(home, ".cairn")
	}
	t.Run("changed text and generation", func(t *testing.T) {
		root := checkout(t, "")
		id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Temporary path"))[0]
		runProject(t, 0, "sync", "--to", "codex", "--apply")
		first := []string{"memory", "expiry", id, "--release", "v1"}
		approvedSource(t, first...)
		before := privateVersion(t, id)
		t.Run("publisher", func(t *testing.T) {
			checkout(t, root)
			runProject(t, 0, "sync", "--to", "local", "--apply")
			approvedSource(t, first...)
			approvedSource(t, "memory", "expiry", id, "--release", "v2")
			approvedSource(t, first...)
			runProject(t, 0, "memory", "update", "--revision", "4", id, "Changed path")
		})
		runRefresh(t)
		prefs, err := config.ReadSettings("")
		if err != nil {
			t.Fatal(err)
		}
		_, err = cli.PrepareExpiry(t.Context(), prefs, switchStore, id, 0, models.Expiry{Release: "v1"})
		if err == nil || !strings.Contains(err.Error(), "publish the expiry separately") {
			t.Fatal("expected recovery instructions for the blocked revision", err)
		}
		if !reflect.DeepEqual(before, privateVersion(t, id)) || startWithStore(t, "codex", switchStore) != "{}" {
			t.Fatal("changed or delivered a blocked revision")
		}
	})
	for _, tc := range []struct {
		name        string
		first, next []string
	}{
		{"retry", []string{"--release", "v1"}, []string{"--release", "v2"}},
		{"release", []string{"--release", "v1"}, []string{"--release", "v2"}},
		{"branch", []string{"--branch", "topic", "--target", "main"}, []string{"--branch", "other", "--target", "main"}},
		{"permanent", []string{"--at", "2098-01-01T00:00:00Z"}, []string{"--reactivate"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := checkout(t, "")
			id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Temporary path"))[0]
			runProject(t, 0, "sync", "--to", "codex", "--apply")
			first := append([]string{"memory", "expiry", id}, tc.first...)
			next := append([]string{"memory", "expiry", id}, tc.next...)
			approvedSource(t, first...)
			stale := reviewedSource(t, next...)
			var incoming models.Memory
			t.Run("publisher", func(t *testing.T) {
				checkout(t, root)
				runProject(t, 0, "sync", "--to", "local", "--apply")
				if tc.name != "permanent" {
					approvedSource(t, first...)
				}
				approvedSource(t, next...)
				incoming = privateVersion(t, id)
			})
			runProject(t, 1, stale...)
			runRefresh(t)
			if startWithStore(t, "codex", switchStore) != "{}" {
				t.Fatal("delivered before review")
			}
			if tc.name == "retry" {
				retryExpiredRevision(t, next, incoming)
				return
			}
			approvedSource(t, next...)
			checkSharedExpiry(t, incoming)
		})
	}
}

func checkSharedExpiry(t *testing.T, incoming models.Memory) {
	t.Helper()
	for range 2 {
		if r := runRefresh(t); len(r.Conflicts) != 0 {
			t.Fatal("conflict after approval")
		}
		n := privateVersion(t, incoming.ID)
		if !reflect.DeepEqual(n.Expiry, incoming.Expiry) || n.Revision != incoming.Revision ||
			!n.Updated.Equal(incoming.Updated) ||
			!strings.Contains(startWithStore(t, "codex", unavailable), n.Content) {
			t.Fatal("approved revision not delivered")
		}
	}
}

func retryExpiredRevision(t *testing.T, args []string, incoming models.Memory) {
	t.Helper()
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	sourceGit(t, prefs.Machine.Repository, "tag", "v2")
	if _, err = db.DB.ExecContext(t.Context(), `CREATE TRIGGER stop_expiry BEFORE UPDATE ON cairn_notes
 BEGIN SELECT RAISE(ABORT, 'interrupted'); END`); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, reviewedSource(t, args...)...)
	if _, err = db.DB.ExecContext(t.Context(), "DROP TRIGGER stop_expiry"); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, prefs.Machine.Repository, "tag", "-d", "v2")
	if got := runProject(t, 0, args...); !strings.Contains(got, "Expired") {
		t.Fatal("retry reactivated the generation", got)
	}
	approvedSource(t, args...)
	runRefresh(t)
	n := privateVersion(t, incoming.ID)
	if !reflect.DeepEqual(n.Expiry, incoming.Expiry) || n.Revision != incoming.Revision ||
		!cli.MemoryExpiries(t.Context(), prefs, []models.Memory{n})[n.ID].Expired ||
		startWithStore(t, "codex", switchStore) != "{}" {
		t.Fatal("retry lost the archived revision")
	}
}
