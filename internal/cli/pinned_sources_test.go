package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func pinnedCatalogue(t *testing.T, body string) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	author := privateHome(t)
	dir := filepath.Join(author, "source")
	file := noteFile(t, author, "one.md", body)
	approvedSource(t, "source", "init", dir, "--module", "rules", "--file", "shared="+file)
	sourceGit(t, dir, "init", "--template=", "-b", "main")
	sourceGit(t, dir, "add", ".")
	sourceGit(t, dir, "commit", "-m", "initial")
	return dir, sourceGit(t, dir, "rev-parse", "HEAD")
}

func TestInspectSources(t *testing.T) {
	home := privateHome(t)
	t.Setenv("PATH", t.TempDir())
	ref := strings.Repeat("a", 40)
	checkout := filepath.Join(home, "checkout")
	declaration := `{"version":2,"entries":[],"plugins":[
 {"id":"docs","repo":"git@example.invalid:team/docs","ref":"` + ref + `","modules":[{"id":"rules","enabled":true,"entries":["one"],"providers":["codex"]},{"id":"off","enabled":false}]},
 {"id":"old","repo":"https://example.invalid/other/repo","ref":"main","modules":[{"id":"rules","enabled":true}]}]}`
	write(t, checkout, ".cairn/cairn.json", declaration)
	got := execute(t, testStore, 0, "source", "review", "--from", checkout)
	for _, want := range []string{"Host  example.invalid", "Ref  " + ref, "Intended agents  codex", "Entries  one", "Destination  Current library", "Disabled", "full commit"} {
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	reviews, err := cli.InspectSources(t.Context(), checkout)
	if err != nil || len(reviews) != 3 || reviews[0].Code == "" || reviews[1].Code != "" || reviews[2].Code != "" {
		t.Fatal(reviews, err)
	}
	requireNoSetupFiles(t, home, ".cairn", ".local")
	execute(t, testStore, 1, "source", "review", "docs/off", "--from", checkout, "--fetch", reviews[0].Code)
	write(t, checkout, ".cairn/cairn.json", strings.Replace(declaration, ref, strings.Repeat("b", 40), 1))
	execute(t, testStore, 1, "source", "review", "docs/rules", "--from", checkout, "--fetch", reviews[0].Code)
	requireNoSetupFiles(t, home, ".cairn", ".local")
	checkFile(
		t,
		filepath.Join(checkout, ".cairn/cairn.json"),
		strings.Replace(declaration, ref, strings.Repeat("b", 40), 1),
	)
}

func TestPinnedSources(t *testing.T) {
	one, first := pinnedCatalogue(t, "First team")
	two, second := pinnedCatalogue(t, "Second team")
	var previous string
	for _, order := range [][]string{{"b", "a"}, {"a", "b"}} {
		home := privateHome(t)
		for _, alias := range order {
			dir := map[string]string{"a": one, "b": two}[alias]
			approvedSource(
				t,
				"source",
				"add",
				dir,
				"--as",
				alias,
				"--module",
				"rules",
				"--to",
				"claude",
				"--entry",
				"shared",
			)
		}
		target := filepath.Join(home, "share")
		out := execute(
			t,
			testStore,
			0,
			"config",
			"export",
			target,
			"--pin-for-sharing",
			"--module",
			"b/rules,a/rules",
			"--apply",
		)
		raw, err := os.ReadFile(filepath.Join(target, "cairn.json"))
		if err != nil || !strings.Contains(out, "confidential") || !strings.Contains(string(raw), first) ||
			!strings.Contains(string(raw), second) ||
			strings.Contains(string(raw), "First team") ||
			strings.Contains(string(raw), home) {
			t.Fatal("invalid sharing export", out, err)
		}
		if previous != "" && string(raw) != previous {
			t.Fatal("machine-dependent declaration")
		}
		previous = string(raw)
	}
	home := privateHome(t)
	checkout := filepath.Join(home, "clone")
	write(t, checkout, ".cairn/cairn.json", previous)
	execute(t, testStore, 0, "sync")
	for _, key := range []string{"a/rules", "b/rules"} {
		var review cli.SourceReview
		data := execute(t, testStore, 0, "source", "review", key, "--from", checkout, "--json")
		if json.Unmarshal([]byte(data), &review) != nil || review.Code == "" {
			t.Fatal(data)
		}
		folder := map[string]string{"a/rules": one, "b/rules": two}[key]
		args := []string{"source", "review", key, "--from", checkout, "--fetch", review.Code, "--folder", folder}
		pending := reviewedSource(t, args...)
		execute(t, testStore, 1, "memory", "show", key+"/shared")
		execute(t, testStore, 0, pending...)
		execute(t, testStore, 1, pending...)
	}
	if strings.TrimSpace(sourceSession(t)) != "{}" {
		t.Fatal("restored an agent approval")
	}
	for key, want := range map[string]string{"a/rules/shared": "First team", "b/rules/shared": "Second team"} {
		if got := execute(t, testStore, 0, "memory", "show", key); !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	active := filepath.Join(home, ".cairn/cairn.json")
	before, err := os.ReadFile(active)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir())
	execute(t, testStore, 0, "sync")
	if got := sourceSession(t); !strings.Contains(got, "First team") || !strings.Contains(got, "Second team") {
		t.Fatal("offline startup lost the approved pins", got)
	}
	checkFile(t, active, string(before))
	checkFile(t, filepath.Join(checkout, ".cairn/cairn.json"), previous)
}

func TestPinnedRestrictions(t *testing.T) {
	repo, pin := pinnedCatalogue(t, "Only reviewed content")
	home := privateHome(t)
	target := filepath.Join(home, "team")
	module := models.ModuleSelection{ID: "rules", Enabled: true, Entries: []string{"shared"}}
	plugin := models.Plugin{ID: "work", Repo: "local:work", Ref: pin, Modules: []models.ModuleSelection{module}}
	command := func() []string {
		t.Helper()
		raw, err := json.Marshal(
			models.Manifest{Version: 2, Entries: []models.Entry{}, Plugins: []models.Plugin{plugin}},
		)
		if err != nil {
			t.Fatal(err)
		}
		write(t, target, "cairn.json", string(raw))
		reviews, e := cli.InspectSources(t.Context(), target)
		if e != nil || len(reviews) != 1 || reviews[0].Code == "" {
			t.Fatal(reviews, e)
		}
		return []string{
			"source",
			"review",
			reviews[0].Key,
			"--from",
			target,
			"--fetch",
			reviews[0].Code,
			"--folder",
			repo,
		}
	}
	execute(t, testStore, 0, "sync")
	args := command()
	approved := reviewedSource(t, args...)
	plugin.Modules[0].Entries = nil
	command()
	execute(t, testStore, 1, approved...)
	plugin.Modules[0].Entries = []string{"shared", "missing"}
	execute(t, testStore, 1, command()...)
	plugin.Modules[0] = module
	plugin.Ref = strings.Repeat("f", 40)
	execute(t, testStore, 1, command()...)
	sourceGit(t, repo, "tag", "-a", "marker", "-m", "not a commit")
	plugin.Ref = sourceGit(t, repo, "rev-parse", "marker")
	execute(t, testStore, 1, command()...)
	plugin.Ref = pin
	command()
	if err := os.Rename(repo, repo+"-offline"); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 1, approved...)
	execute(t, testStore, 1, "memory", "show", "work/rules/shared")
	if err := os.Rename(repo+"-offline", repo); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, approved...)
	plugin.Modules[0].Providers = []string{"codex"}
	raw, err := json.Marshal(models.Manifest{Version: 2, Entries: []models.Entry{}, Plugins: []models.Plugin{plugin}})
	if err != nil {
		t.Fatal(err)
	}
	write(t, target, "cairn.json", string(raw))
	reviews, err := cli.InspectSources(t.Context(), target)
	if err != nil || len(reviews) != 1 || reviews[0].Code != "" || reviews[0].Blocked == "" {
		t.Fatal("existing module could be enlarged", err)
	}
}
