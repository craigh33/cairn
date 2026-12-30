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

func TestModuleSharingOffline(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	const key = "team/go-standards"
	const recipients = "claude,codex,cursor"
	execute(t, testStore, 0, "memory", "add", "Local note")
	execute(t, testStore, 0, "sync", "--to", recipients, "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--to", recipients, "--skills")
	approvedSource(t, "module", "correct", key+"/decision", "--text", "Approved correction")
	if err := os.Rename(dir, dir+"-offline"); err != nil {
		t.Fatal(err)
	}
	skill := filepath.Join(home, ".claude/skills/check-migrations/SKILL.md")
	if _, err := os.Stat(skill); err != nil {
		t.Fatal(err)
	}
	execute(t, unavailable, 1, "module", "share", key)
	execute(t, unavailable, 1, "module", "share", key, "--to", "codex,codex")
	execute(t, unavailable, 1, "module", "share", key, "--to", "codex,kiro")
	review := execute(t, unavailable, 0, "module", "share", key, "--to", "codex")
	_, code, ok := strings.Cut(review, "--approve ")
	if !ok || !strings.Contains(review, "Keep sharing only with codex") {
		t.Fatal(review)
	}
	if !strings.Contains(startWithStore(t, "claude", unavailable), "Approved correction") {
		t.Fatal("preview revoked an existing approval")
	}
	apply := []string{"module", "share", key, "--to", "codex", "--approve", strings.TrimSpace(code)}
	execute(t, unavailable, 0, apply...)
	execute(t, unavailable, 1, apply...)
	execute(t, unavailable, 1, "module", "share", key, "--to", recipients)
	if _, err := os.Stat(skill); !os.IsNotExist(err) {
		t.Fatal("shared skill still installed", err)
	}
	for _, open := range []cli.OpenStore{unavailable, testStore} {
		claude := startWithStore(t, "claude", open)
		if strings.Contains(claude, key) || !strings.Contains(claude, "team/onboarding/decision") ||
			!strings.Contains(claude, "Local note") {
			t.Fatal(claude)
		}
		if got := startWithStore(t, "codex", open); !strings.Contains(got, "Approved correction") {
			t.Fatal(got)
		}
	}
	if report := runRefresh(t); report.ModuleErrors == 0 {
		t.Fatal("expected an unavailable source")
	}
	if strings.Contains(startWithStore(t, "claude", unavailable), key) {
		t.Fatal("revoked access returned on retry")
	}
	review = execute(t, unavailable, 0, "module", "share", key, "--to", "none")
	_, code, _ = strings.Cut(review, "--approve ")
	execute(t, unavailable, 0, "module", "share", key, "--to", "none", "--approve", strings.TrimSpace(code))
	if got := startWithStore(
		t,
		"codex",
		unavailable,
	); strings.Contains(got, key) ||
		!strings.Contains(got, "team/onboarding") {
		t.Fatal(got)
	}
}

