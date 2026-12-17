package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func previewSuggestion(t *testing.T) (cli.MemorySuggestion, models.Memory) {
	t.Helper()
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	prefsCopy := prefs.Config
	prefsCopy.ReadOnly = true
	db, err := switchStore(t.Context(), prefsCopy)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	notes, err := db.List(t.Context(), models.Scope{Project: "garden"})
	if err != nil || len(notes) != 1 {
		t.Fatal("expected one note", err)
	}
	plan, err := cli.SuggestFromMemory(t.Context(), switchStore, prefs, notes[0])
	if err != nil {
		t.Fatal(err)
	}
	return plan, notes[0]
}

func TestMemorySuggestion(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply", "--project", "garden")
	runProject(t, 0, "agent", "remember", "Always include a migration test")
	plan, n := previewSuggestion(t)
	if r := suggestions(t); r.Revision != 0 {
		t.Fatal("preview saved a suggestion")
	}
	plan.Proposal().Memory.ID = "changed"
	if err := plan.Save(t.Context(), switchStore); err != nil {
		t.Fatal(err)
	}
	r := suggestions(t)
	if len(r.Items) != 1 || r.Items[0].Memory.ID != n.ID || r.Items[0].Source != "cairn" ||
		len(r.Items[0].Targets) != 0 || r.Items[0].Text != n.Content {
		t.Fatal("wrong suggestion")
	}
	session := func() string { return runProject(t, 0, "agent", "session-start", "codex") }
	if strings.Contains(session(), n.Content) {
		t.Fatal("pending suggestion reached startup")
	}
	runProject(t, 0, "preferences", "approve", r.Items[0].ID, "1", "codex")
	if !strings.Contains(session(), n.Content) {
		t.Fatal("missing approved preference")
	}
	runProject(t, 0, "preferences", "remove", r.Items[0].ID, "2")
	if plan.Save(t.Context(), switchStore) == nil || strings.Contains(session(), n.Content) ||
		len(suggestions(t).Items) != 0 {
		t.Fatal("revived removed preference")
	}
}

func TestMemorySuggestionStaleReview(t *testing.T) {
	for _, change := range []string{"edit", "delete", "disconnect", "checkout", "replacement", "settings", "preferences"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			runProject(t, 0, "switch", "codex", "--capture", "--apply", "--project", "garden")
			runProject(t, 0, "agent", "remember", "Always include a migration test")
			plan, n := previewSuggestion(t)
			switch change {
			case "edit":
				runProject(t, 0, "agent", "correct", n.ID, "1", "Prefer test commands")
			case "delete":
				runProject(t, 0, "memory", "delete", "--revision", "1", n.ID)
			case "disconnect":
				runProject(t, 0, "agent", "disconnect")
			case "checkout":
				other := filepath.Join(home, "other", "garden")
				write(t, other, ".git/HEAD", "fixture")
				t.Chdir(other)
				runProject(t, 0, "switch", "codex", "--capture", "--apply", "--project", "garden")
			case "replacement":
				t.Chdir(home)
				if err := os.Rename(repo, filepath.Join(home, "old")); err != nil {
					t.Fatal(err)
				}
				write(t, repo, ".git/HEAD", "fixture")
				t.Chdir(repo)
			case "settings":
				runProject(t, 0, "settings", "set", "providers", "claude")
			case "preferences":
				submitPrompt(t, "codex", repo, "For this repo always use a short title")
			}
			if err := plan.Save(t.Context(), switchStore); err == nil {
				t.Fatal("accepted stale suggestion")
			}
			if change == "replacement" {
				runProject(t, 1, "preferences", "list")
				runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
			}
			if change != "disconnect" && strings.Contains(runProject(t, 0, "preferences", "list"), n.Content) {
				t.Fatal("saved stale suggestion")
			}
		})
	}
}

func TestMemorySuggestionChecksTheWholeTopic(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply", "--project", "garden")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := switchStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	const text = "---\ntype: feedback\ndescription: password=synthetic\n---\nAlways run tests."
	note, err := service.NewMemories(db).Add(t.Context(), models.Scope{Project: "garden"}, text)
	if err != nil {
		t.Fatal(err)
	}
	note.Source = models.Origin{Tool: "claude", Format: "auto-memory"}
	note.Revision++
	if err = db.Save(t.Context(), []service.Change{{Memory: note, Expected: note.Revision - 1}}); err != nil {
		t.Fatal(err)
	}
	note, err = db.Get(t.Context(), note.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cli.SuggestFromMemory(
		t.Context(),
		switchStore,
		prefs,
		note,
	); err == nil ||
		!strings.Contains(err.Error(), "unrestricted") {
		t.Fatal("missed sensitive metadata", err)
	}
}
