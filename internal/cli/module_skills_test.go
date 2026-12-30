package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
)

func TestReconcileModuleSkills(t *testing.T) {
	for _, tc := range []struct {
		providers, dir string
		installed      bool
	}{
		{"claude", ".claude", false},
		{"codex", ".agents", false},
		{"claude,cursor", ".claude", true},
		{"cursor", ".cursor", true},
		{"kiro", ".kiro", true},
		{"antigravity", ".gemini/config", true},
		{"codex,cursor,kiro,antigravity", ".agents", true},
	} {
		t.Run(tc.providers, func(t *testing.T) {
			home, _ := switchHome(t)
			t.Setenv("KIRO_HOME", "")
			runProject(t, 0, "sync", "--to", tc.providers, "--apply")
			projectSkill(t, home, "exports", "check", "")
			dir := filepath.Join(home, "team")
			approvedSource(
				t,
				"source",
				"init",
				dir,
				"--module",
				"review",
				"--bundle",
				filepath.Join(home, "exports/check"),
			)
			approvedSource(
				t,
				"source",
				"add",
				dir,
				"--as",
				"team",
				"--module",
				"review",
				"--skills",
				"--to",
				tc.providers,
			)
			skill := filepath.Join(home, tc.dir, "skills/check/SKILL.md")
			if _, err := os.Stat(skill); (err == nil) != tc.installed {
				t.Fatal("unexpected installation", err)
			}
			approvedSource(t, "module", "disable", "team/review")
			if _, err := os.Stat(skill); !os.IsNotExist(err) {
				t.Fatal("retained disabled skill", err)
			}
			if !tc.installed {
				return
			}
			approvedSource(t, "module", "enable", "team/review")
			if _, err := os.Stat(skill); err != nil {
				t.Fatal("missing after re-enable", err)
			}
			write(t, home, tc.dir+"/skills/check/notes.md", "Personal edit")
			var diag bytes.Buffer
			cmd := cli.Command("test", &bytes.Buffer{}, &diag, switchStore, nil)
			cmd.SetArgs(reviewedSource(t, "module", "disable", "team/review"))
			if code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag); code != 1 ||
				!strings.Contains(diag.String(), "manual cleanup") {
				t.Fatal(code, diag.String())
			}
			if report := runRefresh(t); !strings.Contains(report.Summary(), "manual cleanup") {
				t.Fatal(report)
			}
			checkFile(t, filepath.Join(filepath.Dir(skill), "notes.md"), "Personal edit")
		})
	}
}

func TestModuleSkillCollision(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	projectSkill(t, home, "examples", "check", "")
	projectSkill(t, home, ".claude/skills", "check", "")
	write(t, home, ".claude/skills/check/notes.md", "User owned")
	dir := filepath.Join(home, "team")
	approvedSource(t, "source", "init", dir, "--module", "review", "--bundle", filepath.Join(home, "examples/check"))
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "review", "--skills", "--to", "claude,cursor")
	key := "team/review/" + models.StableID("cairn", models.Scope{}, "check")
	runProject(t, 0, "filters", "cursor", "--skill", key, "--apply")
	preview := runProject(t, 0, "filters", "cursor", "--clear-skills")
	if !strings.Contains(preview, "Install or update 0 · Remove 0 · Blocked 1 (Name already in use)") ||
		!strings.Contains(preview, "Readers claude, cursor") {
		t.Fatal(preview)
	}
	runProject(t, 0, "filters", "cursor", "--clear-skills", "--apply")
	if r := runRefresh(t); r.SkillSkipped != 1 || !strings.Contains(r.Summary(), "Review skills") {
		t.Fatal(r)
	}
	approvedSource(t, "source", "add", dir, "--module", "review", "--to", "cursor")
	if _, err := os.Stat(filepath.Join(home, ".cursor/skills/check")); !os.IsNotExist(err) {
		t.Fatal("shadowed a personal skill", err)
	}
	approvedSource(t, "module", "disable", "team/review")
	checkFile(t, filepath.Join(home, ".claude/skills/check/notes.md"), "User owned")
}

