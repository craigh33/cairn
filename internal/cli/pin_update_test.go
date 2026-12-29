package cli_test

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestPinUpdate(t *testing.T) {
	repo, _ := pinnedCatalogue(t, "Initial guidance")
	author := filepath.Dir(repo)
	extra := noteFile(t, author, "extra.md", "Private choice")
	skip := noteFile(t, author, "skip.md", "Excluded")
	first := filepath.Join(author, "one.md")
	publish := []string{
		"source",
		"init",
		repo,
		"--module",
		"rules",
		"--file",
		"shared=" + first,
		"--file",
		"extra=" + extra,
		"--file",
		"skip=" + skip,
	}
	approvedSource(t, publish...)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "choices")
	before := sourceGit(t, repo, "rev-parse", "HEAD")
	write(t, author, "one.md", "Updated guidance")
	approvedSource(t, publish...)
	sourceGit(t, repo, "commit", "-am", "revise")
	after := sourceGit(t, repo, "rev-parse", "HEAD")
	home := privateHome(t)
	add := []string{"source", "add", repo, "--as", "handbook", "--module", "rules", "--ref"}
	approvedSource(t, append(add, before, "--to", "claude")...)
	args := slices.Concat(add, []string{after})
	text := execute(t, testStore, 0, args...)
	if !strings.Contains(text, before+" → "+after) {
		t.Fatal(text)
	}
	stale := reviewedSource(t, args...)
	approvedSource(t, "module", "correct", "handbook/rules/extra", "--text", "My correction")
	approvedSource(t, "module", "exclude", "handbook/rules/skip")
	execute(t, testStore, 1, stale...)
	execute(t, testStore, 1, append(args, "--to", "codex")...)
	execute(t, testStore, 1, append(args, "--skills=false")...)
	execute(t, testStore, 1, append(args, "--project", "other")...)
	execute(t, testStore, 1, append(args, "--entry", "shared")...)
	execute(t, testStore, 1, append(args, "--path", "moved")...)
	moved := filepath.Join(home, "moved")
	if err := os.CopyFS(moved, os.DirFS(repo)); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 1, "source", "add", moved, "--as", "handbook", "--module", "rules", "--ref", after)
	execute(t, testStore, 0, "sync")
	if got := execute(
		t,
		testStore,
		0,
		"memory",
		"show",
		"handbook/rules/shared",
	); !strings.Contains(
		got,
		"Initial guidance",
	) {
		t.Fatal(got)
	}
	approvedSource(t, args...)
	for id, want := range map[string]string{"shared": "Updated guidance", "extra": "My correction"} {
		got := execute(t, testStore, 0, "memory", "show", "handbook/rules/"+id)
		if !strings.Contains(got, want) {
			t.Fatal(got)
		}
	}
	execute(t, testStore, 1, "memory", "show", "handbook/rules/skip")
	data, err := os.ReadFile(filepath.Join(home, ".cairn/cairn.json"))
	if err != nil || !strings.Contains(string(data), after) || !strings.Contains(string(data), "claude") ||
		strings.Contains(string(data), "My correction") {
		t.Fatal(string(data), err)
	}
	execute(t, testStore, 1, append(add, before)...)
}

func TestPinUpdateRollback(t *testing.T) {
	repo, first := pinnedCatalogue(t, "Initial guidance")
	author := filepath.Dir(repo)
	var pins []string
	for _, text := range []string{"Updated guidance", "Final guidance"} {
		file := noteFile(t, author, "one.md", text)
		approvedSource(t, "source", "init", repo, "--module", "rules", "--file", "shared="+file)
		sourceGit(t, repo, "commit", "-am", text)
		pins = append(pins, sourceGit(t, repo, "rev-parse", "HEAD"))
	}
	privateHome(t)
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	approvedSource(t, append(add, first, "--to", "claude")...)
	approvedSource(t, append(add, pins[0])...)
	const key = "team/rules"
	approvedSource(t, "module", "rollback", key)
	execute(t, testStore, 1, append(add, pins[1])...)
	runRefresh(t)
	list := execute(t, testStore, 0, "module", "list", "--json")
	if !strings.Contains(list, first) || !strings.Contains(list, pins[0]) {
		t.Error("missing actual or configured revision", list)
	}
	review := execute(t, testStore, 0, "module", "resume", key)
	if !strings.Contains(review, pins[0]) || !strings.Contains(sourceSession(t), "Initial guidance") {
		t.Error(review)
	}
	approvedSource(t, "module", "resume", key)
	runRefresh(t)
	if got := sourceSession(t); !strings.Contains(got, "Updated guidance") {
		t.Fatal(got)
	}
	approvedSource(t, append(add, pins[1])...)
	if got := sourceSession(t); !strings.Contains(got, "Final guidance") {
		t.Fatal(got)
	}
}

