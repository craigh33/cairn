package cli_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func sourceGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + dir,
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_AUTHOR_NAME=fixture",
		"GIT_AUTHOR_EMAIL=test@example.org",
		"GIT_COMMITTER_NAME=fixture",
		"GIT_COMMITTER_EMAIL=test@example.org",
	}
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(data))
}

func approvedSource(t *testing.T, args ...string) {
	t.Helper()
	execute(t, testStore, 0, reviewedSource(t, args...)...)
}

func reviewedSource(t *testing.T, args ...string) []string {
	t.Helper()
	args = append(args, "--json")
	preview := execute(t, testStore, 0, args...)
	var result struct {
		Approval string `json:"approval"`
	}
	if json.Unmarshal([]byte(preview), &result) != nil || result.Approval == "" {
		t.Fatal("missing approval", preview)
	}
	return append(args, "--approve", result.Approval)
}

func sourceSession(t *testing.T) string {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, testStore, nil)
	cmd.SetIn(strings.NewReader(startEvent))
	cmd.SetArgs([]string{"agent", "portable", "claude"})
	if err := cmd.ExecuteContext(t.Context()); err != nil {
		t.Fatal(err, diag.String())
	}
	return out.String()
}

func TestSourceModules(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			author := privateHome(t)
			dir := filepath.Join(author, "catalogue")
			setup := noteFile(t, author, "setup.md", "Local setup uses Garden")
			first := noteFile(t, author, "first.md", "Add columns first")
			hidden := noteFile(t, author, "hidden.md", "UNSELECTED")
			projectSkill(t, author, "examples", "migrate", "")
			approvedSource(t, "source", "init", dir, "--module", "setup", "--file", "shared="+setup)
			mixed := []string{
				"source",
				"init",
				dir,
				"--module",
				"rules",
				"--file",
				"shared=" + first,
				"--bundle",
				filepath.Join(author, "examples/migrate"),
			}
			approvedSource(t, mixed...)
			approvedSource(t, "source", "init", dir, "--module", "hidden", "--file", hidden)
			sourceGit(t, dir, "init", "--template=", "-b", "main")
			sourceGit(t, dir, "add", ".")
			sourceGit(t, dir, "commit", "-m", "initial")

			home := privateHome(t)
			if driver == "postgres" {
				modulePostgres(t)
			}
			received := filepath.Join(home, ".cairn")
			write(t, received, "settings.toml", "version=1\nproviders=['claude','cursor']\n")
			execute(t, testStore, 0, "memory", "add", "Local memory")
			execute(t, testStore, 0, "sync", "--to", "claude,cursor", "--apply")
			sourceGit(t, received, "init", "--template=", "-b", "main")
			sourceGit(t, received, "add", ".")
			sourceGit(t, received, "commit", "-m", "local")
			approvedSource(
				t,
				"source",
				"add",
				dir,
				"--as",
				"team",
				"--module",
				"rules,setup",
				"--to",
				"claude,cursor",
				"--skills",
			)
			data, err := os.ReadFile(filepath.Join(received, "cairn.json"))
			if err != nil || !bytes.Contains(data, []byte(`"version": 2`)) || bytes.Contains(data, []byte(author)) ||
				sourceGit(t, received, "status", "--porcelain") != "M cairn.json" {
				t.Fatal("unexpected portable changes", err)
			}
			sourceGit(t, received, "commit", "-am", "modules")
			accepted := sourceGit(t, dir, "show", "HEAD:modules/rules/skills/migrate/SKILL.md")
			checkSourceModules(t, "initial", accepted)

			repo := t.TempDir()
			sourceGit(t, repo, "init", "--bare", "--template=", "-b", "main")
			execute(t, testStore, 0, "repo", "set", repo)
			approvedSource(t, "repo", "push")
			write(t, author, "first.md", "Use a new column")
			other := noteFile(t, author, "other.md", "PENDING")
			approvedSource(t, append(mixed, "--file", "other="+other)...)
			sourceGit(t, dir, "add", "modules/rules/memories/other.md")
			write(t, dir, "modules/rules/skills/migrate/SKILL.md", "invalid")
			sourceGit(t, dir, "commit", "-am", "update note with a broken skill")
			checkSourceModules(t, "refresh", accepted)
			checkSourceModules(t, "repeat", accepted)
			if err = os.Rename(dir, dir+"-offline"); err != nil {
				t.Fatal(err)
			}
			checkSourceModules(t, "offline", accepted)
			if !strings.Contains(execute(t, testStore, 0, "repo", "push", "--dry-run"), "No changes") ||
				sourceGit(t, received, "status", "--porcelain") != "" {
				t.Fatal("refresh dirtied subscriber files")
			}
			if err = os.Rename(dir+"-offline", dir); err != nil {
				t.Fatal(err)
			}
			projectSkill(t, dir, "modules/rules/skills", "migrate", "")
			write(t, author, "examples/migrate/notes.md", "Updated migration guide")
			approvedSource(t, mixed...)
			sourceGit(t, dir, "commit", "-am", "repair migration skill")
			checkSourceRecovery(t, driver, repo, dir)
		})
	}
}