func TestModuleSkillFilters(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards", "--skills", "--to", "claude,cursor")
	const skill = "team/go-standards/check-migrations"
	const note = "team/go-standards/decision"
	path := filepath.Join(home, ".claude/skills/check-migrations/SKILL.md")
	runProject(t, 0, "filters", "claude", "--only-project", "garden", "--apply")
	runRefresh(t)
	if _, err := os.Stat(path); err != nil || strings.Contains(startWithStore(t, "claude", switchStore), note) {
		t.Fatal("memory restriction affected skill", err)
	}
	runProject(t, 0, "filters", "claude", "--clear", "--apply")
	runProject(t, 1, "filters", "cursor", "--skill", "unqualified", "--apply")
	runProject(t, 1, "filters", "cursor", "--skill", skill, "--clear-skills", "--apply")
	preview := runProject(t, 0, "filters", "cursor", "--skill", skill)
	if _, err := os.Stat(path); err != nil || !strings.Contains(preview, skill) ||
		!strings.Contains(preview, "Remove 1 · Readers claude, cursor") {
		t.Fatal(preview, err)
	}
	execute(t, unavailable, 0, "filters", "cursor", "--skill", skill, "--apply")
	const other = "team/review-skills/review-pr"
	approvedSource(t, "source", "add", dir, "--module", "review-skills", "--skills", "--to", "claude,cursor")
	second := filepath.Join(home, ".claude/skills/review-pr/SKILL.md")
	if _, err := os.Stat(second); err != nil {
		t.Fatal(err)
	}
	preview = runProject(t, 0, "filters", "cursor", "--skill", other)
	if !strings.Contains(preview, "Install or update 0 · Remove 1") {
		t.Fatal(preview)
	}
	execute(t, unavailable, 0, "filters", "cursor", "--skill", other, "--apply")
	runRefresh(t)
	for _, file := range []string{path, second} {
		if _, err := os.Stat(file); !os.IsNotExist(err) {
			t.Fatal("retained a skill visible to an excluded shared reader", err)
		}
	}
	if !strings.Contains(startWithStore(t, "claude", unavailable), note) ||
		!strings.Contains(portableStart(t, "cursor", `{"hook_event_name":"sessionStart"}`), note) {
		t.Fatal("a skill exclusion removed a module memory")
	}
	execute(t, unavailable, 1, "filters", "cursor", "--clear-skills", "--apply")
	if got := runProject(t, 0, "filters", "cursor", "--clear-skills"); !strings.Contains(got, "Install or update 2") {
		t.Fatal(got)
	}
	runProject(t, 0, "filters", "cursor", "--clear-skills", "--apply")
	if _, err := os.Stat(path); err != nil {
		t.Fatal("approved skill was not restored", err)
	}
	runProject(t, 0, "filters", "cursor", "--only-skill", skill, "--only-project", "garden", "--apply")
	if _, err := os.Stat(path); err != nil ||
		strings.Contains(portableStart(t, "cursor", `{"hook_event_name":"sessionStart"}`), note) {
		t.Fatal("combined selectors dropped a choice", err)
	}
}

func TestModuleSkillDuplicate(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "cursor", "--apply")
	projectSkill(t, home, "examples", "check", "")
	dir := filepath.Join(home, "team")
	bundle := filepath.Join(home, "examples/check")
	approvedSource(t, "source", "init", dir, "--module", "one", "--bundle", bundle)
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "one", "--skills", "--to", "cursor")
	skill := filepath.Join(home, ".cursor/skills/check")
	notes := filepath.Join(skill, "notes.md")
	checkFile(t, notes, "Read me")
	write(t, bundle, "notes.md", "Other module")
	approvedSource(t, "source", "init", dir, "--module", "two", "--bundle", bundle)
	args := []string{"source", "add", dir, "--as", "team", "--module", "two", "--skills", "--to", "cursor"}
	if preview := runProject(t, 0, args...); !strings.Contains(preview, "Name already in use") {
		t.Fatal(preview)
	}
	approvedSource(t, args...)
	if r := runRefresh(t); r.SkillSkipped != 1 {
		t.Fatal(r)
	}
	checkFile(t, notes, "Read me")
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "one", "--skills", "--to", "")
	checkFile(t, notes, "Other module")
}