func TestModuleDisableSkills(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	const key = "team/go-standards"
	const recipients = "claude,cursor,kiro"
	execute(t, testStore, 0, "sync", "--to", recipients, "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards", "--to", recipients, "--skills")
	if err := os.Rename(dir, dir+"-offline"); err != nil {
		t.Fatal(err)
	}
	owned := filepath.Join(home, ".claude/skills/check-migrations")
	edited := filepath.Join(home, ".kiro/skills/check-migrations")
	for _, path := range []string{owned, edited} {
		if _, err := os.Stat(filepath.Join(path, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := cli.PrepareModuleSkills(t.Context(), prefs, unavailable, key, false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, edited, "local.md", "My edit")
	execute(t, unavailable, 1, "module", "disable-skills", key, "--approve", plan.Code)
	checkFile(t, filepath.Join(edited, "local.md"), "My edit")
	if _, err = os.Stat(owned); !os.IsNotExist(err) {
		t.Fatal("withdrawn skill still installed", err)
	}
	if !strings.Contains(startWithStore(t, "claude", unavailable), key+"/decision") {
		t.Fatal("withdrew an approved memory")
	}
	if _, err = cli.PrepareModuleSkills(t.Context(), prefs, unavailable, key, true); err == nil {
		t.Fatal("enabled skills without verifying the source")
	}
	if err = os.Rename(dir+"-offline", dir); err != nil {
		t.Fatal(err)
	}
	if report := runRefresh(t); report.ModuleReview != 1 || !report.SkillCleanup {
		t.Fatal("expected only the manual cleanup warning", report)
	}
	checkFile(t, filepath.Join(edited, "local.md"), "My edit")
	items, err := cli.Modules(t.Context(), prefs, testStore)
	if err != nil || len(items) != 2 || items[1].Skills || items[1].SkillCount != 0 || items[1].Memories != 1 {
		t.Fatal(items, err)
	}
}

func TestModuleSharingReview(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	const key = "team/go-standards"
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards", "--to", "claude,codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	change := cli.ModuleChange{Action: "share", Key: key, Providers: []string{"codex"}}
	plan, err := change.Review(t.Context(), prefs, unavailable)
	if err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "filters", "codex", "--project", "garden", "--apply")
	if err = plan.Apply(t.Context(), unavailable); err == nil {
		t.Fatal("reused a review after changing a recipient filter")
	}
	plan, err = change.Review(t.Context(), prefs, unavailable)
	if err != nil {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "modules", "*", key+".json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	grant, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"binding", "store", "digest", "policy"} {
		invalid := strings.Replace(string(grant), `"`+field+`":"`, `"`+field+`":"invalid`, 1)
		if err = os.WriteFile(files[0], []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err = change.Review(t.Context(), prefs, unavailable); err == nil {
			t.Fatalf("accepted invalid %s", field)
		}
		if err = plan.Apply(t.Context(), unavailable); err == nil {
			t.Fatalf("reused review despite changed %s", field)
		}
	}
	if err = os.WriteFile(files[0], grant, 0o600); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(startWithStore(t, "claude", unavailable), key+"/decision") {
		t.Fatal("failed review revoked a prior approval")
	}
	stale, err := cli.PrepareProviderSync(t.Context(), prefs, testStore, []string{"claude", "codex"})
	if err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(t.Context(), unavailable); err != nil {
		t.Fatal(err)
	}
	if err = stale.Apply(t.Context(), testStore); err == nil {
		t.Fatal("stale publication restored withdrawn access")
	}
}

func TestModuleInclude(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "one.md", "First decision")
	publish := []string{"source", "init", dir, "--module", "build", "--file", "one=" + file}
	approvedSource(t, publish...)
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "build", "--to", "codex")
	const id = "team/build/one"
	approvedSource(t, "module", "correct", id, "--text", "Private correction")
	approvedSource(t, "module", "exclude", id)
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, "Excluded · "+id) {
		t.Fatal(got)
	}
	if got := execute(t, testStore, 0, "module", "list", "--json"); !strings.Contains(got, `"excluded":["one"]`) ||
		strings.Contains(got, "Private correction") {
		t.Fatal(got)
	}
	restore := []string{"module", "include", id}
	preview := execute(t, testStore, 0, restore...)
	if !strings.Contains(preview, "Private correction") || !strings.Contains(preview, "codex") {
		t.Fatal(preview)
	}
	stale := reviewedSource(t, restore...)
	write(t, home, "one.md", "Updated decision")
	approvedSource(t, publish...)
	if report := runRefresh(t); report.ModuleReview != 0 {
		t.Fatal(report)
	}
	execute(t, testStore, 1, stale...)
	if got := execute(t, testStore, 0, restore...); !strings.Contains(got, "Return this entry to review") {
		t.Fatal(got)
	}
	approvedSource(t, restore...)
	for _, open := range []cli.OpenStore{testStore, unavailable} {
		if got := startWithStore(t, "codex", open); strings.Contains(got, id) {
			t.Fatal("included an unreviewed change", got)
		}
	}
	approvedSource(t, "module", "keep", id)
	if got := startWithStore(t, "codex", unavailable); !strings.Contains(got, "Private correction") {
		t.Fatal(got)
	}
	if got := startWithStore(t, "claude", unavailable); strings.Contains(got, id) {
		t.Fatal("widened access", got)
	}
}

