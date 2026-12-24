package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

func TestLibraryHealthEmpty(t *testing.T) {
	privateHome(t)
	prefs := checkSyncProviders(t)
	if clean, err := cli.LibraryHealth(t.Context(), prefs, testStore); err != nil || len(clean) != 0 {
		t.Fatal(clean, err)
	}
	for _, root := range []string{prefs.PrivateDir, prefs.Config.Root} {
		if _, err := os.Stat(root); !os.IsNotExist(err) {
			t.Fatal("empty scan wrote files", err)
		}
	}
}

func TestLibraryHealthExpiry(t *testing.T) {
	privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary guidance"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2100-01-01T00:00:00Z")...)
	prefs := checkSyncProviders(t, "codex")
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)))
		if _, err := cli.LibraryHealth(t.Context(), prefs, testStore); err != nil {
			t.Fatal(err)
		}
	})
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Temporary guidance") {
		t.Fatal("health scan changed expiry state")
	}
}

func TestLibraryHealth(t *testing.T) {
	home := privateHome(t)
	ctx := t.Context()
	readOnly := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if !cfg.ReadOnly {
			t.Fatal("health scan opened a writable store")
		}
		return testStore(ctx, cfg)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	id := strings.Fields(runProject(t, 0, "memory", "add", "Prefer cedar for fencing"))[0]
	runProject(t, 0, "memory", "add", "--project", "garden", "Prefer oak for fencing")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "codex", "--only-project", "garden", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	startWithStore(t, "claude", testStore)
	sourceGit(t, prefs.Config.Root, "init", "--template=", "-b", "main")
	before := sourceGit(t, prefs.Config.Root, "status", "--porcelain", "--untracked-files=all")
	files := []string{filepath.Join(home, ".claude/settings.json"), filepath.Join(home, ".codex/hooks.json"),
		filepath.Join(prefs.PrivateDir, "memory-sync.json"), filepath.Join(prefs.Config.Root, "cairn.json"),
		filepath.Join(prefs.Config.Root, privateVersion(t, id).Path)}
	receipts, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "delivery/*.json"))
	if err != nil || len(receipts) != 1 {
		t.Fatal("missing startup evidence", err)
	}
	expected := map[string]string{}
	for _, name := range slices.Concat(files, receipts) {
		data, readErr := os.ReadFile(name)
		if readErr != nil {
			t.Fatal(readErr)
		}
		expected[name] = string(data)
	}
	found, err := cli.LibraryHealth(ctx, prefs, readOnly)
	if err != nil || len(found) != 1 || found[0].Kind != cli.HealthConflict || len(found[0].Items) != 2 ||
		!strings.Contains(found[0].Reason, "override") || !strings.Contains(found[0].Diff(), "cedar") {
		t.Fatal(found, err)
	}
	personal, project := found[0].Items[0], found[0].Items[1]
	if personal.Note.ID != id {
		personal, project = project, personal
	}
	if !slices.Equal(personal.Agents, []string{"claude"}) ||
		!slices.Equal(project.Agents, []string{"claude", "codex"}) ||
		personal.Module != cli.LocalModule {
		t.Fatal("wrong recipients for the override")
	}
	if again, readErr := cli.LibraryHealth(ctx, prefs, readOnly); readErr != nil || !reflect.DeepEqual(found, again) {
		t.Fatal("repeat scan changed results", readErr)
	}
	if err = found[0].Decide(ctx, prefs, readOnly, cli.HealthKeep); err != nil {
		t.Fatal(err)
	}
	if got := sourceGit(t, prefs.Config.Root, "status", "--porcelain", "--untracked-files=all"); got != before {
		t.Fatal("portable files changed")
	}
	for name, data := range expected {
		checkFile(t, name, data)
	}
	if privateVersion(t, id).Revision != 1 {
		t.Fatal("scan or decision changed private note")
	}
}

func TestHealthFinding(t *testing.T) {
	home := privateHome(t)
	ctx := t.Context()
	id := strings.Fields(runProject(t, 0, "memory", "add", "Preference: siding = cedar"))[0]
	runProject(t, 0, "memory", "add", "Preference: siding = oak")
	prefs := checkSyncProviders(t)
	current := func(want string) cli.HealthFinding {
		t.Helper()
		found, err := cli.LibraryHealth(ctx, prefs, testStore)
		if err != nil || len(found) != 1 || found[0].Decision != want {
			t.Fatal(found, err)
		}
		return found[0]
	}
	first := current("")
	if len(first.Items[0].Agents) != 0 || len(first.Items[1].Agents) != 0 {
		t.Fatal("disconnected agents listed")
	}
	if err := first.Decide(ctx, prefs, testStore, cli.HealthDismiss); err != nil {
		t.Fatal(err)
	}
	if first.Decide(ctx, prefs, testStore, cli.HealthKeep) == nil {
		t.Fatal("stale choice replaced a newer decision")
	}
	saved, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "health/*.json"))
	if err != nil || len(saved) != 1 {
		t.Fatal(saved, err)
	}
	data, err := os.ReadFile(saved[0])
	if err != nil || strings.Contains(string(data), id) || strings.Contains(string(data), "cedar") ||
		strings.Contains(string(data), home) {
		t.Fatal("decision exposed private evidence", err)
	}
	if err = current(cli.HealthDismiss).Decide(ctx, prefs, testStore, ""); err != nil {
		t.Fatal(err)
	}
	if err = current("").Decide(ctx, prefs, testStore, cli.HealthKeep); err != nil {
		t.Fatal(err)
	}
	kept := current(cli.HealthKeep)
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Preference: siding = pine")
	changed := current("")
	if kept.Decide(ctx, prefs, testStore, cli.HealthDismiss) == nil {
		t.Fatal("accepted a changed version")
	}
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	if changed.Decide(ctx, prefs, testStore, cli.HealthDismiss) == nil {
		t.Fatal("accepted a withdrawn note")
	}
	if got, readErr := cli.LibraryHealth(ctx, prefs, testStore); readErr != nil || len(got) != 0 {
		t.Fatal(got, readErr)
	}
}