func TestModuleSkillReaders(t *testing.T) {
	home, _ := switchHome(t)
	t.Setenv("KIRO_HOME", "")
	dir := filepath.Join(home, "team")
	bundle := filepath.Join(home, "examples/check")
	shared := filepath.Join(home, ".claude/skills/check/notes.md")
	other := filepath.Join(home, ".cursor/skills/check/notes.md")
	projectSkill(t, home, "examples", "check", "")
	approvedSource(t, "source", "init", dir, "--module", "one", "--bundle", bundle)
	approvedSource(t, "source", "add", dir, "--module", "one", "--skills", "--to", "claude,cursor")
	write(t, bundle, "notes.md", "Other module")
	file := noteFile(t, home, "guide.md", "Keep this memory")
	approvedSource(t, "source", "init", dir, "--module", "two", "--bundle", bundle, "--file", file)
	approvedSource(t, "source", "add", dir, "--module", "two", "--skills", "--to", "cursor,kiro")
	runProject(t, 0, "sync", "--to", "claude,cursor,kiro", "--apply")
	if report := runRefresh(t); report.SkillSkipped != 2 || report.ModuleErrors != 0 {
		t.Fatal(report)
	}
	for _, dest := range []string{other, shared} {
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Fatal("chose an arbitrary winner", err)
		}
	}
	checkFile(t, filepath.Join(home, ".kiro/skills/check/notes.md"), "Other module")
	if !strings.Contains(portableStart(t, "cursor", `{"hook_event_name":"sessionStart"}`), "Keep this memory") {
		t.Fatal("skill collision blocked memory delivery")
	}
	approvedSource(t, "module", "disable", "team/one")
	runRefresh(t)
	checkFile(t, other, "Other module")
	preview := runProject(t, 0, "source", "add", dir, "--module", "one")
	if !strings.Contains(preview, "Skip ~/.claude/skills/check · Name already in use") {
		t.Fatal(preview)
	}
	approvedSource(t, "module", "enable", "team/one")
	if report := runRefresh(t); report.SkillSkipped != 1 {
		t.Fatal(report)
	}
	checkFile(t, other, "Other module")
	if _, err := os.Stat(shared); !os.IsNotExist(err) {
		t.Fatal("installed a competing skill", err)
	}
	id := models.StableID("cairn", models.Scope{}, "check")
	runProject(t, 0, "filters", "cursor", "--only-skill", "team/two/"+id, "--apply")
	args := []string{"filters", "cursor", "--only-skill", "team/one/" + id}
	preview = runProject(t, 0, args...)
	if !strings.Contains(preview, "Install or update 1 · Remove 1 · Readers claude, cursor") {
		t.Fatal(preview)
	}
	checkFile(t, other, "Other module")
	runProject(t, 0, append(args, "--apply")...)
	checkFile(t, shared, "Read me")
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatal("retained the excluded skill", err)
	}
	write(t, home, ".claude/skills/check/notes.md", "Personal edit")
	args = []string{"filters", "cursor", "--only-skill", "team/two/" + id}
	if preview = runProject(t, 0, args...); !strings.Contains(preview, "Install or update 0 · Remove 0 · Blocked") {
		t.Fatal(preview)
	}
	runProject(t, 1, append(args, "--apply")...)
	checkFile(t, shared, "Personal edit")
	if _, err := os.Stat(other); !os.IsNotExist(err) {
		t.Fatal("shadowed an edited skill", err)
	}
}

func TestModuleSkillRecipients(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "team")
	projectSkill(t, home, "examples", "check", "")
	approvedSource(t, "source", "init", dir, "--module", "one", "--bundle", filepath.Join(home, "examples/check"))
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "one", "--skills", "--to", "cursor")
	personal := filepath.Join(home, ".cursor/skills/check/notes.md")
	shared := filepath.Join(home, ".claude/skills/check/notes.md")
	checkFile(t, personal, "Read me")
	approvedSource(t, "module", "share", "team/one", "--to", "claude,cursor")
	if _, err := os.Stat(personal); !os.IsNotExist(err) {
		t.Fatal("kept an obsolete installation", err)
	}
	checkFile(t, shared, "Read me")
	projectSkill(t, home, ".cursor/skills", "check", "")
	write(t, home, ".cursor/skills/check/notes.md", "Personal copy")
	if report := runRefresh(t); report.SkillSkipped != 1 {
		t.Fatal("missed a competing copy", report)
	}
	checkFile(t, shared, "Read me")
	approvedSource(t, "module", "disable", "team/one")
	checkFile(t, personal, "Personal copy")
}

