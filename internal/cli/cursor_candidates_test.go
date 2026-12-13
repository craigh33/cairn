package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestCursorCandidateScopes(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	const native = ".cursor/skills/review-summary/"
	const shared = ".agents/skills/review-summary/"
	for _, base := range []string{home, repo} {
		fixture(t, base, "cursor/skills/review-summary/SKILL.md", native+"SKILL.md")
		fixture(t, base, "cursor/skills/review-summary/references/checklist.md", native+"references/checklist.md")
		write(t, base, shared+"SKILL.md", "---\nname: review-summary\ndescription: Shared review\n---\nReview.")
		script := shared + "scripts/check.sh"
		write(t, base, script, "#!/bin/sh\ntouch '"+filepath.Join(base, "ran")+"'\n")
		if err := os.Chmod(filepath.Join(base, script), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	opts := []string{"--from", "cursor", "--cursor-skill-candidates"}
	personal := scan(t, opts)
	project := scan(t, append(opts, "--repo", repo, "--project", "demo"))
	checkModes(t, personal, []string{"manual", ""})
	checkModes(t, project, []string{"manual", ""})
	if personal[0].Scope.Project != "" || project[0].Scope.Project != "demo" || personal[0].ID == project[0].ID {
		t.Fatal("scope lost")
	}
	if len(project[0].Files) != 2 || len(project[1].Files) != 2 ||
		!strings.Contains(strings.Join(project[1].Warnings, " "), "Competing") {
		t.Fatal("expected both bundles and a conflict")
	}
	if _, err := service.Select(personal, []string{personal[0].ID}); err == nil {
		t.Fatal("selected personal candidate")
	}
	if _, err := service.Select(project, []string{project[1].ID}); err == nil {
		t.Fatal("selected shared candidate")
	}
	transfer(t, 1, "import", "--from", "cursor", "--cursor-skill-candidates", "--root", t.TempDir(), personal[0].ID)
	transfer(t, 1, "scan", "--from", "kiro", "--cursor-skill-candidates")
	if len(scan(t, []string{"--from", "cursor", "--repo", repo, "--project", "demo"})) != 1 {
		t.Fatal("default scan widened")
	}
	for _, base := range []string{home, repo} {
		if _, err := os.Stat(filepath.Join(base, "ran")); !os.IsNotExist(err) {
			t.Fatal("script ran")
		}
	}
}

func TestCursorCandidateAliases(t *testing.T) {
	t.Parallel()
	const native = ".cursor/skills"
	const shared = ".agents/skills"
	for _, tc := range []struct{ real, alias string }{{native, shared}, {shared, native}} {
		t.Run(tc.real, func(t *testing.T) {
			t.Parallel()
			repo := t.TempDir()
			write(t, repo, tc.real+"/review/SKILL.md", "---\nname: review\ndescription: Review\n---\nReview.")
			dir := filepath.Join(repo, tc.alias)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink("../../"+tc.real+"/review", filepath.Join(dir, "review")); err != nil {
				t.Fatal(err)
			}
			args := []string{"--from", "cursor", "--repo", repo, "--project", "demo", "--cursor-skill-candidates"}
			docs := scan(t, args)
			if len(docs) != 1 || docs[0].Extensions["native.path"] != tc.real+"/review" ||
				!strings.Contains(strings.Join(docs[0].Warnings, " "), tc.alias+"/review") {
				t.Fatal(docs)
			}
			if err := os.Symlink("../../outside", filepath.Join(dir, "outside")); err != nil {
				t.Fatal(err)
			}
			transfer(t, 1, append([]string{"scan"}, args...)...)
		})
	}
}
