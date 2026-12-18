package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

const ruleFile = "projects/garden/preferences.toml"

func approvedCopy(t *testing.T, args ...string) []string {
	t.Helper()
	args = append([]string{"preferences"}, args...)
	preview := runProject(t, 0, args...)
	_, code, ok := strings.Cut(preview, "Repeat with --approve ")
	if !ok || len(strings.TrimSpace(code)) == 0 {
		t.Fatal("missing exact review code")
	}
	return append(args, "--approve", strings.TrimSpace(code))
}

func copyKey(t *testing.T) string {
	t.Helper()
	var copies struct {
		Project string `json:"project"`
		Items   []struct {
			Key string `json:"key"`
		} `json:"items"`
	}
	if json.Unmarshal([]byte(runProject(t, 0, "preferences", "portable")), &copies) != nil ||
		copies.Project != "garden" || len(copies.Items) != 1 || copies.Items[0].Key == "" {
		t.Fatal("expected a single portable copy for garden")
	}
	return copies.Items[0].Key
}

func TestPortablePreferenceRoundTrip(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--capture", "--project", "garden", "--apply")
	runProject(t, 0, "agent", "remember", "Always use integration tests")
	plan, original := previewSuggestion(t)
	if err := plan.Save(t.Context(), switchStore); err != nil {
		t.Fatal(err)
	}
	id := suggestions(t).Items[0].ID
	runProject(t, 0, "preferences", "approve", id, "1", "codex")
	const rule = "always run the integration suite"
	submitPrompt(t, "codex", repo, "For this project "+rule)
	runProject(t, 0, "preferences", "replace", id, "3", suggestions(t).Items[1].ID)
	runProject(t, 1, "preferences", "export", id, "3")
	args := approvedCopy(t, "export", id, "4")
	path := filepath.Join(home, ".cairn", ruleFile)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("preview wrote a copy")
	}
	runProject(t, 0, args...)
	runProject(t, 1, args...)
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), rule) {
		t.Fatal("missing copy", err)
	}
	for _, hidden := range []string{home, repo, id, original.ID, original.Content, "targets", "revision", "memory", "access", "binding", "repository"} {
		if strings.Contains(string(data), hidden) {
			t.Fatal("private metadata escaped into dotfiles")
		}
	}
	key := copyKey(t)
	runProject(t, 1, "preferences", "restore", key)
	other, _ := switchHome(t)
	write(t, other, ".cairn/"+ruleFile, string(data))
	runRefresh(t)
	runProject(t, 1, "preferences", "restore", key)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	if copyKey(t) != key || len(suggestions(t).Items) > 0 ||
		strings.Contains(runProject(t, 0, "agent", "search", "integration"), rule) {
		t.Fatal("automatic import of an inactive copy")
	}
	restore := approvedCopy(t, "restore", key)
	if len(suggestions(t).Items) > 0 {
		t.Fatal("preview imported a rule")
	}
	runProject(t, 0, restore...)
	runProject(t, 1, restore...)
	r := suggestions(t)
	if len(r.Items) != 1 || r.Revision != 1 {
		t.Fatal("expected one pending copy")
	}
	got := r.Items[0]
	if got.ID == id || got.Text != rule || got.Source != "cairn" || got.CorrectedBy != "codex" ||
		!got.Portable || !got.PortableCorrection || got.Memory != nil || len(got.Targets) != 0 {
		t.Fatal("incorrect source or recipients")
	}
	start := func() string { return runProject(t, 0, "agent", "session-start", "codex") }
	if strings.Contains(start(), rule) {
		t.Fatal("startup received unapproved rule")
	}
	runProject(t, 0, "preferences", "approve", got.ID, "1", "codex")
	if !strings.Contains(start(), rule) {
		t.Fatal("local approval missing")
	}
	runProject(t, 0, approvedCopy(t, "revoke", key)...)
	runProject(t, 1, "preferences", "restore", key)
	if strings.Contains(runProject(t, 0, "preferences", "portable"), rule) || !strings.Contains(start(), rule) {
		t.Fatal("revoke must only remove the library copy")
	}
}

func TestPortablePreferenceStaleApproval(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--capture", "--project", "garden", "--apply")
	submitPrompt(t, "codex", repo, "In this project always check formatting")
	id := suggestions(t).Items[0].ID
	args := approvedCopy(t, "export", id, "1")
	runProject(t, 0, args...)
	key := copyKey(t)
	runProject(t, 0, "preferences", "remove", id, "1")
	restore := approvedCopy(t, "restore", key)
	revoke := approvedCopy(t, "revoke", key)
	runProject(t, 1, "preferences", "restore", key, "--approve", revoke[len(revoke)-1])
	submitPrompt(t, "codex", repo, "In this project always document checks")
	runProject(t, 1, restore...)
	runProject(t, 1, revoke...)
	r, err := cli.ProjectPreferences(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Portable(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := p.Select(key, false)
	if err != nil {
		t.Fatal(err)
	}
	restore = approvedCopy(t, "restore", key)
	data, err := os.ReadFile(filepath.Join(home, ".cairn", ruleFile))
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, ".cairn/"+ruleFile, string(data)+"\n")
	runProject(t, 1, restore...)
	if plan.Apply(t.Context(), switchStore) == nil {
		t.Fatal("stale portable snapshot")
	}
	write(t, home, ".cairn/"+ruleFile, string(data))
	runProject(t, 0, "agent", "disconnect")
	if plan.Apply(t.Context(), switchStore) == nil {
		t.Fatal("restored without approval")
	}
	runProject(t, 1, restore...)
}

func TestPortablePreferenceChangedCheckout(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--capture", "--project", "garden", "--apply")
	submitPrompt(t, "codex", repo, "In this project always verify commits")
	r, err := cli.ProjectPreferences(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	p, err := r.Portable(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	plan, err := p.Export(r.Items[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	args := approvedCopy(t, "export", r.Items[0].ID, "1")
	t.Chdir(home)
	if err = os.Rename(repo, filepath.Join(home, "old")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "fixture")
	t.Chdir(repo)
	if plan.Apply(t.Context(), switchStore) == nil {
		t.Fatal("exported after checkout replacement")
	}
	runProject(t, 1, args...)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	runProject(t, 1, args...)
	args = approvedCopy(t, "export", r.Items[0].ID, "1")
	if err = os.Rename(filepath.Join(home, ".cairn"), filepath.Join(home, "old-library")); err != nil {
		t.Fatal(err)
	}
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	runProject(t, 1, args...)
}
