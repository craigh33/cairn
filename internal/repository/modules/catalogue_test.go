package modules_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
)

func fixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func replace(t *testing.T, name, old, newText string) {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil || !strings.Contains(string(data), old) {
		t.Fatal("missing fixture text", err)
	}
	if err = os.WriteFile(name, []byte(strings.Replace(string(data), old, newText, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFetch(t *testing.T) {
	t.Parallel()
	dir := fixture(t)
	got, err := modules.Fetch(t.Context(), dir, "", "", nil)
	if err != nil || len(got.Modules) != 3 || len(got.Modules[0].Entries) != 0 {
		t.Fatal(got, err)
	}
	if got.Modules[1].Skills != 1 || got.Modules[1].Notes != 1 || len(got.Modules[1].Entries) != 0 {
		t.Fatal("expected only manifest counts", got.Modules[1])
	}
	got, err = modules.Fetch(t.Context(), dir, "", "", []string{"onboarding", "go-standards"})
	if err != nil || got.Commit == "" || got.Ref != "" || len(got.Modules[0].Entries) != 1 ||
		len(got.Modules[1].Entries) != 2 || len(got.Modules[2].Entries) != 0 {
		t.Fatal(got, err)
	}
	if got.Modules[0].Entries[0].ID != got.Modules[1].Entries[0].ID ||
		len(got.Modules[1].Entries[1].Files) != 2 {
		t.Fatal("missing shared ID or files")
	}
	replace(t, filepath.Join(dir, "modules/onboarding/memories/decision.md"), "local", "temporary")
	next, err := modules.Fetch(t.Context(), dir, "", "", []string{"onboarding", "go-standards"})
	if err != nil || got.Commit == next.Commit {
		t.Fatal("missing folder change", err)
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()
	dir := gitFixture(t)
	if err := os.CopyFS(filepath.Join(dir, "team"), os.DirFS("testdata/legacy")); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", "team")
	git(t, dir, "commit", "-m", "add team")
	source, err := modules.Open(t.Context(), dir, "main")
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	first, err := source.Read(t.Context(), "", []string{"onboarding"})
	if err != nil || len(first.Modules[0].Entries) != 1 {
		t.Fatal(first, err)
	}
	if err = os.Rename(filepath.Join(dir, ".git"), filepath.Join(dir, "unavailable")); err != nil {
		t.Fatal(err)
	}
	if _, err = source.Read(t.Context(), "../team", nil); err == nil {
		t.Fatal("unsafe path accepted")
	}
	second, err := source.Read(t.Context(), "team", []string{"default"})
	if err != nil || first.Commit != second.Commit || len(second.Modules) != 1 || len(second.Modules[0].Entries) != 1 {
		t.Fatal(second, err)
	}
}

func TestFetchCatalogue(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ label, from, to string }{
		{"duplicate root", "modules/go-standards", "modules/onboarding"},
		{"case", "modules/go-standards", "MODULES/Onboarding"},
		{"parent case", "modules/go-standards", "Modules/go-standards"},
		{"nested", "modules/go-standards", "modules/onboarding/other"},
		{"parent", "modules/go-standards", "modules"},
		{"id", `"id": "go-standards"`, `"id": "Onboarding"`},
		{"version", `"version": 1`, `"version": 2`},
		{"duplicate key", `"version": 1`, `"version": 2, "version": 1`},
		{"escape", "modules/go-standards", "../outside"},
		{"alias", "modules/go-standards", "modules/./standards"},
		{"unknown", `"version": 1`, `"extra":1,"version":1`},
	} {
		t.Run(tc.label, func(t *testing.T) {
			t.Parallel()
			dir := fixture(t)
			replace(t, filepath.Join(dir, "cairn.modules.json"), tc.from, tc.to)
			if _, err := modules.Check(t.Context(), dir); err == nil {
				t.Fatal("accepted invalid index")
			}
		})
	}
}

func TestFetchMonorepo(t *testing.T) {
	t.Parallel()
	dir := fixture(t)
	if err := os.Rename(filepath.Join(dir, "modules/onboarding"), filepath.Join(dir, "welcome")); err != nil {
		t.Fatal(err)
	}
	replace(t, filepath.Join(dir, "cairn.modules.json"), "modules/onboarding", "welcome")
	got, err := modules.Fetch(t.Context(), filepath.Dir(dir), "", filepath.Base(dir), []string{"*"})
	if err != nil || got.Modules[0].ID != "onboarding" || got.Modules[0].Entries[0].ID != "decision" {
		t.Fatal(got, err)
	}
	if _, err = modules.Fetch(t.Context(), dir, "", "../outside", nil); err == nil {
		t.Fatal("escaped checkout")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = modules.Fetch(ctx, dir, "", "", nil); err == nil {
		t.Fatal("accepted canceled context")
	}
}

func TestCheck(t *testing.T) {
	t.Parallel()
	dir := fixture(t)
	replace(t, filepath.Join(dir, "modules/onboarding/cairn.json"), `"version": 1`, `"version": 2`)
	replace(t, filepath.Join(dir, "modules/go-standards/skills/check-migrations/SKILL.md"),
		"references/example.md", "../../../onboarding/memories/decision.md")
	got, err := modules.Check(t.Context(), dir)
	if err != nil || len(got.Modules) != 3 {
		t.Fatal(got, err)
	}
	for i, count := range []int{0, 1, 1} {
		m := got.Modules[i]
		if len(m.Entries) != count || (len(m.Warnings) > 0) != (i != 2) {
			t.Fatal(m)
		}
	}
	if got.Modules[0].Rejected != nil || len(got.Modules[1].Rejected) != 1 ||
		got.Modules[1].Rejected[0].ID != "check-migrations" {
		t.Fatal("expected one unreadable manifest and one invalid skill")
	}
}

func TestModuleSelect(t *testing.T) {
	t.Parallel()
	rejected := models.Entry{ID: "bad", Kind: models.Note, Scope: models.Scope{Project: "tools"}}
	m := modules.Module{Rejected: []models.Artifact{{Entry: rejected}}}
	if v := m.Select("one", models.ModuleSelection{Project: "app"}); len(v.Rejected) != 0 {
		t.Fatal("unrelated project blocked", v)
	}
	if v := m.Select("one", models.ModuleSelection{Project: "tools"}); !v.Rejected["bad"] {
		t.Fatal("selected rejection lost", v)
	}
	m.Rejected = []models.Artifact{{}}
	if v := m.Select("one", models.ModuleSelection{Entries: []string{"other"}}); !v.Rejected[""] {
		t.Fatal("unidentified rejection ignored", v)
	}
}

func TestCheckLegacy(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("testdata/legacy")); err != nil {
		t.Fatal(err)
	}
	got, err := modules.Check(t.Context(), dir)
	if err != nil || len(got.Modules) != 1 || got.Modules[0].ID != "default" || len(got.Modules[0].Entries) != 1 {
		t.Fatal(got, err)
	}
	if err = os.WriteFile(filepath.Join(dir, "cairn.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err = modules.Check(t.Context(), dir); err == nil {
		t.Fatal("ambiguous root")
	}
	dir = fixture(t)
	if err = os.WriteFile(filepath.Join(dir, "cairn.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err = modules.Check(t.Context(), dir); err != nil || len(got.Modules) != 3 {
		t.Fatal("index precedence", err)
	}
}

func TestCheckUnsafe(t *testing.T) {
	t.Parallel()
	dir := fixture(t)
	name := filepath.Join(dir, "modules/onboarding/memories/decision.md")
	replace(t, name, "Use", "password=sanitised")
	got, err := modules.Check(t.Context(), dir)
	if err != nil || len(got.Modules[0].Entries) != 0 || len(got.Modules[0].Warnings) != 1 {
		t.Fatal("secret", err)
	}
	if err = os.Remove(name); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(filepath.Join(dir, "modules/go-standards/memories/decision.md"), name); err != nil {
		t.Skip(err)
	}
	got, err = modules.Check(t.Context(), dir)
	if err != nil || len(got.Modules[0].Entries) != 0 || len(got.Modules[0].Warnings) != 1 {
		t.Fatal("link", err)
	}
}