func TestModuleSkillDrift(t *testing.T) {
	for _, change := range []string{"mode", "hidden"} {
		t.Run(change, func(t *testing.T) {
			home, _ := switchHome(t)
			runProject(t, 0, "sync", "--to", "cursor", "--apply")
			projectSkill(t, home, "examples", "check", "")
			dir := filepath.Join(home, "team")
			bundle := filepath.Join(home, "examples/check")
			approvedSource(t, "source", "init", dir, "--module", "one", "--bundle", bundle)
			approvedSource(t, "source", "add", dir, "--as", "team", "--module", "one", "--skills", "--to", "cursor")
			skill := filepath.Join(home, ".cursor/skills/check")
			notes := filepath.Join(skill, "notes.md")
			checkFile(t, notes, "Read me")
			var preview, want string
			switch change {
			case "mode":
				if err := os.Chmod(notes, 0o700); err != nil {
					t.Fatal(err)
				}
				preview = runProject(t, 0, "source", "add", dir, "--module", "one", "--skills", "--to", "cursor")
				want = "Skip ~/.cursor/skills/check · Check local edits and permissions"
				execute(t, testStore, 1, reviewedSource(t, "module", "disable", "team/one")...)
				if status := runProject(t, 0, "schedule", "run"); !strings.Contains(status, "Needs review") {
					t.Fatal(status)
				}
			default:
				write(t, skill, ".keep", "Personal file")
				key := "team/one/" + models.StableID("cairn", models.Scope{}, "check")
				preview = execute(t, unavailable, 0, "filters", "cursor", "--skill", key)
				want = "Remove 0 · Blocked 1 (Check local edits and permissions)"
				var diag bytes.Buffer
				cmd := cli.Command("test", &bytes.Buffer{}, &diag, switchStore, nil)
				cmd.SetArgs([]string{"sync", "--to", "none", "--apply"})
				if code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag); code != 1 ||
					!strings.Contains(diag.String(), "manual cleanup") {
					t.Fatal(code, diag.String())
				}
				checkSyncProviders(t)
				checkFile(t, filepath.Join(skill, ".keep"), "Personal file")
			}
			if !strings.Contains(preview, want) {
				t.Fatal(preview)
			}
			checkFile(t, notes, "Read me")
		})
	}
}

func TestModuleSkillPolicy(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	dir := filepath.Join(home, "team")
	projectSkill(t, home, "examples", "manual", "disable-model-invocation: true\n")
	projectSkill(t, home, "examples", "review", "")
	write(t, home, "examples/review/agents/openai.yaml", "policy:\n  allow_implicit_invocation: false\n")
	approvedSource(
		t,
		"source",
		"init",
		dir,
		"--module",
		"rules",
		"--bundle",
		filepath.Join(home, "examples/manual"),
		"--bundle",
		filepath.Join(home, "examples/review"),
	)
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "rules", "--skills", "--to", "claude,cursor")
	for _, name := range []string{".claude/skills", ".cursor/skills"} {
		if _, err := os.Stat(filepath.Join(home, name)); !os.IsNotExist(err) {
			t.Fatal("installed a skill despite a native restriction", name)
		}
	}
}