func TestPinUpdateRetry(t *testing.T) {
	repo, _ := pinnedCatalogue(t, "Original")
	extra := noteFile(t, filepath.Dir(repo), "extra.md", "Before")
	publish := []string{"source", "init", repo, "--module", "rules", "--file", "extra=" + extra}
	approvedSource(t, publish...)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "extra")
	before := sourceGit(t, repo, "rev-parse", "HEAD")
	write(t, filepath.Dir(repo), "extra.md", "After")
	approvedSource(t, publish...)
	sourceGit(t, repo, "commit", "-am", "new pin")
	after := sourceGit(t, repo, "rev-parse", "HEAD")
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	privateHome(t)
	execute(t, testStore, 0, "sync", "--to", "claude,codex", "--apply")
	approvedSource(t, append(add, before, "--to", "claude")...)
	approvedSource(t, "module", "correct", "team/rules/shared", "--text", "Private correction")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(prefs.Config.Root, "cairn.json")
	original, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	update := slices.Concat(add, []string{strings.ToUpper(after)})
	ctx := t.Context()
	db, err := testStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	if _, err = db.DB.ExecContext(ctx, `CREATE TRIGGER stop_pin BEFORE UPDATE ON cairn_modules
 BEGIN SELECT RAISE(ABORT, 'interrupted'); END`); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 1, reviewedSource(t, update...)...)
	if _, err = db.DB.ExecContext(ctx, "DROP TRIGGER stop_pin"); err != nil {
		t.Fatal(err)
	}
	checkFile(t, manifest, string(original))

	// Block only the grant backup after the private row has been saved.
	files, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "modules", "*", "team", "rules.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	grant, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	name, err := filepath.Rel(prefs.PrivateDir, files[0])
	if err != nil {
		t.Fatal(err)
	}
	block := fmt.Sprintf("%x-%x.bak", sha256.Sum256([]byte(filepath.ToSlash(name))), sha256.Sum256(grant))
	dir := filepath.Join(prefs.PrivateDir, "backups", block)
	if err = os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 1, reviewedSource(t, update...)...)
	checkFile(t, manifest, string(original))
	checkFile(t, files[0], string(grant))
	got := execute(t, testStore, 0, "memory", "show", "team/rules/shared")
	if !strings.Contains(got, "Private correction") {
		t.Fatal(got)
	}
	execute(t, testStore, 0, "memory", "history", "team/rules/extra")
	execute(t, testStore, 1, "memory", "history", "team/rules/extra", "--diff", "1,2")
	// Leave the exact crash state after SQL commit, before either file was written.
	stop := fmt.Sprintf(`CREATE TRIGGER stop_rollback BEFORE UPDATE ON cairn_modules
 WHEN json_extract(NEW.snapshot, '$.current.commit') = '%s'
 BEGIN SELECT RAISE(ABORT, 'interrupted'); END`, before)
	if _, err = db.DB.ExecContext(ctx, stop); err != nil {
		t.Fatal(err)
	}
	stale := reviewedSource(t, update...)
	execute(t, testStore, 1, stale...)
	if err = os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	checkFile(t, manifest, string(original))
	checkFile(t, files[0], string(grant))
	execute(t, testStore, 1, "memory", "show", "team/rules/shared")
	execute(t, testStore, 1, stale...)
	execute(t, testStore, 1, append(update, "--to", "codex")...)
	write(t, prefs.Config.Root, "cairn.json", strings.ReplaceAll(string(original), "claude", "codex"))
	execute(t, testStore, 1, update...)
	write(t, prefs.Config.Root, "cairn.json", string(original))
	retry := reviewedSource(t, update...)
	execute(t, testStore, 0, "memory", "add", "Unrelated note")
	execute(t, testStore, 0, "sync")
	changed, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	execute(t, testStore, 1, retry...)
	codex := startWithStore(t, "codex", unavailable)
	if strings.Contains(codex, "Private correction") {
		t.Fatal("exposed the correction before retry")
	}
	approvedSource(t, update...)
	checkFile(t, manifest, strings.Replace(string(changed), before, after, 1))
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, after) {
		t.Fatal(got)
	}
	if !strings.Contains(sourceSession(t), "Private correction") || startWithStore(t, "codex", unavailable) != codex {
		t.Fatal("retry changed the correction or recipients")
	}
	execute(t, testStore, 0, "memory", "history", "team/rules/extra", "--diff", "1,2")
	execute(t, testStore, 0, "memory", "history", "team/rules/shared", "--diff", "1,2")
	if receipts, err := filepath.Glob(filepath.Join(prefs.PrivateDir, "pin-*")); err != nil || len(receipts) != 0 {
		t.Fatal(receipts, err)
	}
}

