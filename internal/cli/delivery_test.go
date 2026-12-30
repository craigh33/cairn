package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func portableStart(t *testing.T, tool, event string) string {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, switchStore, nil)
	cmd.SetIn(strings.NewReader(event))
	cmd.SetArgs([]string{"agent", "portable", tool})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	return out.String()
}

const startEvent = `{"hook_event_name":"SessionStart"}`

func TestAgentMemorySync(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	runProject(t, 0, "agent", "remember", "Use cedar")
	if !strings.Contains(portableStart(t, "codex", startEvent), "Use cedar") {
		t.Fatal("agent save was not synced")
	}
	var result struct {
		Notes []struct {
			ID string `json:"id"`
		} `json:"notes"`
	}
	found := runProject(t, 0, "agent", "search", "cedar")
	if json.Unmarshal([]byte(found), &result) != nil || len(result.Notes) != 1 {
		t.Fatal(found)
	}
	runProject(t, 0, "agent", "correct", result.Notes[0].ID, "1", "Use oak")
	t.Chdir(home)
	got := portableStart(t, "codex", startEvent)
	if strings.Contains(got, "Use cedar") || !strings.Contains(got, "Use oak") {
		t.Fatal("agent correction was not synced")
	}
}

func TestPortableSession(t *testing.T) {
	home, _ := switchHome(t)
	t.Chdir(home)
	t.Setenv("KIRO_HOME", "")
	write(t, home, ".claude/projects/demo/memory/style.md", "Choose plain names")
	runProject(t, 0, "memory", "add", "Test each feature")
	runProject(t, 0, "memory", "add", "--project", "garden", "Plant two trees")
	runProject(t, 0, "sync", "--to", strings.Join(config.Providers(), ","), "--apply")
	for _, tt := range []struct{ tool, event string }{
		{"claude", startEvent}, {"codex", startEvent}, {"kiro", startEvent},
		{"cursor", `{"hook_event_name":"sessionStart"}`},
		{gravity, `{"hookEventName":"SessionStart","conversationId":"top","rootConversationId":"top"}`},
	} {
		got := portableStart(t, tt.tool, tt.event)
		for _, note := range []string{"Test each feature", "Plant two trees", "Choose plain names"} {
			if strings.Count(got, note) != 1 {
				t.Fatalf("%s missing or duplicated memory", tt.tool)
			}
		}
		if strings.Contains(got, home) {
			t.Fatal("included local metadata")
		}
	}
	if got := portableStart(
		t,
		gravity,
		`{"hookEventName":"SessionStart","conversationId":"child","rootConversationId":"top"}`,
	); strings.TrimSpace(
		got,
	) != "{}" {
		t.Fatal("delivered to subagent")
	}
}

func TestMemoryDeliveries(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	id := strings.Fields(runProject(t, 0, "memory", "add", "first draft"))[0]
	expect := func(want string) {
		t.Helper()
		got := portableStart(t, "codex", startEvent)
		if want == "" && strings.TrimSpace(got) != "{}" || !strings.Contains(got, want) {
			t.Fatal("wrong delivery state", got)
		}
	}
	expect("first draft")
	runProject(t, 0, "memory", "update", "--revision", "1", id, "updated draft")
	expect("updated draft")
	if got := portableStart(t, "claude", startEvent); strings.TrimSpace(got) != "{}" {
		t.Fatal("unapproved provider")
	}
	if got := portableStart(t, "codex", `{"hook_event_name":"Stop"}`); strings.TrimSpace(got) != "{}" {
		t.Fatal("unexpected event")
	}
	note := privateVersion(t, id)
	path := filepath.Join(home, ".cairn", note.Path)
	write(t, home, filepath.Join(".cairn", note.Path), "external edit")
	expect("")
	if err := os.WriteFile(path, []byte(note.Content), 0600); err != nil {
		t.Fatal(err)
	}
	expect("updated draft")
	runProject(t, 0, "memory", "delete", "--revision", "2", id)
	expect("")
	runRefresh(t)
	expect("")
}

func TestPortableSessionLargeNote(t *testing.T) {
	switchHome(t)
	note := strings.Repeat("long memory ", 2000) + "final line"
	runProject(t, 0, "memory", "add", "--project", "garden", note)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	var response struct {
		Hook struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(portableStart(t, "codex", startEvent)), &response); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(response.Hook.Context, note) ||
		!strings.Contains(response.Hook.Context, `"project":"garden"`) {
		t.Fatal("Cairn omitted the long note or its project")
	}
}

func TestPortableSessionWriteFailure(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "memory", "add", "Private decision")
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	prefs := checkSyncProviders(t, "codex")
	var diag bytes.Buffer
	cmd := cli.Command("test", failingHookWriter{}, &diag, switchStore, nil)
	cmd.SetIn(strings.NewReader(startEvent))
	cmd.SetArgs([]string{"agent", "portable", "codex"})
	if err := cmd.ExecuteContext(t.Context()); err == nil {
		t.Fatal("ignored startup write failure")
	}
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "delivery", "*-codex.json"))
	if err != nil || len(files) != 0 {
		t.Fatal("receipt after failed delivery", files, err)
	}
}

func TestDeliveryReceipt(t *testing.T) {
	switchHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "First decision"))[0]
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	prefs := checkSyncProviders(t, "claude", "codex")
	startWithStore(t, "codex", testStore)
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "delivery", "*-codex.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	raw, err := os.ReadFile(files[0])
	if err != nil || bytes.Contains(raw, []byte("First decision")) {
		t.Fatal("invalid receipt", err)
	}
	var receipt struct {
		Notes map[string]string `json:"notes"`
	}
	if err = json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	legacy, err := json.Marshal(receipt.Notes)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(files[0], legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	current, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || current.Memories.Shared != 1 || current.Memories.Items[0].ToRevision != 1 {
		t.Fatal(current, err)
	}
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Next decision")
	stale, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || stale.Memories.Shared != 1 || stale.Memories.Items[0].ToRevision != 0 ||
		!strings.Contains(stale.Memories.Items[0].ToStatus, "last revision unknown") {
		t.Fatal(stale, err)
	}
	checkFile(t, files[0], string(legacy))
	if err = os.WriteFile(files[0], []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	broken, err := cli.CompareAgents(t.Context(), prefs, testStore, "claude", "codex")
	if err != nil || broken.Memories.Shared != 1 ||
		!strings.Contains(broken.Memories.Items[0].ToStatus, "delivery unknown") {
		t.Fatal(broken, err)
	}
	checkFile(t, files[0], "{")
}
