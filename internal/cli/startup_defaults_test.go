package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func defaultSession(t *testing.T, tool string) (string, string) {
	t.Helper()
	raw := runProject(t, 0, "agent", "session-start", tool)
	var result struct {
		Notice string `json:"systemMessage"`
		Hook   struct {
			Context string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		t.Fatal(err)
	}
	return result.Notice, result.Hook.Context
}

func TestSessionDefaultBudget(t *testing.T) {
	large := "Omitted wording " + strings.Repeat("more ", 50) + "details."
	const small = "List the checks."
	_, repo, id := seedDefault(t, large)
	runProject(t, 0, "switch", "claude", "--capture", "--apply")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	approveDefault(t, "use", id, "codex")
	approveDefault(t, "add", small)
	approveDefault(t, "use", listDefaults(t).Items[1].ID, "codex")
	if notice, text := defaultSession(t, "codex"); notice != "" || !strings.Contains(text, large) {
		t.Fatal("fitting defaults should start without a warning")
	}

	// A subsequent project approval can displace an already approved default.
	for i := range 6 {
		prompt := "For this repo, always include " + strconv.Itoa(i) + " " + strings.Repeat("more ", 53) + "checks."
		submitPrompt(t, "claude", repo, prompt)
		proposal := suggestions(t)
		if len(proposal.Items) != i+1 {
			t.Fatal("missing proposal")
		}
		runProject(
			t,
			0,
			"preferences",
			"approve",
			proposal.Items[i].ID,
			strconv.FormatInt(proposal.Revision, 10),
			"codex",
		)
	}
	notice, text := defaultSession(t, "codex")
	if !strings.Contains(notice, "personal defaults") || !strings.Contains(notice, "2 KiB") ||
		strings.Contains(notice, "incomplete") || strings.Contains(notice, id) || strings.Contains(notice, small) ||
		strings.Contains(notice+text, "Omitted wording") || strings.Contains(text, "2 KiB") ||
		strings.Count(text, "always include") != 6 || !strings.Contains(text, small) {
		t.Fatal("expected a redacted warning outside the approved startup context", notice)
	}
	if notice, text = defaultSession(t, "claude"); notice != "" || text != "" {
		t.Fatal("overflow affected a different recipient")
	}
	items := listDefaults(t).Items
	if len(items) != 2 || items[0].ID != id || !slices.Equal(items[0].OverBudget, []string{"codex"}) ||
		len(items[1].OverBudget) != 0 {
		t.Fatal("only the omitted default for Codex should be marked over budget")
	}
	runProject(t, 0, "agent", "disconnect")
	if strings.Contains(defaultsCLI(t, 0, "list"), "over_budget") {
		t.Fatal("inactive recipients should not be marked over budget")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	r := suggestions(t)
	runProject(t, 0, "preferences", "remove", r.Items[0].ID, strconv.FormatInt(r.Revision, 10))
	if notice, text = defaultSession(t, "codex"); notice != "" || !strings.Contains(text, large) {
		t.Fatal("defaults did not recover when the project rule was removed")
	}
	if strings.Contains(defaultsCLI(t, 0, "list"), "over_budget") {
		t.Fatal("stale over-budget label after recovery")
	}
}

func damageDefaults(t *testing.T, home string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(home, ".local", "state", "cairn", "defaults", "*.id"))
	if err != nil || len(files) != 1 {
		t.Fatal("expected one local defaults profile", err)
	}
	if err = os.WriteFile(files[0], []byte("private/fixture"), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestSessionDefaultsUnavailable(t *testing.T) {
	home, repo, id := seedDefault(t, "Private default.")
	runProject(t, 0, "switch", "claude", "--capture", "--apply")
	approveDefault(t, "use", id, "claude")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	submitPrompt(t, "claude", repo, "For this repo, always include checks.")
	runProject(t, 0, "preferences", "approve", suggestions(t).Items[0].ID, "1", "claude")
	damageDefaults(t, home)
	notice, text := defaultSession(t, "claude")
	if !strings.Contains(notice, "could not load personal defaults") || strings.Contains(notice, "incomplete") {
		t.Fatal("expected a defaults warning without a refresh warning")
	}
	for _, private := range []string{home, id, "fixture", "Private default."} {
		if strings.Contains(notice+text, private) {
			t.Fatal("defaults warning disclosed private data")
		}
	}
	if strings.Contains(text, "default") || !strings.Contains(text, "always include checks") {
		t.Fatal("expected only project rules")
	}
	partial := stalledSession(t, switchStore)
	if !strings.Contains(partial, "incomplete") || !strings.Contains(partial, "could not load personal defaults") {
		t.Fatal("refresh and defaults notices should be independent", partial)
	}
}

func TestSessionAntigravityDefaultsDiagnostic(t *testing.T) {
	home, repo := gravityHome(t, gravity)
	runProject(t, 0, "switch", gravity, "--on-start", "--apply")
	approveDefault(t, "add", "Private default.")
	approveDefault(t, "use", listDefaults(t).Items[0].ID, gravity)
	damageDefaults(t, home)
	event, err := json.Marshal(map[string]any{
		"hookEventName": "SessionStart", "cwd": repo, "workspacePaths": []string{repo},
		"conversationId": "top", "rootConversationId": "top",
	})
	if err != nil {
		t.Fatal(err)
	}
	var diag bytes.Buffer
	reader, broken := io.Pipe()
	if err = reader.Close(); err != nil {
		t.Fatal(err)
	}
	for _, writer := range []io.Writer{&diag, broken, nil} {
		var out bytes.Buffer
		cmd := cli.Command("test", &out, writer, switchStore, nil)
		cmd.SetIn(bytes.NewReader(event))
		cmd.SetArgs([]string{"agent", "session-start", gravity})
		if err = cmd.ExecuteContext(t.Context()); err != nil || strings.TrimSpace(out.String()) != "{}" {
			t.Fatal("diagnostics changed the hook response", err, out.String())
		}
	}
	if !strings.Contains(diag.String(), "could not load personal defaults") || strings.Contains(diag.String(), home) ||
		strings.Contains(diag.String(), "fixture") || strings.Contains(diag.String(), "Private default") {
		t.Fatal("missing or unredacted diagnostic")
	}
}
