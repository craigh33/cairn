package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
)

func TestModuleSyncConflicts(t *testing.T) {
	home, _ := switchHome(t)
	write(t, home, topicFixture, "Old guidance")
	runProject(t, 0, "sync", "--to", "claude,codex", "--apply")
	if !strings.Contains(portableStart(t, "codex", startEvent), "Old guidance") {
		t.Fatal("missing initial topic")
	}
	if err := os.Remove(filepath.Join(home, topicFixture)); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); len(report.Conflicts) != 1 || startWithStore(t, "codex", unavailable) != "{}" {
		t.Fatal("missing topic still available", report)
	}
	folder := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "Build guidance")
	approvedSource(t, "source", "init", folder, "--module", "tools", "--file", "build="+file)
	approvedSource(t, "source", "add", folder, "--module", "tools", "--to", "codex")
	for _, got := range []string{startWithStore(t, "codex", unavailable), portableStart(t, "codex", startEvent)} {
		if strings.Contains(got, "Old guidance") || !strings.Contains(got, "Build guidance") {
			t.Fatal("unexpected startup memories after connecting a module", got)
		}
	}
}

func TestRefreshModules(t *testing.T) {
	home := privateHome(t)
	folder := filepath.Join(home, "team")
	file := noteFile(t, home, "build.md", "First version")
	publish := []string{"source", "init", folder, "--module", "tools", "--file", "build=" + file}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", folder, "--module", "tools")
	const key = "team/tools"
	write(t, folder, "modules/tools/memories/build.md", "Unpublished change")
	if r := runRefresh(t); r.ModuleReview == 0 || r.ModuleErrors != 0 {
		t.Fatal("stale module revision needs review", r)
	}
	execute(t, testStore, 1, "module", "accept", key+"/build")
	write(t, folder, "modules/tools/memories/build.md", "First version")
	approvedSource(t, "module", "pause", key)
	write(t, home, "build.md", "Second version")
	approvedSource(t, publish...)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", key+"/build"); !strings.Contains(got, "First version") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "resume", key)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", key+"/build"); !strings.Contains(got, "Second version") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "rollback", key)
	execute(t, testStore, 0, "sync")
	if got := execute(t, testStore, 0, "memory", "show", key+"/build"); !strings.Contains(got, "First version") {
		t.Fatal(got)
	}
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, "paused") {
		t.Fatal(got)
	}
}

func TestRefreshModulesChecksum(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	build := noteFile(t, home, "build.md", "First build")
	run := noteFile(t, home, "run.md", "First run")
	publish := []string{"source", "init", dir, "--module", "tools", "--file", "build=" + build, "--file", "run=" + run}
	approvedSource(t, publish...)
	approvedSource(t, "source", "add", dir, "--module", "tools")
	write(t, home, "run.md", "Second run")
	approvedSource(t, publish...)
	write(t, dir, "modules/tools/memories/build.md", "Unpublished build")
	if r := runRefresh(t); r.ModuleReview != 1 || r.ModuleWarnings != 1 || r.Updated != 1 {
		t.Fatal(r)
	}
	const key = "team/tools/"
	execute(t, testStore, 1, "module", "accept", key+"build")
	if got := execute(t, testStore, 0, "memory", "show", key+"run"); !strings.Contains(got, "Second run") {
		t.Fatal(got)
	}
	const path = "modules/tools/cairn.json"
	raw, err := os.ReadFile(filepath.Join(dir, path))
	if err != nil {
		t.Fatal(err)
	}
	var manifest models.Manifest
	if err = json.Unmarshal(raw, &manifest); err != nil {
		t.Fatal(err)
	}
	manifest.Entries = slices.DeleteFunc(manifest.Entries, func(e models.Entry) bool { return e.ID == "run" })
	raw, err = json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, path, string(raw))
	if r := runRefresh(t); r.ModuleReview != 2 || r.ModuleWarnings != 1 {
		t.Fatal(r)
	}
	execute(t, testStore, 1, "module", "accept", key+"build")
	approvedSource(t, "module", "accept", key+"run")
	if got := execute(t, testStore, 0, "memory", "show", key+"build"); !strings.Contains(got, "First build") {
		t.Fatal(got)
	}
}

