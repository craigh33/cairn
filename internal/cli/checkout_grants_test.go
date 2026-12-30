package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func replaceCheckout(t *testing.T, home, repo string) {
	t.Helper()
	t.Chdir(home)
	if err := os.Rename(repo, filepath.Join(home, "old-garden")); err != nil {
		t.Fatal(err)
	}
	write(t, repo, ".git/HEAD", "fixture")
	t.Chdir(repo)
}

func requireGrantOff(t *testing.T, repo string) {
	t.Helper()
	if setup := projectStatus(t); setup.Granted || setup.Access {
		t.Fatal("unexpected checkout grant")
	}
	runProject(t, 1, "agent", "search", "private")
	runProject(t, 1, "agent", "remember", "Private note")
	runProject(t, 1, "agent", "handoff")
	runProject(t, 1, "preferences", "list")
	if out := runProject(t, 0, "agent", "session-start", "codex"); out != "" {
		t.Fatal("startup ran without approval")
	}
	if out := submitPrompt(t, "codex", repo, "For this repo, always report test results."); out != "" {
		t.Fatal("capture ran without approval")
	}
}

func TestGrantReplacementCheckout(t *testing.T) {
	home, repo := gravityHome(t, "claude,codex,antigravity")
	for _, tool := range []string{"codex", "claude", gravity} {
		runProject(t, 0, "switch", tool, "--capture", "--apply")
	}
	handoffCommand(t, switchStore, "wrap-up", "0", "Private handoff")
	submitPrompt(t, "codex", repo, "For this repo, always run tests.")
	review, err := cli.ProjectPreferences(t.Context(), switchStore)
	if err != nil || len(review.Items) != 1 {
		t.Fatal("missing pending suggestion", err)
	}
	write(t, repo, ".git/HEAD", "ref: refs/heads/other")
	write(t, repo, "new.md", "changed")
	if !strings.Contains(runProject(t, 0, "agent", "handoff"), "Private handoff") {
		t.Fatal("edits or branch switch invalidated the grant")
	}
	replaceCheckout(t, home, repo)
	requireGrantOff(t, repo)
	for _, action := range []string{"capture", "session-start"} {
		if got := gravityHook(t, action, repo, nil); got != "{}" {
			t.Fatal("Antigravity inherited approval")
		}
	}
	runProject(t, 0, "switch", "codex", "--apply")
	requireGrantOff(t, repo)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply")
	setup := projectStatus(t)
	if !setup.Access || !setup.Agents[0].Startup || setup.Agents[0].Capture ||
		setup.Agents[1].Startup || setup.Agents[2].Startup || len(suggestions(t).Items) != 1 {
		t.Fatal("reapproval restored unrelated permissions")
	}
	if review.Decide(t.Context(), switchStore, review.Items[0].ID, "approve", "codex") == nil {
		t.Fatal("accepted a preference approval from the previous checkout")
	}
}

func TestGrantStorage(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	runProject(t, 0, "switch", "claude", "--capture", "--apply")
	handoffCommand(t, switchStore, "wrap-up", "0", "Private handoff")
	submitPrompt(t, "codex", repo, "For this repo, always run tests.")
	other := filepath.Join(home, "second-private.sqlite")
	t.Setenv("CAIRN_DATABASE", other)
	requireGrantOff(t, repo)
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatal("agent touched unapproved storage")
	}
	runProject(t, 0, "switch", "claude", "--on-start", "--apply")
	files, err := filepath.Glob(filepath.Join(home, ".local", "state", "cairn", "recall", "*"))
	if err != nil || len(files) != 3 {
		t.Fatal("missing private receipt", err)
	}
	for _, file := range files {
		data, readErr := os.ReadFile(file)
		if readErr != nil || strings.Contains(string(data), filepath.Base(other)) {
			t.Fatal("unexpected storage details in local receipt", readErr)
		}
	}
	if status := projectStatus(t); status.Agents[0].Startup || !status.Agents[1].Startup || status.Agents[1].Capture {
		t.Fatal("wrong startup approvals for new storage")
	}
	t.Setenv("CAIRN_DATABASE", "")
	requireGrantOff(t, repo)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if r := suggestions(t); len(r.Items) != 1 || len(r.Available) != 0 {
		t.Fatal("reconnecting revived hooks or lost project preferences")
	}
	if !strings.Contains(runProject(t, 0, "agent", "handoff"), "Private handoff") {
		t.Fatal("lost original handoff")
	}
}