func TestModuleSkillPolicyAcrossReaders(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "cursor", "--apply")
	dir := filepath.Join(home, "team")
	skill := func(name, tool, activation, extra string) models.Entry {
		projectSkill(t, dir, "personal/skills", name, extra)
		return models.Entry{
			ID: name, Kind: models.Bundle, Path: "personal/skills/" + name,
			Source:     models.Origin{Tool: tool, Format: "agent-skills"},
			Activation: activation, Revision: 1, Updated: time.Unix(1, 0).UTC(),
		}
	}
	plain := skill("plain", "codex", "", "")
	disabled := skill("disabled", "codex", "disabled", "")
	edited := skill("edited", "claude", "", "disable-model-invocation: true\n")
	broken := skill("broken", "codex", "", "")
	if err := os.Remove(filepath.Join(dir, broken.Path, "notes.md")); err != nil {
		t.Fatal(err)
	}
	manifest := models.Manifest{Version: 1, Entries: []models.Entry{plain, disabled, edited, broken}}
	data, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "cairn.json", string(data))

	for _, entry := range []models.Entry{plain, disabled} {
		got, readErr := dotfiles.ReadEntry(t.Context(), dir, entry)
		if readErr != nil || got.Activation != entry.Activation || len(got.Warnings) != 0 {
			t.Fatal(entry.ID, got, readErr)
		}
	}
	_, err = dotfiles.ReadEntry(t.Context(), dir, edited)
	if err == nil || !strings.Contains(err.Error(), "policy changed") {
		t.Fatal("expected policy change", err)
	}
	item, err := dotfiles.ReadEntry(t.Context(), dir, broken)
	if err != nil || len(item.Warnings) != 1 || !strings.Contains(item.Warnings[0], "missing") {
		t.Fatal(item, err)
	}
	snapshot, err := modules.Check(t.Context(), dir)
	if err != nil || len(snapshot.Modules) != 1 {
		t.Fatal(snapshot, err)
	}
	mod := snapshot.Modules[0]
	if len(mod.Entries) != 2 || mod.Entries[0].ID != plain.ID || mod.Entries[1].ID != disabled.ID ||
		mod.Entries[1].Activation != "disabled" || len(mod.Rejected) != 2 ||
		mod.Rejected[0].ID != edited.ID || mod.Rejected[1].ID != broken.ID {
		t.Fatal(mod)
	}

	approvedSource(t, "source", "add", dir, "--module", "default", "--skills", "--to", "cursor")
	dest := filepath.Join(home, ".cursor/skills")
	if _, err = os.Stat(filepath.Join(dest, plain.ID, "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	checkFile(t, filepath.Join(dest, plain.ID, "notes.md"), "Read me")
	for _, entry := range []models.Entry{disabled, edited, broken} {
		if _, err = os.Lstat(filepath.Join(dest, entry.ID)); !os.IsNotExist(err) {
			t.Fatal("unexpected installation", entry.ID, err)
		}
	}
}

func TestReconcileModuleSkillsRollback(t *testing.T) {
	home, _ := switchHome(t)
	t.Setenv("KIRO_HOME", "")
	const agents = "claude,cursor,kiro,antigravity"
	runProject(t, 0, "sync", "--to", agents, "--apply")
	projectSkill(t, home, "exports", "check", "")
	dir := filepath.Join(home, "team")
	bundle := filepath.Join(home, "exports/check")
	publish := []string{"source", "init", dir, "--module", "review", "--bundle", bundle}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", dir, "--module", "review", "--skills", "--to", agents)
	shared := filepath.Join(home, ".claude/skills/check/notes.md")
	edited := filepath.Join(home, ".kiro/skills/check")
	linked := filepath.Join(home, ".gemini/config/skills/check")
	target := filepath.Join(home, "personal")
	write(t, bundle, "notes.md", "Second revision")
	approvedSource(t, publish...)
	runRefresh(t)
	checkFile(t, shared, "Second revision")
	write(t, bundle, "references/extra.md", "Pending change")
	approvedSource(t, publish...)
	if report := runRefresh(t); report.ModuleReview != 1 {
		t.Fatal(report)
	}
	write(t, edited, "notes.md", "Personal edit")
	if err := os.Rename(linked, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, linked); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "module", "rollback", "team/review")
	checkFile(t, shared, "Read me")
	if report := runRefresh(t); report.ModuleReview != 3 || report.SkillSkipped != 2 {
		t.Fatal(report)
	}
	checkFile(t, shared, "Read me")
	checkFile(t, filepath.Join(edited, "notes.md"), "Personal edit")
	checkFile(t, filepath.Join(target, "notes.md"), "Second revision")
	if got, err := os.Readlink(linked); err != nil || got != target {
		t.Fatal(got, err)
	}
	id := models.StableID("cairn", models.Scope{}, "check")
	reviewedSource(t, "module", "accept", "team/review/"+id)
}