func checkSourceModules(t *testing.T, step, accepted string) {
	t.Helper()
	var raw string
	if step != "initial" {
		raw = execute(t, testStore, 0, "sync", "--json")
	}
	skill := filepath.Join(os.Getenv("HOME"), ".claude/skills/migrate")
	checkFile(t, filepath.Join(skill, "SKILL.md"), accepted)
	checkFile(t, filepath.Join(skill, "notes.md"), "Read me")
	if step == "initial" {
		session := sourceSession(t)
		for _, note := range []string{"Add columns first", "Local setup uses Garden", "Local memory"} {
			if strings.Count(session, note) != 1 || strings.Contains(session, "UNSELECTED") {
				t.Fatal("missing or leaked startup notes", session)
			}
		}
		return
	}
	var report cli.SyncReport
	if json.Unmarshal([]byte(raw), &report) != nil || (report.ModuleErrors > 0) != (step == "offline") {
		t.Fatal("unexpected fetch result", raw)
	}
	var modules []cli.ModuleInfo
	list := execute(t, testStore, 0, "module", "list", "--json")
	if json.Unmarshal([]byte(list), &modules) != nil ||
		!slices.ContainsFunc(modules, func(m cli.ModuleInfo) bool {
			return m.Key == "team/rules" && slices.Contains(m.Pending, "other")
		}) {
		t.Fatal("new memory missing from review", list)
	}
	got := sourceSession(t)
	if strings.Count(got, "Use a new column") != 1 || strings.Contains(got, "Add columns first") {
		t.Fatal("missing or stale approved memory", got)
	}
	search := execute(t, testStore, 0, "memory", "search", "PENDING")
	if strings.Contains(got, "PENDING") || strings.Contains(search, "PENDING") {
		t.Fatal(step, "pending memory reached startup or search")
	}
}