func TestGrantLegacyReceipts(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--capture", "--apply")
	project := projectStatus(t).Project
	handoffCommand(t, switchStore, "wrap-up", "0", "Private handoff")
	submitPrompt(t, "codex", repo, "For this repo, always run tests.")
	folder := filepath.Join(home, ".local", "state", "cairn", "recall")
	files, err := filepath.Glob(filepath.Join(folder, "*.txt"))
	if err != nil || len(files) != 1 {
		t.Fatal("missing private receipt", err)
	}
	legacy := project + "\x00" + repo + "\x00" + filepath.Join(home, ".cairn")
	name := filepath.Base(files[0])
	write(t, folder, name, legacy)
	write(t, folder, name+".codex", legacy+"\x00capture")
	requireGrantOff(t, repo)
	runProject(t, 0, "switch", "codex", "--with-memory")
	requireGrantOff(t, repo)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	if r := suggestions(t); len(r.Items) != 1 || len(r.Available) != 0 {
		t.Fatal("legacy reapproval lost the suggestion or restored capture")
	}
	if !strings.Contains(runProject(t, 0, "agent", "handoff"), "Private handoff") {
		t.Fatal("legacy reapproval lost the handoff")
	}
}

func TestGrantRelativeStorage(t *testing.T) {
	for _, key := range []string{"CAIRN_DATABASE", "CAIRN_ROOT"} {
		t.Run(key, func(t *testing.T) {
			_, repo := switchHome(t)
			sub := filepath.Join(repo, "sub")
			if key == "CAIRN_ROOT" {
				for _, base := range []string{repo, sub} {
					write(t, base, "library/settings.toml", "version=1\nproviders=['codex']\n")
				}
				t.Setenv(key, "library")
			} else {
				write(t, sub, "file.txt", "fixture")
				t.Setenv(key, "notes.sqlite")
			}
			runProject(t, 0, "switch", "codex", "--capture", "--apply")
			runProject(t, 0, "agent", "remember", "Private decision")
			t.Chdir(sub)
			requireGrantOff(t, repo)
			if _, err := os.Stat(filepath.Join(sub, "notes.sqlite")); !os.IsNotExist(err) {
				t.Fatal("unexpected database in the subdirectory")
			}
			t.Chdir(repo)
			if !projectStatus(t).Access {
				t.Fatal("original storage lost its grant")
			}
		})
	}
}

func TestGrantPreviewDrift(t *testing.T) {
	for _, change := range []string{"checkout", "database"} {
		t.Run(change, func(t *testing.T) {
			home, repo := switchHome(t)
			opts := cli.SwitchOptions{Tool: "codex", Capture: true}
			plan, err := cli.PrepareSwitch(t.Context(), opts, switchStore)
			if err != nil {
				t.Fatal(err)
			}
			if change == "checkout" {
				replaceCheckout(t, home, repo)
			} else {
				t.Setenv("CAIRN_DATABASE", filepath.Join(home, "second-private.sqlite"))
			}
			if plan.Apply() == nil {
				t.Fatal("stale approval accepted")
			}
			if _, err = os.Stat(filepath.Join(repo, ".agents")); !os.IsNotExist(err) {
				t.Fatal("stale approval wrote a skill")
			}
			requireGrantOff(t, repo)
		})
	}
}