func TestModuleReviewRevisions(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	first := noteFile(t, home, "build.md", "Build version one")
	second := noteFile(t, home, "run.md", "Run version one")
	build := []string{"source", "init", dir, "--module", "build", "--file", "shared=" + first}
	run := []string{"source", "init", dir, "--module", "run", "--file", "shared=" + second}
	approvedSource(t, build...)
	approvedSource(t, run...)
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	connect := []string{"source", "add", dir, "--module", "build", "--to", "claude,codex"}
	approvedSource(t, append(connect, "--review-revisions")...)
	approvedSource(t, "source", "add", dir, "--module", "run", "--to", "claude,codex")
	manifest := filepath.Join(home, ".cairn/cairn.json")
	raw, err := os.ReadFile(manifest)
	if err != nil || strings.Contains(string(raw), "review") {
		t.Fatal("expected a private review policy", err)
	}
	if got := startWithStore(t, "claude", unavailable); !strings.Contains(got, "Build version one") {
		t.Fatal(got)
	}
	const key = "team/build"
	stale := reviewedSource(t, "module", "auto-update", key)
	write(t, home, "build.md", "Build version two")
	write(t, home, "run.md", "Run version two")
	approvedSource(t, build...)
	approvedSource(t, run...)
	approvedSource(t, connect...)
	if report := runRefresh(t); report.ModuleReview != 1 {
		t.Fatal(report)
	}
	execute(t, testStore, 1, stale...)
	if got := execute(t, testStore, 0, "module", "list", "--json"); !strings.Contains(got, `"review_revisions":true`) ||
		strings.Contains(got, home) || strings.Contains(got, "version two") {
		t.Fatal(got)
	}
	if got := execute(t, testStore, 0, "memory", "show", key+"/shared"); !strings.Contains(got, "Build version one") {
		t.Fatal(got)
	}
	for _, tool := range []string{"codex", "claude"} {
		for _, open := range []cli.OpenStore{unavailable, testStore} {
			got := startWithStore(t, tool, open)
			if strings.Contains(got, key) || !strings.Contains(got, "Run version two") {
				t.Fatal(tool, got)
			}
		}
	}
	approvedSource(t, "module", "auto-update", key)
	runRefresh(t)
	approvedSource(t, "module", "accept", key+"/shared")
	if got := startWithStore(t, "codex", unavailable); !strings.Contains(got, "Build version two") {
		t.Fatal(got)
	}
	approvedSource(t, "module", "review-revisions", key)
	checkFile(t, manifest, string(raw))
}

func TestModuleRollback(t *testing.T) {
	home := privateHome(t)
	folder := filepath.Join(home, "team")
	file := noteFile(t, home, "first.md", "First")
	other := noteFile(t, home, "second.md", "Second")
	removed := noteFile(t, home, "third.md", "Third")
	publish := []string{"source", "init", folder, "--module", "tools", "--file", "a=" + file, "--file", "b=" + other}
	approvedSource(t, append(publish, "--file", "c="+removed)...)
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	approvedSource(t, "source", "add", folder, "--module", "tools", "--review-revisions", "--to", "claude,codex")
	write(t, home, "first.md", "First update")
	write(t, home, "second.md", "Second update")
	approvedSource(t, append(publish, "--remove", "c")...)
	if report := runRefresh(t); report.ModuleReview != 3 {
		t.Fatal(report)
	}
	const key = "team/tools"
	approvedSource(t, "module", "accept", key+"/a")
	review := execute(t, testStore, 0, "module", "rollback", key)
	if !strings.Contains(review, key+"/a") {
		t.Error("missing changed entry", review)
	}
	approvedSource(t, "module", "rollback", key)
	if report := runRefresh(t); report.ModuleReview != 2 {
		t.Fatal(report)
	}
	for _, tool := range []string{"claude", "codex"} {
		for _, open := range []cli.OpenStore{testStore, unavailable} {
			got := startWithStore(t, tool, open)
			if !strings.Contains(got, "First") || strings.Contains(got, "update") ||
				strings.Contains(got, "Second") || strings.Contains(got, "Third") {
				t.Fatal(tool, got)
			}
		}
	}
	approvedSource(t, "module", "accept", key+"/b")
	approvedSource(t, "module", "accept", key+"/c")
	if got := sourceSession(t); !strings.Contains(got, "Second update") || strings.Contains(got, "Third") {
		t.Fatal(got)
	}
}

