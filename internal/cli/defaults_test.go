package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func defaultsCLI(t *testing.T, want int, args ...string) string {
	t.Helper()
	return runProject(t, want, append([]string{"preferences", "defaults"}, args...)...)
}

func listDefaults(t *testing.T) cli.DefaultReview {
	t.Helper()
	var d cli.DefaultReview
	if err := json.Unmarshal([]byte(defaultsCLI(t, 0, "list")), &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func approveDefault(t *testing.T, args ...string) {
	t.Helper()
	preview := defaultsCLI(t, 0, args...)
	_, approval, found := strings.Cut(preview, "--approve ")
	if !found {
		t.Fatal("expected approval preview", preview)
	}
	defaultsCLI(t, 0, append(args, "--approve", strings.TrimSpace(approval))...)
}

func seedDefault(t *testing.T, plain string) (string, string, string) {
	t.Helper()
	home, repo := switchHome(t)
	t.Chdir(home)
	preview := defaultsCLI(t, 0, "add", plain)
	if !strings.Contains(preview, plain) || len(listDefaults(t).Items) != 0 {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "state", "cairn")); !os.IsNotExist(err) {
		t.Fatal("preview wrote private state")
	}
	approveDefault(t, "add", plain)
	d := listDefaults(t)
	if len(d.Items) != 1 || d.Project != "" || d.Items[0].Text != plain {
		t.Fatal(d)
	}
	id := d.Items[0].ID
	defaultsCLI(t, 1, "use", id, "codex")
	t.Chdir(repo)
	return home, repo, id
}

func TestPersonalDefaultDelivery(t *testing.T) {
	const plain = "Always report test results."
	const exception = "Always include the coverage delta."
	home, repo, id := seedDefault(t, plain)
	for _, tool := range []string{"codex", "claude"} {
		runProject(t, 0, "switch", tool, "--on-start", "--apply")
	}
	session := func(tool string) string { return runProject(t, 0, "agent", "session-start", tool) }
	if strings.Contains(session("codex"), plain) {
		t.Fatal("implicit grant")
	}
	approveDefault(t, "use", id, "codex")
	if !strings.Contains(session("codex"), plain) || strings.Contains(session("claude"), plain) {
		t.Fatal("wrong recipient")
	}
	other := filepath.Join(home, "other")
	write(t, other, ".git/HEAD", "fixture")
	t.Chdir(other)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply", "--project", "garden")
	if strings.Contains(session("codex"), plain) || len(listDefaults(t).Items[0].Targets) > 0 {
		t.Fatal("matching project label leaked approval")
	}
	approveDefault(t, "use", id, "codex", exception)
	if output := session("codex"); !strings.Contains(output, exception) || strings.Contains(output, plain) {
		t.Fatal(output)
	}
	t.Chdir(repo)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if got := defaultsCLI(t, 0, "list"); strings.Contains(got, exception) || strings.Contains(got, home) {
		t.Fatal(got)
	}
	if got := session("codex"); !strings.Contains(got, plain) || strings.Contains(got, exception) {
		t.Fatal(got)
	}
	runProject(t, 0, "agent", "disconnect")
	if len(listDefaults(t).Items[0].Targets) != 1 {
		t.Fatal("paused approval invisible")
	}
	approveDefault(t, "off", id)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	if strings.Contains(session("codex"), plain) {
		t.Fatal("off ignored")
	}
	t.Chdir(other)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply", "--project", "garden")
	if !strings.Contains(session("codex"), exception) {
		t.Fatal("exception lost")
	}
	approveDefault(t, "edit", id, "Prefer short titles.")
	if strings.Contains(session("codex"), "Prefer short") || strings.Contains(session("codex"), exception) {
		t.Fatal("edit kept approvals")
	}
	approveDefault(t, "remove", id)
	if len(listDefaults(t).Items) != 0 {
		t.Fatal("removed entry still visible")
	}
}

func TestPersonalDefaultApproval(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	defaultsCLI(t, 1, "add", "Always use password=synthetic")
	approveDefault(t, "add", "Describe the test plan.")
	review, err := cli.PersonalDefaults(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	id := review.Items[0].ID
	defaultsCLI(t, 1, "use", id, "claude")
	request := []string{"use", id, "codex"}
	_, token, _ := strings.Cut(defaultsCLI(t, 0, request...), "--approve ")
	defaultsCLI(t, 1, "use", id, "codex", "Different wording", "--approve", strings.TrimSpace(token))
	decision, err := review.Plan("use", id, "", []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	approveDefault(t, "edit", id, "Use only short paragraphs.")
	if decision.Apply(t.Context(), switchStore) == nil {
		t.Fatal("accepted stale rule")
	}
	defaultsCLI(t, 1, append(request, "--approve", strings.TrimSpace(token))...)
	now, err := cli.PersonalDefaults(t.Context(), switchStore)
	if err != nil {
		t.Fatal(err)
	}
	decision, err = now.Plan("use", id, "", []string{"codex"})
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "agent", "disconnect")
	if decision.Apply(t.Context(), switchStore) == nil {
		t.Fatal("lost approval")
	}
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	t.Chdir(home)
	if err = os.Rename(repo, filepath.Join(home, "moved")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "other")
	t.Chdir(repo)
	if decision.Apply(t.Context(), switchStore) == nil {
		t.Fatal("checkout was replaced")
	}
}

func TestDefaultReplacementCheckout(t *testing.T) {
	const text = "Always check formatting."
	home, repo, id := seedDefault(t, text)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	defaultsCLI(t, 1, "use", id, "codex", "   ")
	defaultsCLI(t, 1, "use", id, "codex", "")
	approveDefault(t, "use", id, "codex")
	args := []string{"use", id, "codex", "Prefer a short title."}
	_, approval, _ := strings.Cut(defaultsCLI(t, 0, args...), "--approve ")
	if err := os.Rename(filepath.Join(repo, ".git"), filepath.Join(home, "old-git")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "new metadata")
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	defaultsCLI(t, 1, append(args, "--approve", strings.TrimSpace(approval))...)
	if len(listDefaults(t).Items[0].Targets) != 0 {
		t.Fatal("replaced Git metadata inherited consent")
	}
	approveDefault(t, "use", id, "codex")
	_, approval, _ = strings.Cut(defaultsCLI(t, 0, args...), "--approve ")
	t.Chdir(home)
	if err := os.Rename(repo, filepath.Join(home, "original")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "new checkout")
	t.Chdir(repo)
	defaultsCLI(t, 1, append(args, "--approve", strings.TrimSpace(approval))...)
	if out := runProject(
		t,
		0,
		"agent",
		"session-start",
		"codex",
	); strings.Contains(out, text) ||
		len(listDefaults(t).Items[0].Targets) != 0 {
		t.Fatal("replacement inherited consent", out)
	}
}
