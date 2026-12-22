package claude_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
)

func put(t *testing.T, root, name, content string) {
	t.Helper()
	file := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestFallback(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	put(t, repo, "AGENTS.md", "Root")
	reader := claude.New(repo)
	scope := models.Scope{Project: "demo", Directory: "api"}
	items, err := reader.Instructions(t.Context(), scope)
	if err != nil || len(items) != 1 || items[0].Extensions["claude.fallback"] == "" {
		t.Fatal(items, err)
	}
	if _, err := reader.RenderInstruction(t.Context(), items[0]); err == nil {
		t.Fatal("promoted a possible fallback")
	}
	put(t, repo, "api/CLAUDE.md", "Nested")
	items, err = reader.Instructions(t.Context(), scope)
	if err != nil || len(items) != 1 || items[0].Scope != scope {
		t.Fatal(items, err)
	}
	if _, err := reader.RenderInstruction(t.Context(), items[0]); err == nil {
		t.Fatal("suppressed root fallback")
	}
	put(t, repo, "CLAUDE.local.md", "private")
	items, err = reader.Instructions(t.Context(), scope)
	if err != nil || len(items) != 1 || string(items[0].Files[0].Data) != "Nested" {
		t.Fatal("private content selected")
	}
}

func TestCustomPersonalRoot(t *testing.T) {
	t.Parallel()
	home, custom := t.TempDir(), t.TempDir()
	for _, root := range []string{filepath.Join(home, ".claude"), custom} {
		put(t, root, "CLAUDE.md", "Personal")
		put(t, root, "rules/tests.md", "Test changes")
		put(t, root, "skills/check/SKILL.md", "---\nname: check\ndescription: Review\n---\nCheck.")
		put(t, root, "skills/synced/private.txt", "private")
	}
	normal := claude.New(home)
	alternate := normal.WithConfigDir(custom)
	scope := models.Scope{}
	first, err := normal.Instructions(t.Context(), scope)
	if err != nil || len(first) != 2 {
		t.Fatal(first, err)
	}
	second, err := alternate.Instructions(t.Context(), scope)
	if err != nil || len(second) != 2 || second[0].ID != first[0].ID || second[1].ID != first[1].ID {
		t.Fatal(second, err)
	}
	output, err := normal.RenderInstruction(t.Context(), second[1])
	if err != nil || output[0].Path != ".claude/rules/tests.md" {
		t.Fatal(output, err)
	}
	a, err := normal.Skills(t.Context(), scope)
	if err != nil || len(a) != 1 {
		t.Fatal(a, err)
	}
	b, err := alternate.Skills(t.Context(), scope)
	if err != nil || len(b) != 1 || a[0].ID != b[0].ID {
		t.Fatal(b, err)
	}
}

func TestSkillRestrictions(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	reader := claude.New(repo)
	for _, tc := range []struct{ policy, body, expected string }{
		{"user-invocable: false", "Review", "model-only"},
		{"disable-model-invocation: true\nuser-invocable: false", "Review", "disabled"},
		{"allowed-tools: Read", "!`echo inert`", ""},
	} {
		put(
			t,
			repo,
			".claude/skills/check/SKILL.md",
			"---\nname: check\ndescription: Review\n"+tc.policy+"\n---\n"+tc.body,
		)
		items, err := reader.Skills(t.Context(), models.Scope{Project: "demo"})
		if err != nil || len(items) != 1 || items[0].Activation != tc.expected {
			t.Fatal(items, err)
		}
		if _, err := reader.RenderSkill(t.Context(), items[0]); err == nil {
			t.Fatal("rendered incompatible execution control")
		}
	}
}

func TestPersonalShadowing(t *testing.T) {
	t.Parallel()
	repo, config := t.TempDir(), t.TempDir()
	const doc = "---\nname: check\ndescription: Review\n---\nCheck"
	put(t, config, "skills/check/SKILL.md", doc)
	put(t, repo, ".claude/skills/check/SKILL.md", doc)
	items, err := claude.New(repo).WithConfigDir(config).Skills(t.Context(), models.Scope{Project: "demo"})
	if err != nil || len(items) != 1 || len(items[0].Warnings) != 1 {
		t.Fatal(items, err)
	}
}

func TestSkillLinks(t *testing.T) {
	t.Parallel()
	repo, config := t.TempDir(), t.TempDir()
	const doc = "---\nname: check\ndescription: Review\n---\nCheck"
	put(t, config, "skills/authored/SKILL.md", "---\nname: authored\ndescription: Review\n---\nCheck")
	put(t, config, "external/check/SKILL.md", doc)
	for name, target := range map[string]string{
		"check": "../external/check", "missing": "absent", "loop": "loop", "alias": "authored",
	} {
		if err := os.Symlink(target, filepath.Join(config, "skills", name)); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	var diagnostics strings.Builder
	reader := claude.New(repo).WithConfigDir(config).WithDiagnostics(&diagnostics)
	items, err := reader.Skills(t.Context(), models.Scope{})
	if err != nil || len(items) != 1 || items[0].Path != "personal/skills/authored" {
		t.Fatal("expected only the authored skill", items, err)
	}
	if !strings.Contains(diagnostics.String(), "Skipped Claude skill links (3)") {
		t.Fatalf("expected only unsupported links to be reported: %q", diagnostics.String())
	}
	put(t, repo, ".claude/skills/check/SKILL.md", doc)
	items, err = reader.Skills(t.Context(), models.Scope{Project: "demo"})
	if err != nil || len(items) != 1 || len(items[0].Warnings) != 0 {
		t.Fatal("shadowing check followed a linked personal folder", items, err)
	}
	if err = os.Symlink("SKILL.md", filepath.Join(config, "skills/authored/link")); err != nil {
		t.Fatal(err)
	}
	if _, err = reader.Skills(t.Context(), models.Scope{}); err == nil {
		t.Fatal("allowed a link inside an authored skill")
	}
}

func TestScan(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const private = "SYNTHETIC_PRIVATE"
	put(t, root, "private.md", private)
	put(t, root, "AGENTS.md", "Fallback")
	put(t, root, ".claude/rules/valid.md", "---\npaths: ['**/*.go']\n---\nCheck tests")
	put(t, root, ".claude/rules/bad.md", "---\npaths: []\n---\nInvalid")
	put(
		t,
		root,
		".claude/skills/check/SKILL.md",
		"---\nname: check\ndescription: Review\ndisable-model-invocation: true\n---\nCheck",
	)
	put(t, root, ".claude/skills/linked/SKILL.md", "---\nname: linked\ndescription: Review\n---\nRead")
	put(t, root, ".claude/skills/bad/SKILL.md", "---\nname: []\n---\nInvalid")
	put(
		t,
		root,
		".claude/skills/policy/SKILL.md",
		"---\nname: policy\ndescription: Review\nuser-invocable: []\n---\nInvalid",
	)
	for _, link := range []string{"CLAUDE.md", ".claude/rules/alias.md", ".claude/skills/linked/file.md"} {
		if err := os.Symlink(filepath.Join(root, "private.md"), filepath.Join(root, link)); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	var warnings strings.Builder
	p := claude.New(root).WithDiagnostics(&warnings)
	scope := models.Scope{Project: "demo"}
	items, err := p.Scan(t.Context(), scope)
	if err != nil || len(items) != 2 || items[0].Activation != `["**/*.go"]` || items[1].Activation != "manual" {
		t.Fatalf("expected only the intact rule and skill: %v %v", items, err)
	}
	for _, item := range items {
		if item.Scope != scope || item.Source.Tool != "claude" {
			t.Fatal("lost scope or source")
		}
	}
	for _, warning := range []string{"instructions (1)", "rules (2)", "skills (3)"} {
		if !strings.Contains(warnings.String(), warning) {
			t.Fatal(warnings.String())
		}
	}
	if strings.Contains(warnings.String(), root) || strings.Contains(warnings.String(), "private.md") {
		t.Fatal("exposed a local path")
	}
	if _, err := p.Instructions(t.Context(), scope); err == nil {
		t.Fatal("strict reader accepted a linked instruction")
	}
	if _, err := p.Skills(t.Context(), scope); err == nil {
		t.Fatal("strict reader accepted an invalid skill")
	}
}

func TestScanDirectories(t *testing.T) {
	t.Parallel()
	root, config := t.TempDir(), t.TempDir()
	put(t, config, "CLAUDE.md", "Keep this")
	put(t, root, "other/SKILL.md", "---\nname: other\ndescription: External\n---\nExternal")
	for _, name := range []string{"rules", "skills"} {
		if err := os.Symlink(root, filepath.Join(config, name)); err != nil {
			t.Skip("symlinks unavailable")
		}
	}
	var warnings strings.Builder
	p := claude.New(root).WithDiagnostics(&warnings)
	items, err := p.WithConfigDir(config).Scan(t.Context(), models.Scope{})
	if err != nil || len(items) != 1 || items[0].Extensions["native.path"] != ".claude/CLAUDE.md" {
		t.Fatal(items, err)
	}
	if !strings.Contains(warnings.String(), "rules (1)") ||
		!strings.Contains(warnings.String(), "skill directories (1)") {
		t.Fatal(warnings.String())
	}
	link := filepath.Join(root, ".claude")
	if err := os.Symlink(config, link); err != nil {
		t.Fatal(err)
	}
	for _, source := range []claude.Provider{p, p.WithConfigDir(link)} {
		if items, err := source.Scan(t.Context(), models.Scope{}); err == nil || len(items) != 0 {
			t.Fatal("scanned a linked profile")
		}
	}
}

func TestScanDiagnostics(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	const content = "SYNTHETIC_PRIVATE"
	for _, name := range []string{"review", "credentials", "unsafe name", "token=example"} {
		put(t, root, ".claude/skills/"+name+"/SKILL.md", content)
	}
	put(t, root, ".claude/rules/selector.md", "---\npaths: [false]\n---\n"+content)
	var warnings strings.Builder
	items, err := claude.New(root).WithDiagnostics(&warnings).Scan(t.Context(), models.Scope{})
	if err != nil || len(items) != 0 {
		t.Fatal(items, err)
	}
	output := warnings.String()
	for _, detail := range []string{
		"Skipped Claude skills (4)",
		".claude/skills/review · missing YAML frontmatter",
		".claude/rules/selector.md · invalid rule selector",
	} {
		if !strings.Contains(output, detail) {
			t.Fatal(output)
		}
	}
	if strings.Count(output, "[path hidden]") != 3 {
		t.Fatal(output)
	}
	for _, sensitive := range []string{root, content, "credentials", "unsafe name", "token=example"} {
		if strings.Contains(output, sensitive) {
			t.Fatal("exposed sensitive diagnostic")
		}
	}
}