func TestModuleSkillUpgrade(t *testing.T) {
	home, _ := switchHome(t)
	t.Setenv("KIRO_HOME", "")
	runProject(t, 0, "sync", "--to", "cursor,kiro", "--apply")
	projectSkill(t, home, "exports", "check", "")
	dir := filepath.Join(home, "team")
	bundle := filepath.Join(home, "exports/check")
	publish := []string{"source", "init", dir, "--module", "review", "--bundle", bundle}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", dir, "--module", "review", "--skills", "--to", "cursor,kiro")
	skill := filepath.Join(home, ".cursor/skills/check")
	write(t, bundle, "notes.md", "Updated reference")
	write(t, bundle, "references/example.md", "Additional asset")
	approvedSource(t, publish...)
	if r := runRefresh(t); r.ModuleReview != 1 {
		t.Fatal(r)
	}
	prefs := checkSyncProviders(t, "cursor", "kiro")
	items, err := cli.ModuleSkills(t.Context(), prefs, switchStore)
	if err != nil || len(items) != 1 || !slices.Equal(items[0].Installed, []string{"cursor", "kiro"}) {
		t.Fatal(items, err)
	}
	checkFile(t, filepath.Join(skill, "notes.md"), "Read me")
	id := models.StableID("cairn", models.Scope{}, "check")
	if err = os.Rename(filepath.Join(home, ".kiro/skills/check"), filepath.Join(home, "first")); err != nil {
		t.Fatal(err)
	}
	const blocked = ".local/state/cairn/backups/skills"
	write(t, home, blocked, "Unavailable")
	approvedSource(t, "module", "accept", "team/review/"+id)
	items, err = cli.ModuleSkills(t.Context(), prefs, switchStore)
	if err != nil || len(items) != 1 || !slices.Equal(items[0].Installed, []string{"kiro"}) ||
		!slices.Equal(items[0].Stale, []string{"cursor"}) {
		t.Fatal(items, err)
	}
	diff, err := cli.CompareAgents(t.Context(), prefs, switchStore, "kiro", "cursor")
	if err != nil || diff.Skills.Missing != 1 || !diff.SkillsUnavailable ||
		diff.Skills.Items[0].ToStatus != "Older copy" {
		t.Fatal(diff, err)
	}
	checkFile(t, filepath.Join(skill, "notes.md"), "Read me")
	checkFile(t, filepath.Join(home, ".kiro/skills/check/notes.md"), "Updated reference")
	if err = os.Remove(filepath.Join(home, blocked)); err != nil {
		t.Fatal(err)
	}
	items, err = cli.ModuleSkills(t.Context(), prefs, switchStore)
	if err != nil || len(items) != 1 || !slices.Equal(items[0].Stale, []string{"cursor"}) {
		t.Fatal(items, err)
	}
	checkFile(t, filepath.Join(skill, "notes.md"), "Read me")
	runRefresh(t)
	diff, err = cli.CompareAgents(t.Context(), prefs, switchStore, "kiro", "cursor")
	if err != nil || diff.Skills.Shared != 1 || diff.SkillsUnavailable {
		t.Fatal(diff, err)
	}
	checkFile(t, filepath.Join(skill, "notes.md"), "Updated reference")
	checkFile(t, filepath.Join(skill, "references/example.md"), "Additional asset")
	approvedSource(t, "module", "rollback", "team/review")
	checkFile(t, filepath.Join(skill, "notes.md"), "Read me")
	if _, err := os.Stat(filepath.Join(skill, "references/example.md")); !os.IsNotExist(err) {
		t.Fatal("rolled back skill retained an asset")
	}
}

func TestReconcileModuleSkillsMissingCheckout(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	runProject(t, 0, "sync", "--to", "claude,cursor", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards", "--skills", "--to", "claude,cursor")
	skill := filepath.Join(home, ".claude/skills/check-migrations/SKILL.md")
	if _, err := os.Stat(skill); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, ".cairn")
	if err := os.Rename(root, root+".offline"); err != nil {
		t.Fatal(err)
	}
	execute(t, unavailable, 0, "sync", "--to", "none", "--apply")
	if _, err := os.Stat(skill); !os.IsNotExist(err) {
		t.Fatal("retained managed skill", err)
	}
}
