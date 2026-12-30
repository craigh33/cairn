package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/service"
)

func unavailable(context.Context, config.Config) (*repository.Notes, error) {
	return nil, repository.ErrDatabaseUnavailable
}

func startWithStore(t *testing.T, tool string, open cli.OpenStore) string {
	t.Helper()
	var out bytes.Buffer
	cmd := cli.Command("test", &out, &out, open, nil)
	cmd.SetIn(strings.NewReader(startEvent))
	cmd.SetArgs([]string{"agent", "portable", tool})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out.String())
}

func TestOfflineRevocation(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "memory", "add", "Remember the garden")
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	prefs := checkSyncProviders(t, "codex", "claude")
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Remember the garden") {
		t.Fatal("failed to deliver an approved copy")
	}
	if when, offline := cli.DeliveryStatus(prefs); when.IsZero() || !offline {
		t.Fatal("missing offline handoff status")
	}
	noDB := func(context.Context, config.Config) (*repository.Notes, error) {
		t.Fatal("opened the database during revocation")
		return nil, repository.ErrDatabaseUnavailable
	}
	var out bytes.Buffer
	cmd := cli.Command("test", &out, &out, noDB, nil)
	cmd.SetArgs([]string{"sync", "--to", "codex", "--apply"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err)
	}
	if startWithStore(t, "claude", unavailable) != "{}" ||
		!strings.Contains(startWithStore(t, "codex", unavailable), "Remember the garden") {
		t.Fatal("removal changed the wrong audience")
	}
	if _, err := cli.PrepareProviderSync(t.Context(), prefs, unavailable, []string{"claude", "codex"}); err == nil {
		t.Fatal("recipient added without verifying the store")
	}
	if !strings.Contains(portableStart(t, "codex", startEvent), "Remember the garden") {
		t.Fatal("online recovery failed")
	}
	if _, offline := cli.DeliveryStatus(prefs); offline {
		t.Fatal("handoff still marked offline")
	}
}

func TestLegacyApproval(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Previous approval")
	runProject(t, 0, "sync", "--to", "codex,claude", "--apply")
	path := filepath.Join(home, ".local", "state", "cairn", "memory-sync.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var legacy map[string]json.RawMessage
	if err = json.Unmarshal(raw, &legacy); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"store", "file", "epoch", "synced_at", "records"} {
		delete(legacy, key)
	}
	raw, err = json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	if !strings.Contains(startWithStore(t, "codex", switchStore), "Previous approval") ||
		startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("legacy grant must remain online-only until first refresh")
	}
	runRefresh(t)
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Previous approval") {
		t.Fatal("refresh did not bind the current database")
	}
}

func TestGuardDelivery(t *testing.T) {
	for _, action := range []string{"restore", "copy", "stale delete"} {
		t.Run(action, func(t *testing.T) {
			switchHome(t)
			id := strings.Fields(runProject(t, 0, "memory", "add", "Original note"))[0]
			runProject(t, 0, "sync", "--to", "codex", "--apply")
			prefs := checkSyncProviders(t, "codex")
			other := filepath.Join(filepath.Dir(prefs.Config.Database), "other.sqlite")
			switch action {
			case "restore":
				backup := filepath.Join(t.TempDir(), "backup")
				runProject(t, 0, "memory", "backup", backup)
				target := filepath.Dir(other) + filepath.FromSlash("/missing/../other.sqlite")
				runProject(t, 0, "memory", "restore", "--database", target, backup)
			case "copy":
				data, err := os.ReadFile(prefs.Config.Database)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(other, data, 0600); err != nil {
					t.Fatal(err)
				}
				runProject(t, 0, "memory", "update", "--database", other, "--revision", "1", id, "Edited copy")
			case "stale delete":
				runProject(t, 1, "memory", "delete", "--revision", "2", id)
			}
			for _, store := range []cli.OpenStore{unavailable, switchStore} {
				got := startWithStore(t, "codex", store)
				if !strings.Contains(got, "Original note") {
					t.Fatalf("unexpected delivery: %s", got)
				}
			}
		})
	}
}

func TestGuardDeliveryAlias(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Original note"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	alias := filepath.Join(filepath.Dir(prefs.Config.Database), "alias.sqlite")
	if err := os.Link(prefs.Config.Database, alias); err != nil {
		t.Skipf("hard links unavailable: %v", err)
	}
	runProject(t, 0, "memory", "delete", "--database", alias, "--revision", "1", id)
	if got := startWithStore(t, "codex", unavailable); got != "{}" {
		t.Fatalf("deleted note still available offline: %s", got)
	}
}

