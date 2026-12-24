package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestInspectSource(t *testing.T) {
	home := privateHome(t)
	t.Setenv("PATH", t.TempDir())
	const manifest = `{"version":2,"entries":[],"plugins":[{
		"id":"work","repo":"https://example.invalid/org/catalogue.git","path":"docs","ref":"main",
		"modules":[{"id":"rules","enabled":true,"project":"garden","entries":["keep"],"providers":["codex"],"skills":true}]
	}]}`
	write(t, home, ".cairn/cairn.json", manifest)
	const key = "work/rules"
	text := execute(t, testStore, 0, "source", "review", key)
	for _, want := range []string{key, "Host  example.invalid", "Ref  main", "Path  docs", "Project  garden",
		"Entries  keep", "Intended agents  codex", "Skills  on", "--fetch"} {
		if !strings.Contains(text, want) {
			t.Fatal("missing saved choice", want)
		}
	}
	var saved cli.SourceReview
	raw := execute(t, testStore, 0, "source", "review", key, "--json")
	if json.Unmarshal([]byte(raw), &saved) != nil || saved.Code == "" || saved.Local || strings.Contains(raw, home) {
		t.Fatal("expected a portable host review")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(prefs.Config.Database); !os.IsNotExist(err) {
		t.Fatal("host review created a database")
	}
	write(t, home, ".cairn/cairn.json", strings.Replace(manifest, "example.invalid", "another.invalid", 1))
	execute(t, testStore, 1, "source", "review", key, "--fetch", saved.Code)
	_, err = cli.PrepareSource(t.Context(), prefs, testStore, saved.Options(""))
	if err == nil || !strings.Contains(err.Error(), "saved source changed") {
		t.Fatal("expected stale declaration rejection before attempting Git", err)
	}
}

func TestSourceReview(t *testing.T) {
	author := privateHome(t)
	dir := filepath.Join(author, "catalogue")
	file := noteFile(t, author, "one.md", "Initial rule")
	publish := []string{"source", "init", dir, "--module", "rules", "--file", "one=" + file}
	approvedSource(t, publish...)
	home := privateHome(t)
	const manifest = `{"version":2,"entries":[],"plugins":[{"id":"work","repo":"local:work",
		"modules":[{"id":"rules","enabled":true,"providers":["claude"]}]}]}`
	write(t, home, ".cairn/cairn.json", manifest)
	execute(t, testStore, 0, "sync")
	saved, err := cli.InspectSource(t.Context(), "work/rules")
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"source", "review", saved.Key, "--fetch", saved.Code, "--folder", dir}
	stale := reviewedSource(t, args...)
	write(t, author, "one.md", "Current rule")
	approvedSource(t, publish...)
	execute(t, testStore, 1, stale...)
	if !strings.Contains(execute(t, testStore, 0, "module", "list"), "review source") {
		t.Fatal("stale revision created a grant")
	}
	approvedSource(t, append(args, "--review-revisions")...)
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, "Review each memory revision") {
		t.Fatal("missing private policy", got)
	}
	checkFile(t, filepath.Join(home, ".cairn/cairn.json"), manifest)
	if !strings.Contains(execute(t, testStore, 0, "memory", "show", "work/rules/one"), "Current rule") {
		t.Fatal("missing reviewed source")
	}
}