func TestRefreshModulesRemoval(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, dir, "init", "--template=", "-b", "main")
	sourceGit(t, dir, "add", ".")
	sourceGit(t, dir, "commit", "-m", "initial")
	const agents = "claude,cursor,kiro"
	const key = "team/go-standards"
	execute(t, testStore, 0, "sync", "--to", agents, "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--skills",
		"--review-revisions", "--to", agents)
	owned := filepath.Join(home, ".claude/skills/check-migrations/SKILL.md")
	original := sourceGit(t, dir, "show", "HEAD:modules/go-standards/skills/check-migrations/SKILL.md")
	edited := filepath.Join(home, ".kiro/skills/check-migrations")
	if err := os.Rename(dir, dir+"-offline"); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); report.ModuleErrors == 0 || !strings.Contains(sourceSession(t), key) {
		t.Fatal("unavailable source lost its approved copy", report)
	}
	checkFile(t, owned, original+"\n")
	if err := os.Rename(dir+"-offline", dir); err != nil {
		t.Fatal(err)
	}
	write(t, edited, "personal.md", "Personal edit")
	write(
		t,
		dir,
		"cairn.modules.json",
		`{"version":1,"modules":[{"id":"onboarding","name":"Start","path":"modules/onboarding"}]}`,
	)
	sourceGit(t, dir, "rm", "-r", "modules/go-standards")
	sourceGit(t, dir, "commit", "-am", "remove module")
	for _, removed := range []int{1, 0} {
		report := runRefresh(t)
		if report.ModuleErrors != 0 || report.ModuleReview < 2 || !report.SkillCleanup ||
			report.SkillRemoved != removed {
			t.Fatal(report)
		}
	}
	for _, got := range []string{sourceSession(t), startWithStore(t, "claude", unavailable)} {
		if strings.Contains(got, key) || !strings.Contains(got, "team/onboarding/decision") {
			t.Fatal(got)
		}
	}
	requireNoSetupFiles(t, home, ".claude/skills/check-migrations")
	checkFile(t, filepath.Join(edited, "personal.md"), "Personal edit")
	list := execute(t, testStore, 0, "module", "list")
	if !strings.Contains(list, "Removed upstream") || !strings.Contains(list, "check-migrations, decision") {
		t.Fatal(list)
	}
	if err := os.Remove(filepath.Join(edited, "personal.md")); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); report.SkillCleanup || report.ModuleReview != 2 || report.SkillRemoved != 1 {
		t.Fatal(report)
	}
	approvedSource(t, "module", "accept", key+"/decision")
	approvedSource(t, "module", "accept", key+"/check-migrations")
	if report := runRefresh(t); report.ModuleReview != 0 || strings.Contains(sourceSession(t), key) {
		t.Fatal(report)
	}
}

func TestRefreshModulesPendingChecksum(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	first := noteFile(t, home, "one.md", "First version")
	second := noteFile(t, home, "two.md", "Control note")
	publish := []string{
		"source",
		"init",
		dir,
		"--module",
		"tools",
		"--file",
		"first=" + first,
		"--file",
		"second=" + second,
	}
	approvedSource(t, publish...)
	execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "tools", "--to", "codex", "--review-revisions")
	write(t, home, "one.md", "Second version")
	approvedSource(t, publish...)
	if r := runRefresh(t); r.ModuleReview != 1 {
		t.Fatal(r)
	}
	const id = "team/tools/first"
	const path = "modules/tools/memories/one.md"
	write(t, dir, path, "Unpublished")
	for range 2 {
		if r := runRefresh(t); r.ModuleWarnings != 1 {
			t.Fatal(r)
		}
		list := execute(t, testStore, 0, "module", "list", "--json")
		if !strings.Contains(list, `"awaiting_repair":["first"]`) {
			t.Fatal("missing repair status", list)
		}
		execute(t, testStore, 1, "module", "accept", id)
		for _, open := range []cli.OpenStore{testStore, unavailable} {
			got := startWithStore(t, "codex", open)
			if strings.Contains(got, id) || !strings.Contains(got, "Control note") {
				t.Fatal("unexpected delivery during repair", got)
			}
		}
	}
	write(t, dir, path, "Second version")
	if r := runRefresh(t); r.ModuleReview != 1 || r.ModuleWarnings != 0 {
		t.Fatal(r)
	}
	approvedSource(t, "module", "accept", id)
	if !strings.Contains(startWithStore(t, "codex", unavailable), "Second version") {
		t.Fatal("reviewed revision unavailable after repair")
	}
}