func TestOfflineInterruption(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Before change"))[0]
	other := strings.Fields(runProject(t, 0, "memory", "add", "Delete this"))[0]
	runProject(t, 0, "memory", "add", "Keep this")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	ctx := t.Context()
	db, err := cli.GuardDelivery(switchStore)(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = db.Save(ctx, nil); err != nil {
		t.Fatal(err)
	}
	stale, err := cli.PrepareProviderSync(ctx, prefs, switchStore, []string{"codex", "claude"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.NewMemories(db).Update(ctx, id, 1, "After change"); err != nil {
		t.Fatal(err)
	}
	if err = db.Delete(ctx, other, 1); err != nil {
		t.Fatal(err)
	}
	if stale.Apply(ctx, switchStore) == nil {
		t.Fatal("stale refresh restored a prior generation")
	}
	// Simulate termination after commit, before publication.
	got := startWithStore(t, "codex", unavailable)
	if strings.Contains(got, "Before change") || strings.Contains(got, "Delete this") ||
		strings.Contains(got, "After change") ||
		!strings.Contains(got, "Keep this") {
		t.Fatal("uncommitted delivery state", got)
	}
	runRefresh(t)
	got = startWithStore(t, "codex", unavailable)
	if !strings.Contains(got, "After change") || strings.Contains(got, "Delete this") {
		t.Fatal("reconciliation did not honour deletion", got)
	}
}

func TestOfflineReconnect(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Deleted remotely"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	// A second machine doesn't have this profile's invalidation callback.
	if err = db.Delete(t.Context(), id, 1); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Deleted remotely") {
		t.Fatal("lost the last approved copy before reconnecting")
	}
	if startWithStore(t, "codex", switchStore) != "{}" || startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("offline delivery revived a remote deletion")
	}
}

func TestOfflineVerification(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "memory", "add", "Expected copy")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	fail := func(context.Context, config.Config) (*repository.Notes, error) {
		return nil, errors.New("invalid credentials")
	}
	if startWithStore(t, "codex", fail) != "{}" {
		t.Fatal("authentication failure used the offline copy")
	}
	state := filepath.Join(home, ".local", "state", "cairn", "memory-sync.json")
	prior, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(
		state,
		bytes.ReplaceAll(prior, []byte("Expected copy"), []byte("Damaged copy")),
		0600,
	); err != nil {
		t.Fatal(err)
	}
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("used damaged private copy")
	}
	if err = os.WriteFile(state, prior, 0600); err != nil {
		t.Fatal(err)
	}
	prefs := checkSyncProviders(t, "codex")
	if err = os.Rename(prefs.Config.Database, prefs.Config.Database+".old"); err != nil {
		t.Fatal(err)
	}
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("inherited a missing store")
	}
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("inherited an unrelated store")
	}
}

func TestOfflineModuleUpgrade(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "one.md", "Module guidance")
	approvedSource(t, "source", "init", dir, "--module", "tools", "--file", "first="+file)
	runProject(t, 0, "memory", "add", "Local note")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "tools", "--to", "codex")
	path := filepath.Join(home, ".local/state/cairn/memory-sync.json")
	raw, err := os.ReadFile(path)
	var prior map[string]json.RawMessage
	if err != nil || json.Unmarshal(raw, &prior) != nil {
		t.Fatal("missing delivery settings", err)
	}
	delete(prior, "module_reviews_checked")
	raw, err = json.Marshal(prior)
	if err != nil || os.WriteFile(path, raw, 0o600) != nil {
		t.Fatal("cannot prepare legacy approval", err)
	}
	if got := startWithStore(
		t,
		"codex",
		unavailable,
	); strings.Contains(got, "Module guidance") ||
		!strings.Contains(got, "Local note") {
		t.Fatal("legacy offline selection", got)
	}
	if got := startWithStore(t, "codex", testStore); !strings.Contains(got, "Module guidance") {
		t.Fatal("database review withheld an approved note", got)
	}
	runRefresh(t)
	if got := startWithStore(t, "codex", unavailable); !strings.Contains(got, "Module guidance") {
		t.Fatal("failed to rebuild offline approval", got)
	}
}