func TestModuleRollbackRemoval(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	const key = "team/go-standards"
	const note = key + "/decision"
	const skill = key + "/check-migrations"
	execute(t, testStore, 0, "sync", "--to", "claude,cursor", "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards", "--skills", "--to", "claude,cursor")
	write(
		t,
		dir,
		"cairn.modules.json",
		`{"version":1,"modules":[{"id":"onboarding","name":"Start","path":"modules/onboarding"}]}`,
	)
	runRefresh(t)
	for _, id := range []string{skill, note} {
		approvedSource(t, "module", "accept", id)
		approvedSource(t, "module", "rollback", key)
		if report := runRefresh(t); report.ModuleReview != 2 || strings.Contains(sourceSession(t), key) {
			t.Fatal(id, report)
		}
		requireNoSetupFiles(t, home, ".claude/skills/check-migrations")
	}
	execute(t, testStore, 1, "module", "keep", skill)
	approvedSource(t, "module", "keep", note)
	approvedSource(t, "module", "accept", skill)
	approvedSource(t, "module", "resume", key)
	if report := runRefresh(t); report.ModuleReview != 0 || !strings.Contains(sourceSession(t), note) {
		t.Fatal(report)
	}
	requireNoSetupFiles(t, home, ".claude/skills/check-migrations")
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

func TestModuleSharingCursor(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	const recipients = "claude,cursor"
	runProject(t, 0, "sync", "--to", recipients, "--apply")
	approvedSource(t, "source", "add", dir, "--module", "go-standards", "--skills", "--to", recipients)
	shared := filepath.Join(home, ".claude/skills/check-migrations/SKILL.md")
	standalone := filepath.Join(home, ".cursor/skills/check-migrations/SKILL.md")
	before, err := os.ReadFile(shared)
	if err != nil {
		t.Fatal(err)
	}
	claude := execute(t, unavailable, 0, "module", "share", "team/go-standards", "--to", "claude")
	if strings.Contains(claude, "cairn sync") {
		t.Fatal("suggested a replacement in a directory Cursor can still read", claude)
	}
	args := []string{"module", "share", "team/go-standards", "--to", "cursor"}
	review := execute(t, unavailable, 0, args...)
	_, code, ok := strings.Cut(review, "--approve ")
	if !ok || !strings.Contains(review, "cairn sync") {
		t.Fatal(review)
	}
	if out := execute(
		t,
		unavailable,
		0,
		append(args, "--approve", strings.TrimSpace(code))...); !strings.Contains(
		out,
		"cairn sync",
	) {
		t.Fatal(out)
	}
	for _, path := range []string{shared, standalone} {
		if _, err = os.Stat(path); !os.IsNotExist(err) {
			t.Fatal("unexpected offline installation", path)
		}
	}
	runProject(t, 0, "sync")
	if got, readErr := os.ReadFile(standalone); readErr != nil || string(got) != string(before) {
		t.Fatal("missing replacement", readErr)
	}
	if _, err = os.Stat(shared); !os.IsNotExist(err) {
		t.Fatal("restored shared skill")
	}
}
