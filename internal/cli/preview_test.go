package cli_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/kiro"
)

func TestCursorSkillPreview(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	const skill = "skills/review-summary/"
	for _, filename := range []string{"SKILL.md", "references/checklist.md"} {
		fixture(t, repo, "cursor/"+skill+filename, ".cursor/"+skill+filename)
	}
	id := importOne(t, repo, root, "cursor", "cli")
	args := []string{"--root", root, "--to", "cursor", "--project", "demo", "--output", dest, id}
	preview := transfer(t, 0, append([]string{"diff"}, args...)...)
	if !strings.Contains(preview, "disable-model-invocation: true") ||
		!strings.Contains(preview, "references/checklist.md") {
		t.Fatal(preview)
	}
	transfer(t, 1, append([]string{"apply"}, args...)...)
	write(t, root, "projects/demo/"+skill+"SKILL.md", "---\nname: review-summary\ndescription: Changed\n---\nTest.")
	transfer(t, 1, append([]string{"diff"}, args...)...)
	if entries, err := os.ReadDir(dest); err != nil || len(entries) != 0 {
		t.Fatal("preview changed destination")
	}
}

func TestKiroWorkspacePriority(t *testing.T) {
	t.Parallel()
	home, repo := t.TempDir(), t.TempDir()
	for _, dir := range []string{home, repo} {
		write(t, dir, ".kiro/steering/style.md", "Prefer short functions.")
	}
	fixture(t, home, "kiro/shared-skill.md.txt", ".agents/skills/check-heading/SKILL.md")
	fixture(t, repo, "kiro/native-skill.md.txt", ".kiro/skills/check-heading/SKILL.md")
	p := kiro.New(repo).WithSharedSkills().WithHome(home)
	scope := models.Scope{Project: "demo"}
	docs, err := p.Instructions(t.Context(), scope)
	if err != nil || len(docs) != 1 || len(docs[0].Warnings) == 0 {
		t.Fatal(docs, err)
	}
	skills, err := p.Skills(t.Context(), scope)
	if err != nil || len(skills) != 1 || len(skills[0].Warnings) == 0 {
		t.Fatal(skills, err)
	}
	old, err := kiro.New(repo).WithHome(home).Skills(t.Context(), scope)
	if err != nil || len(old) != 1 || len(old[0].Warnings) != 0 {
		t.Fatal(old, err)
	}
}

func TestKiroNativeSkill(t *testing.T) {
	t.Parallel()
	repo, root, dest := t.TempDir(), t.TempDir(), t.TempDir()
	const dir = ".kiro/skills/check-heading/"
	fixture(t, repo, "kiro/native-skill.md.txt", dir+"SKILL.md")
	write(t, repo, dir+"refs/guide.md", "Test asset")
	id := importOne(t, repo, root, "kiro", "v3")
	args := []string{
		"apply",
		"--root",
		root,
		"--to",
		"kiro",
		"--client",
		"v3",
		"--output",
		dest,
		"--project",
		"demo",
		id,
	}
	transfer(t, 0, args...)
	if transfer(t, 0, args...) != "" {
		t.Fatal("nonempty second plan")
	}
	if data, err := os.ReadFile(filepath.Join(dest, dir, "refs/guide.md")); err != nil || string(data) != "Test asset" {
		t.Fatal("lost asset")
	}
	fixture(t, dest, "kiro/shared-skill.md.txt", ".agents/skills/check-heading/SKILL.md")
	transfer(t, 1, args...)
}