func TestLibraryHealthModules(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	const file = "modules/go-standards/memories/decision.md"
	write(t, dir, file, "Always run lint")
	write(t, dir, "modules/onboarding/memories/decision.md", "Never run lint")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "go-standards,onboarding", "--to", "codex")
	prefs := checkSyncProviders(t, "codex")
	ctx := t.Context()
	if _, err := cli.LibraryHealth(ctx, prefs, unavailable); !errors.Is(err, repository.ErrDatabaseUnavailable) {
		t.Fatal("offline cache produced a partial report", err)
	}
	found, err := cli.LibraryHealth(ctx, prefs, testStore)
	if err != nil || len(found) != 1 || found[0].Kind != cli.HealthConflict || len(found[0].Items) != 2 {
		t.Fatal(found, err)
	}
	for index, module := range []string{"team/go-standards", "team/onboarding"} {
		item := found[0].Items[index]
		if item.Note.ID != module+"/decision" || item.Module != module ||
			!slices.Equal(item.Agents, []string{"codex"}) {
			t.Fatal(item)
		}
	}
	write(t, dir, file, "Proposed wording")
	if unchanged, e := cli.LibraryHealth(ctx, prefs, testStore); e != nil || !reflect.DeepEqual(unchanged, found) {
		t.Fatal("scan refreshed source", e)
	}
	if r := runRefresh(t); r.ModuleReview == 0 {
		t.Fatal(r)
	}
	pending, err := cli.LibraryHealth(ctx, prefs, testStore)
	if err != nil || len(pending) != 2 || pending[1].Kind != cli.HealthStale ||
		!strings.Contains(pending[1].Diff(), "Proposed wording") || len(pending[1].Items[0].Agents) != 0 {
		t.Fatal(pending, err)
	}
	if err = pending[1].Decide(ctx, prefs, testStore, cli.HealthDismiss); err != nil {
		t.Fatal(err)
	}
	write(t, dir, file, "Revised proposal")
	runRefresh(t)
	changed, err := cli.LibraryHealth(ctx, prefs, testStore)
	if err != nil || len(changed) != 2 || changed[1].Decision != "" ||
		!strings.Contains(changed[1].Diff(), "Revised proposal") {
		t.Fatal(changed, err)
	}
	approvedSource(t, "module", "exclude", "team/go-standards/decision")
	if changed[1].Decide(ctx, prefs, testStore, cli.HealthDismiss) == nil {
		t.Fatal("excluded entry still accepted a decision")
	}
	if got, readErr := cli.LibraryHealth(ctx, prefs, testStore); readErr != nil || len(got) != 0 {
		t.Fatal(got, readErr)
	}
}

func TestLibraryHealthSources(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "Original private decision")
	runRefresh(t)
	prefs := checkSyncProviders(t)
	ctx := t.Context()
	write(t, home, topicFixture, "New source wording")
	found, err := cli.LibraryHealth(ctx, prefs, testStore)
	if err != nil || len(found) != 1 || found[0].Kind != cli.HealthStale ||
		!strings.Contains(found[0].Diff(), "New source wording") {
		t.Fatal(found, err)
	}
	id := found[0].Items[0].Note.ID
	if n := privateVersion(t, id); n.Content != "Original private decision" || n.Revision != 1 {
		t.Fatal("scan imported source change")
	}
	write(t, home, topicFixture, "Later edit")
	if found[0].Decide(ctx, prefs, testStore, cli.HealthDismiss) == nil {
		t.Fatal("missed source drift")
	}
	if err = os.Remove(filepath.Join(home, topicFixture)); err != nil {
		t.Fatal(err)
	}
	missing, err := cli.LibraryHealth(ctx, prefs, testStore)
	if err != nil || len(missing) != 1 || !strings.Contains(missing[0].Reason, "unavailable") {
		t.Fatal(missing, err)
	}
}

func TestMemoryHealth(t *testing.T) {
	home := privateHome(t)
	const marker = "Private garden choice"
	runProject(t, 0, "memory", "add", marker)
	runProject(t, 0, "memory", "add", marker)
	runProject(t, 0, "memory", "add", "Review by: 2000-03-07\nUse cedar")
	raw := runProject(t, 0, "memory", "health", "--json")
	plain := runProject(t, 0, "memory", "health")
	var counts map[string]int
	if json.Unmarshal([]byte(raw), &counts) != nil || counts["duplicate"] != 1 || counts["stale"] != 1 ||
		!strings.Contains(plain, "Duplicate groups 1") {
		t.Fatal(raw, plain)
	}
	for _, private := range []string{marker, home, "cedar", "2000-03-07"} {
		if strings.Contains(raw+plain, private) {
			t.Fatal("leaked private evidence")
		}
	}
	runProject(t, 2, "memory", "health", "--project", "garden")
	execute(t, unavailable, 1, "memory", "health", "--json")
}