func checkSourceRecovery(t *testing.T, driver, repo, dir string) {
	t.Helper()
	approvedSource(t, "module", "disable", "team/setup")
	id := models.StableID("cairn", models.Scope{}, "migrate")
	approvedSource(t, "source", "add", dir, "--as", "team", "--module", "rules",
		"--entry", "shared,"+id, "--to", "claude,cursor", "--skills")
	approvedSource(t, "module", "accept", "team/rules/"+id)
	checkFile(t, filepath.Join(os.Getenv("HOME"), ".claude/skills/migrate/notes.md"), "Updated migration guide")
	exported := filepath.Join(t.TempDir(), ".cairn")
	execute(t, testStore, 0, "config", "export", exported, "--all", "--apply")
	approvedSource(t, "repo", "push")
	if sourceGit(t, repo, "for-each-ref", "--format=%(refname)") != "refs/heads/cairn" {
		t.Fatal("backup touched unexpected branch")
	}
	manifest, err := os.ReadFile(filepath.Join(exported, "cairn.json"))
	if err != nil || strings.TrimSpace(string(manifest)) != sourceGit(t, repo, "show", "cairn:.cairn/cairn.json") {
		t.Fatal("export and backup diverged", err)
	}
	for _, method := range []string{"export", "restore"} {
		t.Run(method, func(t *testing.T) {
			home := privateHome(t)
			if driver == "postgres" {
				modulePostgres(t)
			}
			recovered := filepath.Join(home, ".cairn")
			if method == "restore" {
				execute(t, testStore, 0, "repo", "set", repo)
				staging := filepath.Join(home, "restored")
				execute(t, testStore, 0, "repo", "restore", staging, "--apply")
				if err := os.Rename(staging, recovered); err != nil {
					t.Fatal(err)
				}
			} else if err := os.CopyFS(recovered, os.DirFS(exported)); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", t.TempDir())
			if strings.Contains(sourceSession(t), "Local memory") {
				t.Fatal("restored a provider grant")
			}
			execute(t, testStore, 0, "sync", "--to", "claude,cursor", "--apply")
			execute(t, testStore, 0, "sync", "--json")
			checkRecoveredModules(t)
		})
	}
	t.Run("clone", func(t *testing.T) {
		home := privateHome(t)
		if driver == "postgres" {
			modulePostgres(t)
		}
		sourceGit(t, home, "clone", "--branch", "cairn", "--no-local", repo, "dotfiles")
		checkSourceClone(t, filepath.Join(home, "dotfiles"), dir)
	})
}

func checkSourceClone(t *testing.T, clone, dir string) {
	t.Helper()
	root := filepath.Join(clone, ".cairn")
	execute(t, testStore, 0, "init", "--root", root)
	execute(t, testStore, 0, "settings", "set", "root", root)
	path := os.Getenv("PATH")
	t.Setenv("PATH", t.TempDir())
	var sync cli.SyncReport
	if err := json.Unmarshal([]byte(execute(t, testStore, 0, "sync", "--json")), &sync); err != nil ||
		sync.ModuleReview != 1 || sync.Modules != 0 || sync.ModuleErrors != 0 {
		t.Fatal("expected one pending source and no fetch before review", err)
	}
	if !strings.Contains(execute(t, testStore, 0, "memory", "search", "Local"), "Local memory") ||
		strings.TrimSpace(sourceSession(t)) != "{}" {
		t.Fatal("expected offline recall without agent access")
	}
	execute(t, testStore, 1, "source", "review", "team/setup")
	raw := execute(t, testStore, 0, "source", "review", "team/rules", "--json")
	var review cli.SourceReview
	entries := []string{"shared", models.StableID("cairn", models.Scope{}, "migrate")}
	if json.Unmarshal([]byte(raw), &review) != nil || !review.Local || review.Code == "" ||
		strings.Contains(raw, dir) || !review.Selection.Skills || !slices.Equal(review.Selection.Entries, entries) {
		t.Fatal("lost the private folder boundary or saved entry restriction")
	}
	t.Setenv("PATH", path)
	args := []string{"source", "review", "team/rules", "--fetch", review.Code}
	execute(t, testStore, 1, args...)
	approvedSource(t, append(args, "--folder", dir)...)
	if strings.TrimSpace(sourceSession(t)) != "{}" || sourceGit(t, clone, "status", "--porcelain") != "" {
		t.Fatal("source approval granted agent access or edited the clone")
	}
	skill := filepath.Join(os.Getenv("HOME"), ".claude/skills/migrate")
	if _, err := os.Stat(skill); !os.IsNotExist(err) {
		t.Fatal("source approval alone installed a skill", err)
	}
	execute(t, testStore, 0, "sync", "--to", "claude,cursor,codex", "--apply")
	checkFile(t, filepath.Join(skill, "notes.md"), "Updated migration guide")
	for _, agent := range []string{"claude", "codex"} {
		got := startWithStore(t, agent, testStore)
		if !strings.Contains(got, "Local memory") ||
			strings.Contains(got, "UNSELECTED") || strings.Contains(got, "PENDING") ||
			strings.Contains(got, "Local setup uses Garden") || strings.Contains(got, "Add columns first") ||
			strings.Contains(got, `"team/rules/shared\",\"revision\":2`) != (agent == "claude") ||
			strings.Contains(got, "Use a new column") != (agent == "claude") {
			t.Fatal("wrong restored selection for", agent)
		}
	}
}

