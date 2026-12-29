package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPreviewStartup(t *testing.T) {
	home, _ := switchHome(t)
	t.Chdir(home)
	t.Setenv("KIRO_HOME", "")
	runProject(t, 0, "memory", "add", "Keep café 🌳 <oak> & \"pine\"\nsecond line\tend")
	runProject(t, 0, "memory", "add", "--project", "garden", "Plant two trees")
	runProject(t, 0, "sync", "--to", strings.Join(config.Providers(), ","), "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct{ tool, event string }{
		{"claude", startEvent}, {"codex", startEvent}, {"kiro", startEvent},
		{"cursor", `{"hook_event_name":"sessionStart"}`},
		{gravity, `{"hookEventName":"SessionStart","conversationId":"top","rootConversationId":"top"}`},
	} {
		got := portableStart(t, tt.tool, tt.event)
		preview, err := cli.PreviewStartup(t.Context(), prefs, switchStore, tt.tool, nil, nil)
		if err != nil || preview.Offline || len(preview.Records) != 2 || preview.Bytes != len(got) ||
			!strings.Contains(got, "café") {
			t.Fatal(tt.tool, len(got), preview, err)
		}
		offline, err := cli.PreviewStartup(t.Context(), prefs, unavailable, tt.tool, nil, nil)
		if err != nil || !offline.Offline || offline.Bytes != preview.Bytes ||
			offline.Records[0] != preview.Records[0] {
			t.Fatal(tt.tool, offline, err)
		}
		limit := strconv.Itoa(preview.Bytes)
		runProject(t, 0, "agent", "context", tt.tool, "--bytes", limit, "--apply")
		if next := portableStart(t, tt.tool, tt.event); next != got {
			t.Fatalf("%s changed at exact limit", tt.tool)
		}
	}
}

func TestAgentContext(t *testing.T) {
	switchHome(t)
	large := strings.Fields(runProject(t, 0, "memory", "add", "Sequoia "+strings.Repeat("🌲", 200)))[0]
	small := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "birch"))[0]
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	original := portableStart(t, "codex", startEvent)
	path := filepath.Join(prefs.PrivateDir, "memory-sync.json")
	matches, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "delivery", "*-codex.json"))
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	access, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := os.ReadFile(matches[0])
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"agent", "context", "codex", "--bytes", "512", "--first", large + "," + small, "--json"}
	result := runProject(t, 0, args...)
	var preview cli.StartupPreview
	if json.Unmarshal([]byte(result), &preview) != nil || strings.Contains(result, "Sequoia") ||
		strings.Contains(result, "birch") {
		t.Fatal(result)
	}
	if preview.Largest != large || len(preview.Records) != 2 || preview.Deferred != 1 ||
		!preview.Records[0].Deferred || preview.Records[1].ID != small {
		t.Fatal(result)
	}
	checkFile(t, path, string(access))
	checkFile(t, matches[0], string(receipt))
	runProject(t, 0, append(args, "--apply")...)
	got := portableStart(t, "codex", startEvent)
	if len(got) != preview.Bytes || !strings.Contains(got, "birch") || strings.Contains(got, "Sequoia") {
		t.Fatal(got)
	}
	if strings.TrimSpace(got) != startWithStore(t, "codex", unavailable) {
		t.Fatal("offline selection differs")
	}
	if !strings.Contains(runProject(t, 0, "agent", "compare", "claude", "codex"), "Deferred") {
		t.Fatal("missing deferred status")
	}
	if !strings.Contains(runProject(t, 0, "memory", "search", "Sequoia"), large) {
		t.Fatal("deferred memory unavailable")
	}
	runProject(t, 0, "agent", "context", "claude", "--bytes", "3", "--apply")
	if portableStart(t, "claude", startEvent) != "{}\n" || portableStart(t, "codex", startEvent) != got {
		t.Fatal("limits not independent")
	}
	runRefresh(t)
	if portableStart(t, "codex", startEvent) != got {
		t.Fatal("sync reset startup limits")
	}
	runProject(t, 0, "agent", "context", "codex", "--clear", "--apply")
	if portableStart(t, "codex", startEvent) != original {
		t.Fatal("clear failed")
	}
}

func TestPreviewStartupExpiry(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Temporary guidance"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, reviewedSource(t, "memory", "expiry", id, "--at", "2100-01-01T00:00:00Z")...)
	prefs := checkSyncProviders(t, "codex")
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC)))
		preview, err := cli.PreviewStartup(t.Context(), prefs, unavailable, "codex", nil, nil)
		if err != nil || len(preview.Records) != 0 {
			t.Fatal("expired memory in preview", err)
		}
	})
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Temporary guidance") {
		t.Fatal("preview changed expiry state")
	}
}

func TestStartupPreviewApply(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Elm tree"))[0]
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	before, err := cli.PreviewStartup(t.Context(), prefs, switchStore, "codex", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "agent", "context", "codex", "--first", id+","+id, "--apply")
	runProject(t, 1, "agent", "context", "codex", "--bytes", "2", "--apply")
	runProject(t, 0, "filters", "codex", "--entry", id, "--apply")
	if before.Apply(t.Context()) == nil {
		t.Fatal("accepted a stale preview")
	}
	runProject(t, 1, "agent", "context", "codex", "--first", id, "--apply")
	if got := startWithStore(t, "codex", unavailable); got != "{}" {
		t.Fatal(got)
	}
}

func TestStartupPreviewReconnect(t *testing.T) {
	switchHome(t)
	deleted := strings.Fields(runProject(t, 0, "memory", "add", "Deleted remotely"))[0]
	edited := strings.Fields(runProject(t, 0, "memory", "add", "Edited remotely"))[0]
	runProject(t, 0, "memory", "add", "Deferred note")
	runProject(t, 0, "memory", "add", "--project", "garden", "Filtered note")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	runProject(t, 0, "filters", "codex", "--project", "garden", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if err = db.Delete(t.Context(), deleted, 1); err != nil {
		t.Fatal(err)
	}
	if _, err = service.NewMemories(db).Update(t.Context(), edited, 1, "New revision"); err != nil {
		t.Fatal(err)
	}
	args := []string{"agent", "context", "codex", "--bytes", "3", "--json"}
	var preview cli.StartupPreview
	result := runProject(t, 0, args...)
	if json.Unmarshal([]byte(result), &preview) != nil || preview.Offline || len(preview.Records) != 1 ||
		preview.Deferred != 1 {
		t.Fatal(result)
	}
	got := startWithStore(t, "codex", unavailable)
	if !strings.Contains(got, "Deleted remotely") || !strings.Contains(got, "Edited remotely") {
		t.Fatal("preview changed the offline copy", got)
	}
	runProject(t, 0, append(args, "--apply")...)
	got = startWithStore(t, "claude", unavailable)
	if strings.Contains(got, "remotely") || strings.Contains(got, "New revision") ||
		!strings.Contains(got, "Deferred note") || !strings.Contains(got, "Filtered note") {
		t.Fatal("wrong offline revisions", got)
	}
}
