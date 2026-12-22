package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestModuleSharing(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "onboarding,go-standards", "--skills")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	change := cli.ModuleChange{Action: "share", Key: "team/go-standards", Providers: []string{"codex"}}
	plan, err := change.Review(t.Context(), prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"team/go-standards/decision", "Skill installation is on", "check-migrations"} {
		if !strings.Contains(plan.Summary(), want) {
			t.Fatalf("missing %s in %s", want, plan.Summary())
		}
	}
	if strings.Contains(portableStart(t, "codex", startEvent), "team/") {
		t.Fatal("preview changed access")
	}
	tampered := plan
	tampered.Providers = []string{"claude"}
	if err = tampered.Apply(t.Context(), testStore); err == nil {
		t.Fatal("accepted unreviewed recipients")
	}
	if err = plan.Apply(t.Context(), testStore); err != nil {
		t.Fatal(err)
	}
	got := portableStart(t, "codex", startEvent)
	if !strings.Contains(got, "team/go-standards/decision") || strings.Contains(got, "team/onboarding") {
		t.Fatal(got)
	}
	change.Providers = nil
	plan, err = change.Review(t.Context(), prefs, testStore)
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.Context(), testStore); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(portableStart(t, "codex", startEvent), "team/") {
		t.Fatal("revoked memory still available")
	}
}

func TestModuleRollbackScope(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/legacy")); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "filters", "codex", "--only-project", "@personal", "--apply")
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "default", "--to", "codex")
	const entry = "team/default/decision"
	if !strings.Contains(portableStart(t, "codex", startEvent), entry) {
		t.Fatal("missing initial personal note")
	}
	manifest, err := os.ReadFile(filepath.Join(dir, ".cairn/cairn.json"))
	if err != nil {
		t.Fatal(err)
	}
	moved := strings.Replace(string(manifest), `"scope": {}`, `"scope": {"project":"garden"}`, 1)
	write(t, dir, ".cairn/cairn.json", moved)
	runRefresh(t)
	approvedSource(t, "module", "accept", entry)
	approvedSource(t, "module", "correct", entry, "--text", "Garden decision")
	execute(t, testStore, 1, "module", "rollback", "team/default")
	if got := portableStart(t, "codex", startEvent); strings.Contains(got, "Garden decision") {
		t.Fatal("published a project correction as a personal note")
	}
	saved := execute(t, testStore, 0, "memory", "list", "--project", "garden")
	if !strings.Contains(saved, "Garden decision") {
		t.Fatal("lost project correction")
	}
}

func TestModuleListInvalidManifest(t *testing.T) {
	home := privateHome(t)
	write(t, home, ".cairn/cairn.json", "{")
	if got := execute(t, testStore, 1, "module", "list", "--json"); got != "" {
		t.Fatal("unexpected output", got)
	}
}

func TestModuleAcceptShowsRestrictions(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "source", "add", dir, "--module", "review-skills", "--skills")
	const name = "modules/review-skills/cairn.json"
	manifest, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	change := `"scope": {"project":"garden","directory":"db"}, "targets":["codex"], "activation":"manual"`
	write(t, dir, name, strings.Replace(string(manifest), `"scope": {}`, change, 1))
	runRefresh(t)
	review := execute(t, testStore, 0, "module", "accept", "team/review-skills/review-pr")
	details := []string{
		"personal",
		"projects/garden/db",
		"cairn/agent-skills",
		`targets ["codex"]`,
		`activation "manual"`,
	}
	for _, detail := range details {
		if !strings.Contains(review, detail) {
			t.Fatal("missing", detail, review)
		}
	}
}

func TestModuleCommand(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "author")
	file := noteFile(t, home, "recipe.md", "Initial recipe")
	publish := []string{"source", "init", dir, "--module", "team", "--file", "recipe=" + file}
	approvedSource(t, publish...)
	add := []string{"source", "add", dir, "--module", "team"}
	approvedSource(t, add...)
	const module = "author/team"
	const entry = "author/team/recipe"
	review := execute(t, testStore, 0, "module", "correct", entry, "--text", "Personal recipe")
	if !strings.Contains(review, "Approved agents may receive this correction") {
		t.Fatal(review)
	}
	approvedSource(t, "module", "correct", entry, "--text", "Personal recipe")
	approvedSource(t, add...)
	if got := execute(
		t,
		testStore,
		0,
		"memory",
		"search",
		"recipe",
	); !strings.Contains(got, entry) ||
		!strings.Contains(got, "Personal recipe") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "disable", module)
	if got := execute(t, testStore, 0, "memory", "list"); strings.Contains(got, entry) {
		t.Fatal("disabled module visible")
	}
	approvedSource(t, "module", "enable", module)
	write(t, home, "recipe.md", "New recipe")
	approvedSource(t, publish...)
	execute(t, testStore, 0, "sync")
	review = execute(t, testStore, 0, "module", "keep", entry)
	for _, version := range []string{"Initial recipe", "Personal recipe", "New recipe"} {
		if !strings.Contains(review, version) {
			t.Fatal(review)
		}
	}
	approvedSource(t, "module", "keep", entry)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", entry); !strings.Contains(got, "Personal recipe") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "copy", entry)
	approvedSource(t, "module", "remove", module)
	got := execute(t, testStore, 0, "memory", "list")
	if strings.Contains(got, entry) || !strings.Contains(got, "Personal recipe") {
		t.Fatal(got)
	}
	approvedSource(t, add...)
	if got = execute(t, testStore, 0, "memory", "show", entry); !strings.Contains(got, "New recipe") {
		t.Fatal(got)
	}
}