func TestRefreshModulesRollbackPending(t *testing.T) {
	for _, decision := range []string{"accept", "keep after rollback"} {
		t.Run(decision, func(t *testing.T) { checkRollbackPending(t, decision) })
	}
}

func checkRollbackPending(t *testing.T, decision string) {
	t.Helper()
	repo, first := pinnedCatalogue(t, "Initial guidance")
	author := filepath.Dir(repo)
	privateHome(t)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", repo, "--as", "team", "--module", "rules", "--to", "codex")
	file := noteFile(t, author, "one.md", "Updated guidance")
	extra := noteFile(t, author, "extra.md", "Pending guidance")
	approvedSource(t, "source", "init", repo, "--module", "rules", "--file", "shared="+file, "--file", "extra="+extra)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "update")
	if r := runRefresh(t); r.ModuleReview != 1 {
		t.Fatal(r)
	}
	const key = "team/rules"
	approvedSource(t, "module", "rollback", key)
	if decision == "keep after rollback" {
		approvedSource(t, "module", "keep", key+"/extra")
		approvedSource(t, "module", "include", key+"/extra")
	}
	approvedSource(t, "module", "accept", key+"/extra")
	if out := runProject(t, 0, "module", "list", "--json"); strings.Contains(out, `"commit":"`+first+`"`) {
		t.Error("mixed snapshot claimed the original commit", out)
	}
	if out := runProject(t, 0, "module", "list"); !strings.Contains(out, "Automatic compatible memory updates") {
		t.Error("missing revision policy", out)
	}
	approvedSource(t, "module", "review-revisions", key)
	approvedSource(t, "module", "rollback", key)
	if out := runProject(t, 0, "module", "list", "--json"); !strings.Contains(out, `"commit":"`+first+`"`) {
		t.Fatal("genuine rollback lost the original commit", out)
	}
	runProject(t, 0, "config", "export", t.TempDir(), "--pin-for-sharing", "--module", key, "--apply")
}

func rollbackRepairSource(t *testing.T) string {
	t.Helper()
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	first := noteFile(t, home, "one.md", "First")
	second := noteFile(t, home, "two.md", "Second")
	publish := []string{
		"source",
		"init",
		dir,
		"--module",
		"tools",
		"--file",
		"first=" + first,
		"--file",
		"second=" + second,
	}
	approvedSource(t, publish...)
	runProject(t, 0, "sync", "--to", "codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "tools", "--to", "codex", "--review-revisions")
	write(t, home, "one.md", "First update")
	write(t, home, "two.md", "Second update")
	approvedSource(t, publish...)
	runRefresh(t)
	return dir
}

func TestRefreshModulesRollbackRepair(t *testing.T) {
	const path = "modules/tools/memories/one.md"
	t.Run("repaired before rollback", func(t *testing.T) {
		dir := rollbackRepairSource(t)
		write(t, dir, path, "Unpublished")
		runRefresh(t)
		approvedSource(t, "module", "accept", "team/tools/second")
		write(t, dir, path, "First update")
		runRefresh(t)
		approvedSource(t, "module", "rollback", "team/tools")
		if list := runProject(t, 0, "module", "list"); !strings.Contains(list, "1 pending") {
			t.Error("overlapping pending decisions", list)
		}
		checkRepairApproval(t)
	})
	t.Run("invalid during rollback", func(t *testing.T) {
		dir := rollbackRepairSource(t)
		approvedSource(t, "module", "accept", "team/tools/second")
		write(t, dir, path, "Unpublished")
		runRefresh(t)
		approvedSource(t, "module", "rollback", "team/tools")
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, "First") {
			t.Fatal("rollback released a revision awaiting repair", got)
		}
		approvedSource(t, "module", "resume", "team/tools")
		write(t, dir, path, "First update")
		runRefresh(t)
		if got := startWithStore(t, "codex", unavailable); strings.Contains(got, "First") {
			t.Fatal("repair bypassed review", got)
		}
		checkRepairApproval(t)
	})
}

func checkRepairApproval(t *testing.T) {
	t.Helper()
	approvedSource(t, "module", "accept", "team/tools/first")
	if got := startWithStore(t, "codex", unavailable); !strings.Contains(got, "First update") {
		t.Fatal("accepted revision still withheld", got)
	}
}
