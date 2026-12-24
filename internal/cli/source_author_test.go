package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceAuthorCommands(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "migration.md", "Add columns first")
	projectSkill(t, home, "exports", "review", "")
	args := []string{
		"source",
		"init",
		dir,
		"--module",
		"migration",
		"--file",
		file,
		"--bundle",
		filepath.Join(home, "exports/review"),
	}
	preview := runProject(t, 0, args...)
	if !strings.Contains(preview, "Add columns first") || !strings.Contains(preview, "review") {
		t.Fatal(preview)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("preview wrote a file")
	}
	redacted := runProject(t, 0, append(args, "--json")...)
	var draft struct {
		Approval string `json:"approval"`
	}
	if json.Unmarshal([]byte(redacted), &draft) != nil || draft.Approval == "" ||
		strings.Contains(redacted, "Add columns first") {
		t.Fatal(redacted)
	}
	runProject(t, 0, append(args, "--approve", draft.Approval)...)
	report := runProject(t, 0, "source", "check", dir, "--repo", "acme/team")
	if !strings.Contains(report, "memories 1 · skills 1") ||
		!strings.Contains(report, "cairn source add acme/team --as team --module migration") ||
		strings.Contains(report, "Add columns first") {
		t.Fatal(report)
	}
	report = runProject(t, 0, "source", "check", home, "--path", "team", "--repo", "acme/mono", "--ref", "v1")
	if !strings.Contains(report, "team/modules/migration/cairn.json") ||
		!strings.Contains(report, "--ref v1 --path team") {
		t.Fatal(report)
	}
	runProject(t, 1, "source", "check", home, "--path", "../outside")
	write(t, home, "migration.md", "Updated")
	runProject(t, 1, append(args, "--approve", draft.Approval)...)
	write(t, home, "migration.md", "password=sanitised")
	runProject(t, 1, args...)
}

func TestPublish(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "source")
	file := noteFile(t, home, "checks.md", "Check the old behaviour")
	create := []string{"source", "init", dir, "--module", "review", "--file", "checks=" + file}
	approvedSource(t, create...)
	const name = "modules/review/memories/checks.md"
	write(t, dir, name, "Retry an upload")
	repair := []string{"source", "init", dir, "--module", "review", "--repair"}
	preview := runProject(t, 0, repair...)
	if strings.Count(preview, "Retry an upload") != 1 || !strings.Contains(preview, "checks r1") ||
		!strings.Contains(preview, "checks r2") || strings.Contains(preview, "Previous memories") {
		t.Fatal(preview)
	}
	stale := reviewedSource(t, repair...)
	write(t, dir, name, "Retry only once")
	runProject(t, 1, stale...)
	approvedSource(t, repair...)
	replace := runProject(t, 0, create...)
	if !strings.Contains(replace, "Retry only once") || !strings.Contains(replace, "Check the old behaviour") {
		t.Fatal(replace)
	}
}

func TestSourceCheckExample(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	report := execute(t, testStore, 0, "source", "check", ".")
	_, rest, ok := strings.Cut(report, "cairn source add ")
	command, _, _ := strings.Cut(rest, "\n")
	if !ok || !strings.Contains(command, "--module onboarding,go-standards,review-skills") ||
		!strings.Contains(command, "--skills") {
		t.Fatal(report)
	}
	args := append([]string{"source", "add"}, strings.Fields(command)...)
	approvedSource(t, args...)
	write(t, dir, "modules/onboarding/memories/decision.md", "password=sanitised")
	result := execute(t, testStore, 1, "source", "check", ".", "--json")
	if !json.Valid([]byte(result)) || !strings.Contains(result, "decision.md") ||
		strings.Contains(result, "sanitised") {
		t.Fatal(result)
	}
}