func TestPinSiblings(t *testing.T) {
	repo, _ := pinnedCatalogue(t, "Rules")
	file := noteFile(t, filepath.Dir(repo), "setup.md", "Install instructions")
	approvedSource(t, "source", "init", repo, "--module", "setup", "--file", "install="+file)
	sourceGit(t, repo, "add", ".")
	sourceGit(t, repo, "commit", "-m", "setup")
	before := sourceGit(t, repo, "rev-parse", "HEAD")
	write(t, repo, "README.md", "Update")
	sourceGit(t, repo, "add", "README.md")
	sourceGit(t, repo, "commit", "-m", "readme")
	after := sourceGit(t, repo, "rev-parse", "HEAD")
	home := privateHome(t)
	all := []string{"source", "add", repo, "--as", "team", "--module", "rules,setup", "--ref"}
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	approvedSource(t, append(all, before, "--to", "claude")...)
	execute(t, testStore, 1, "source", "add", repo, "--as", "team", "--module", "rules", "--ref", after)
	t.Run("host", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		execute(
			t,
			testStore,
			1,
			"source",
			"add",
			"acme/other",
			"--as",
			"team",
			"--module",
			"rules,setup",
			"--ref",
			after,
		)
	})
	approvedSource(t, append(all, after)...)
	approvedSource(t, "module", "disable", "team/setup")
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "next pin")
	after = sourceGit(t, repo, "rev-parse", "HEAD")
	review := execute(t, testStore, 0, append(all, after)...)
	if !strings.Contains(review, "team/setup · disabled") || !strings.Contains(review, "r1 · disabled") {
		t.Fatal(review)
	}
	approvedSource(t, append(all, after)...)
	for _, got := range []string{sourceSession(t), startWithStore(t, "claude", unavailable)} {
		if !strings.Contains(got, "Rules") || strings.Contains(got, "Install instructions") {
			t.Fatal(got)
		}
	}
	if got := execute(t, testStore, 0, "module", "list"); !strings.Contains(got, "team/setup · disabled") {
		t.Fatal(got)
	}
	data, err := os.ReadFile(filepath.Join(home, ".cairn/cairn.json"))
	if err != nil || !strings.Contains(string(data), after) || !strings.Contains(string(data), "rules") ||
		!strings.Contains(string(data), "setup") {
		t.Fatal(string(data), err)
	}
}

func TestPinUpdateReviewedRollback(t *testing.T) {
	repo, first := pinnedCatalogue(t, "Initial guidance")
	author := filepath.Dir(repo)
	file := noteFile(t, author, "one.md", "Updated guidance")
	approvedSource(t, "source", "init", repo, "--module", "rules", "--file", "shared="+file)
	sourceGit(t, repo, "commit", "-am", "revise")
	second := sourceGit(t, repo, "rev-parse", "HEAD")

	home := privateHome(t)
	execute(t, testStore, 0, "sync", "--to", "claude", "--apply")
	add := []string{"source", "add", repo, "--as", "team", "--module", "rules", "--ref"}
	approvedSource(t, append(add, first, "--to", "claude", "--review-revisions")...)
	approvedSource(t, append(add, second)...)
	const key = "team/rules"
	approvedSource(t, "module", "accept", key+"/shared")
	approvedSource(t, "module", "rollback", key)
	if !strings.Contains(sourceSession(t), "Initial guidance") {
		t.Fatal("rollback lost the accepted copy")
	}
	target := filepath.Join(home, "share")
	export := []string{"config", "export", target, "--module", key, "--pin-for-sharing", "--apply"}
	list := execute(t, testStore, 0, "module", "list", "--json")
	if !strings.Contains(list, `"configured_pin":"`+second+`"`) || strings.Contains(list, `"commit":"`+second+`"`) {
		t.Error("local snapshot claimed to match the configured pin", list)
	}
	execute(t, testStore, 1, export...)
	approvedSource(t, "module", "resume", key)
	if r := runRefresh(t); r.ModuleReview != 1 || strings.Contains(sourceSession(t), key) {
		t.Fatal("resume bypassed revision review", r)
	}
	execute(t, testStore, 1, export...)
	approvedSource(t, "module", "accept", key+"/shared")
	if !strings.Contains(sourceSession(t), "Updated guidance") {
		t.Fatal("approved revision unavailable")
	}
	execute(t, testStore, 0, export...)
	privateHome(t)
	execute(t, testStore, 0, "sync")
	reviews, err := cli.InspectSources(t.Context(), target)
	if err != nil || len(reviews) != 1 || reviews[0].Code == "" {
		t.Fatal(reviews, err)
	}
	approvedSource(t, "source", "review", key, "--from", target, "--fetch", reviews[0].Code, "--folder", repo)
	if got := execute(t, testStore, 0, "memory", "show", key+"/shared"); !strings.Contains(got, "Updated guidance") {
		t.Fatal("subscriber received a different revision", got)
	}
}