func checkRecoveredModules(t *testing.T) {
	t.Helper()
	var modules []cli.ModuleInfo
	list := execute(t, testStore, 0, "module", "list", "--json")
	if json.Unmarshal([]byte(list), &modules) != nil || len(modules) != 3 || modules[0].Key != "local" ||
		!modules[0].Writable {
		t.Fatal("missing declarations", list)
	}
	status := map[string]string{"team/rules": "review source", "team/setup": "disabled"}
	for _, m := range modules[1:] {
		if status[m.Key] != m.Status || m.Commit != "" || m.Memories != 0 {
			t.Fatal("restored module data or permissions", list)
		}
		delete(status, m.Key)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("HOME"), ".claude/skills/migrate")); !os.IsNotExist(err) {
		t.Fatal("provider approval alone installed a skill", err)
	}
	session := sourceSession(t)
	if strings.Count(session, "Local memory") != 1 || strings.Contains(session, "Use a new column") ||
		strings.Contains(session, "Local setup uses Garden") {
		t.Fatal("incorrect startup after restore", session)
	}
}

func modulePostgres(t *testing.T) {
	t.Helper()
	dsn := os.Getenv("CAIRN_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid test connection")
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("unavailable test database")
	}
	t.Cleanup(func() { _ = admin.Close() })
	schema := "cairn_modules_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal("cannot prepare schema")
	}
	t.Cleanup(func() { _, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE") })
	cfg.RuntimeParams["search_path"] = schema
	ref := stdlib.RegisterConnConfig(cfg)
	t.Cleanup(func() { stdlib.UnregisterConnConfig(ref) })
	t.Setenv("CAIRN_DRIVER", "postgres")
	t.Setenv("CAIRN_DATABASE", ref)
}

func TestSourceAdd(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "claude,cursor,codex", "--apply")
	add := []string{"source", "add", dir, "--module", "go-standards"}
	approvedSource(t, append(add, "--to", "claude,cursor", "--skills", "--review-revisions")...)
	both := []string{"source", "add", dir, "--module", "onboarding,go-standards"}
	var plan cli.SourcePlan
	out := execute(t, testStore, 0, append(both, "--json")...)
	if err := json.Unmarshal([]byte(out), &plan); err != nil || len(plan.Selected) != 2 {
		t.Fatal(err, out)
	}
	first, second := plan.Selected[0], plan.Selected[1]
	if first.Key != "team/onboarding" || len(first.Providers) != 0 || first.Skills || first.ReviewRevisions ||
		second.Key != "team/go-standards" || strings.Join(second.Providers, ",") != "claude,cursor" ||
		!second.Skills || !second.ReviewRevisions {
		t.Fatal("unexpected selections", out)
	}
	approvedSource(t, both...)
	skill := filepath.Join(home, ".claude/skills/check-migrations/SKILL.md")
	if _, err := os.Stat(skill); err != nil {
		t.Fatal(err)
	}
	expand := execute(t, testStore, 0, append(add, "--to", "cursor,claude,codex")...)
	if strings.Contains(expand, "Remove managed skills") {
		t.Fatal("adding a recipient warned about removal", expand)
	}
	approvedSource(t, append(add, "--to", "cursor,claude,codex")...)
	retain := execute(t, testStore, 0, append(add, "--to", "claude,cursor")...)
	if strings.Contains(retain, "Remove managed skills") {
		t.Fatal("removing a skipped recipient warned about the retained skill", retain)
	}
	narrow := execute(t, testStore, 0, append(add, "--entry", "decision")...)
	if !strings.Contains(narrow, "Remove managed skills") {
		t.Fatal("missing skill removal warning", narrow)
	}
	disable := slices.Concat(add, []string{"--skills=false"})
	if got := execute(t, testStore, 0, disable...); !strings.Contains(got, "Remove managed skills") {
		t.Fatal(got)
	}
	approvedSource(t, disable...)
	if _, err := os.Stat(skill); !os.IsNotExist(err) || !strings.Contains(sourceSession(t), "team/go-standards") {
		t.Fatal("expected only the skill to be removed", err)
	}
	approvedSource(t, append(add, "--to", "")...)
	if got := sourceSession(t); strings.Contains(got, "team/go-standards") {
		t.Fatal("explicit private selection ignored", got)
	}
}

func TestSourceAddPaused(t *testing.T) {
	repo, first := pinnedCatalogue(t, "Original")
	privateHome(t)
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules"}
	approvedSource(t, append(add, "--entry", "shared", "--to", "claude")...)
	approvedSource(t, "module", "pause", "team/rules")
	file := noteFile(t, filepath.Dir(repo), "extra.md", "Additional")
	approvedSource(t, "source", "init", repo, "--module", "rules", "--file", "extra="+file)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "new note")
	second := sourceGit(t, repo, "rev-parse", "HEAD")
	execute(t, testStore, 1, append(add, "--entry", "shared,extra")...)
	execute(t, testStore, 1, append(add, "--to", "codex")...)
	approvedSource(t, "module", "share", "team/rules", "--to", "codex")
	runRefresh(t)
	list := execute(t, testStore, 0, "module", "list", "--json")
	got := portableStart(t, "codex", startEvent)
	if !strings.Contains(list, first) || !strings.Contains(got, "Original") || strings.Contains(got, "Additional") {
		t.Fatal(list, got)
	}
	approvedSource(t, "module", "resume", "team/rules")
	approvedSource(t, append(add, "--entry", "shared,extra")...)
	runRefresh(t)
	list = execute(t, testStore, 0, "module", "list", "--json")
	got = portableStart(t, "codex", startEvent)
	if !strings.Contains(list, second) || !strings.Contains(got, "Original") || !strings.Contains(got, "Additional") {
		t.Fatal(list, got)
	}
}

func TestSourcePinDisabledSkills(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	dir := filepath.Join(t.TempDir(), "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, dir, "init", "--template=", "-b", "main")
	sourceGit(t, dir, "add", ".")
	sourceGit(t, dir, "commit", "-m", "initial")
	before := sourceGit(t, dir, "rev-parse", "HEAD")
	sourceGit(t, dir, "commit", "--allow-empty", "-m", "next")
	after := sourceGit(t, dir, "rev-parse", "HEAD")
	privateHome(t)
	add := []string{"source", "add", dir, "--as", "team", "--module", "review-skills", "--ref"}
	execute(t, testStore, 1, append(add, before)...)
	approvedSource(t, append(add, before, "--skills", "--entry", "review-pr")...)
	approvedSource(t, "module", "disable-skills", "team/review-skills")
	var plan cli.SourcePlan
	raw := execute(t, testStore, 0, append(add, after, "--json")...)
	if err := json.Unmarshal([]byte(raw), &plan); err != nil || len(plan.Selected) != 1 ||
		plan.Selected[0].Skills || plan.Selected[0].SkillCount != 0 || len(plan.Selected[0].Pending) > 0 {
		t.Fatal(raw, err)
	}
	approvedSource(t, append(add, after)...)
	write(t, dir, "modules/review-skills/cairn.json", `{"version":1,"entries":[]}`)
	sourceGit(t, dir, "commit", "-am", "remove selected skill")
	missing := sourceGit(t, dir, "rev-parse", "HEAD")
	execute(t, testStore, 1, append(add, missing)...)
}

func TestSourceSelection(t *testing.T) {
	for _, change := range []string{"narrow", "alias", "invalid"} {
		t.Run(change, func(t *testing.T) {
			home := privateHome(t)
			dir := filepath.Join(home, "first")
			note := noteFile(t, home, "keep.md", "Selected decision")
			other := noteFile(t, home, "other.md", "Unselected decision")
			approvedSource(t, "source", "init", dir, "--module", "rules", "--file", "keep="+note)
			execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
			add := []string{"source", "add", dir, "--as", "team", "--module", "rules", "--to", "claude"}
			approvedSource(t, add...)
			switch change {
			case "narrow":
				approvedSource(t, "source", "init", dir, "--module", "rules", "--file", "later="+other)
				execute(t, testStore, 0, "sync")
				execute(t, testStore, 0, "module", "accept", "team/rules/later")
				approvedSource(t, append(add, "--entry", "keep")...)
				execute(t, testStore, 1, "module", "accept", "team/rules/later")
			case "alias":
				second := filepath.Join(home, "second")
				approvedSource(t, "source", "init", second, "--module", "setup", "--file", other)
				execute(
					t,
					testStore,
					1,
					"source",
					"add",
					second,
					"--as",
					"team",
					"--module",
					"setup",
					"--to",
					"claude",
				)
			default:
				write(t, dir, "modules/rules/cairn.json", "invalid")
				execute(t, testStore, 0, "sync")
			}
			session := sourceSession(t)
			if !strings.Contains(session, "Selected decision") || strings.Contains(session, "Unselected decision") {
				t.Fatal("unexpected delivery", session)
			}
		})
	}
}

func TestSourceReviewAfterCorrection(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	note := noteFile(t, home, "one.md", "Shared note")
	other := noteFile(t, home, "two.md", "Excluded note")
	approvedSource(t, "source", "init", dir, "--module", "rules", "--file", "one="+note, "--file", "two="+other)
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	add := []string{"source", "add", dir, "--module", "rules", "--to"}
	approvedSource(t, append(add, "codex")...)
	updated := []string{"source", "add", dir, "--module", "rules", "--to", "claude"}
	stale := reviewedSource(t, updated...)
	const id = "team/rules/one"
	approvedSource(t, "module", "correct", id, "--text", "My correction")
	execute(t, testStore, 1, stale...)
	if got := sourceSession(t); strings.Contains(got, "My correction") {
		t.Fatal("stale review shared a new correction", got)
	}
	approvedSource(t, "module", "exclude", "team/rules/two")
	path := filepath.Join(home, ".cairn", "cairn.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, ".cairn/cairn.json", strings.ReplaceAll(string(raw), `"codex"`, `"claude"`))
	if got := sourceSession(t); strings.Contains(got, id) {
		t.Fatal("unreviewed recipient got a correction", got)
	}
	review := execute(t, testStore, 0, updated...)
	if !strings.Contains(review, "local correction · claude") || !strings.Contains(review, "excluded") ||
		strings.Contains(review, "My correction") {
		t.Fatal(review)
	}
	approvedSource(t, updated...)
	if got := sourceSession(t); !strings.Contains(got, "My correction") || strings.Contains(got, "Excluded note") {
		t.Fatal("lost correction or exclusion", got)
	}
	stale = reviewedSource(t, updated...)
	execute(t, testStore, 0, "filters", "claude", "--entry", id, "--apply")
	execute(t, testStore, 1, stale...)
	if got := execute(t, testStore, 0, updated...); !strings.Contains(got, "local correction · private") {
		t.Fatal("did not preview the active exclusion", got)
	}
}

func TestSourceSelectionRestore(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	first := noteFile(t, home, "first.md", "Garden rules")
	other := noteFile(t, home, "other.md", "Another rule")
	file := noteFile(t, home, "third.md", "Personal decision")
	approvedSource(t, "source", "init", dir, "--module", "rules", "--file", "third="+file)
	approvedSource(
		t,
		"source",
		"init",
		dir,
		"--module",
		"rules",
		"--project",
		"garden",
		"--file",
		"first="+first,
		"--file",
		"other="+other,
	)
	add := []string{"source", "add", dir, "--module", "rules", "--to", "claude"}
	approvedSource(t, append(add, "--project", "garden", "--entry", "first")...)
	target := t.TempDir()
	execute(t, testStore, 0, "config", "export", target, "--references", "--apply")
	recovered := privateHome(t)
	if err := os.CopyFS(filepath.Join(recovered, ".cairn"), os.DirFS(target)); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	approvedSource(t, add...)
	if got := sourceSession(t); !strings.Contains(got, "Garden rules") || strings.Contains(got, "Another rule") ||
		strings.Contains(got, "Personal decision") {
		t.Fatal("restored selection widened", got)
	}
	approvedSource(t, append(add, "--entry", "")...)
	if got := sourceSession(t); !strings.Contains(got, "Another rule") || strings.Contains(got, "Personal decision") {
		t.Fatal("lost restored project", got)
	}
	approvedSource(t, append(add, "--project", "")...)
	if got := sourceSession(t); !strings.Contains(got, "Personal decision") {
		t.Fatal("explicit widening failed", got)
	}
}

func TestPrepareModuleSkills(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	if err := os.CopyFS(dir, os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "source", "add", dir, "--module", "go-standards,onboarding", "--to", "codex")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = cli.PrepareModuleSkills(t.Context(), prefs, testStore, "team/onboarding", true); err == nil {
		t.Fatal("offered skill approval for a module without skills")
	}
	const key = "team/go-standards"
	for _, enabled := range []bool{true, false} {
		plan, reviewErr := cli.PrepareModuleSkills(t.Context(), prefs, testStore, key, enabled)
		if reviewErr != nil {
			t.Fatal(reviewErr)
		}
		if len(plan.Selected) != 1 || plan.Selected[0].Key != key || plan.Selected[0].Skills != enabled ||
			strings.Join(plan.Selected[0].Providers, ",") != "codex" || plan.Selected[0].Memories != 1 {
			t.Fatal(plan.Summary())
		}
		if err = plan.Apply(t.Context(), testStore); err != nil {
			t.Fatal(err)
		}
	}
	approvedSource(t, "module", "disable", key)
	if _, err = cli.PrepareModuleSkills(t.Context(), prefs, testStore, key, true); err == nil {
		t.Fatal("re-enabled a disabled module")
	}
}

func TestSourceSkillReview(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "sync", "--to", "claude,cursor,codex", "--apply")
	projectSkill(t, home, "exports", "check", "")
	write(t, home, "exports/check/notes.md", "[guide](https://example.org/guide)")
	write(t, home, "exports/check/scripts/example.sh", "exit 1")
	dir := filepath.Join(home, "team")
	approvedSource(t, "source", "init", dir, "--module", "review", "--bundle", filepath.Join(home, "exports/check"))
	args := []string{"source", "add", dir, "--module", "review", "--skills", "--to", "claude,cursor,codex"}
	preview := runProject(t, 0, args...)
	for _, want := range []string{"Skill team/review/", "Scripts 1", "External links 1", "~/.claude/skills/check · claude, cursor", "Skip codex"} {
		if !strings.Contains(preview, want) {
			t.Fatal(want, preview)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".claude/skills/check")); !os.IsNotExist(err) {
		t.Fatal("preview installed a skill")
	}
	projectSkill(t, home, ".claude/skills", "check", "")
	if out := runProject(t, 0, append(args, "--json")...); !strings.Contains(out, "Name already in use") {
		t.Fatal(out)
	}
	approvedSource(t, args...)
	private := runProject(t, 0, "source", "add", dir, "--module", "review", "--to", "")
	if strings.Contains(private, "Remove managed skills") {
		t.Fatal("a skipped install warned about removal", private)
	}
}
