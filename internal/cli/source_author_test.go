package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
)

func TestPublishChoices(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Private cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	ctx := t.Context()
	title := func(n models.Memory) string { return n.Content }
	choices, err := cli.PublishChoices(ctx, testStore, title)
	if err != nil || len(choices) != 1 || choices[0].EntryID != id ||
		!strings.Contains(
			choices[0].Label,
			"projects/garden · Portable memory · Private cedar",
		) || choices[0].Selected {
		t.Fatal(choices, err)
	}
	runProject(t, 0, "memory", "update", "--revision", "1", id, "Private willow")
	choices, err = cli.PublishChoices(ctx, testStore, title)
	if err != nil || len(choices) != 2 || choices[0].Selected || choices[0].Explicit ||
		!strings.Contains(choices[0].Label, "Private cedar") || !choices[1].Explicit || choices[1].Selected ||
		!strings.Contains(choices[1].Label, "Private memory · Private willow") {
		t.Fatal(choices, err)
	}
	choices[1].Selected = true
	opts := cli.PublishOptions{Dir: filepath.Join(home, "team"), Module: "trees", Licence: "Internal use"}
	p, err := cli.PreparePublication(ctx, testStore, opts, choices)
	if err != nil || p.Updating || !strings.Contains(p.Preview, "Private willow") ||
		strings.Contains(p.Preview, "Private cedar") || !strings.Contains(p.Example, "Internal use") {
		t.Fatal(p.Preview, p.Example, err)
	}
	runProject(t, 0, "memory", "update", "--revision", "2", id, "Private oak")
	if p.Apply(ctx) == nil {
		t.Fatal("accepted stale private memory")
	}
	if _, err = os.Stat(opts.Dir); !os.IsNotExist(err) {
		t.Fatal("wrote a stale review", err)
	}
	choices[0].Selected = true
	if _, err = cli.PreparePublication(ctx, testStore, opts, choices); err == nil {
		t.Fatal("accepted two revisions")
	}
	write(t, home, ".cairn/projects/garden/notes/"+id+".md", "Cedar\npassword=synthetic-private-value")
	choices, err = cli.PublishChoices(ctx, nil, title)
	if err != nil || len(choices) != 1 || !strings.Contains(choices[0].Label, "Portable memory · "+id) {
		t.Fatal("exposed a sensitive note in the picker", err)
	}
}

func TestPreparePublication(t *testing.T) {
	home := privateHome(t)
	id := strings.Fields(runProject(t, 0, "memory", "add", "--project", "garden", "Use cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	const manifest = ".cairn/cairn.json"
	data, err := os.ReadFile(filepath.Join(home, manifest))
	var m models.Manifest
	if err != nil || json.Unmarshal(data, &m) != nil || len(m.Entries) != 1 {
		t.Fatal("invalid fixture", err)
	}
	e := &m.Entries[0]
	e.Tags = []string{"timber"}
	e.Targets = []string{"codex"}
	e.Extensions = map[string]string{"cairn.module": "source/garden/trees", "native.path": "memory/trees.md"}
	data, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, manifest, string(data))
	ctx := t.Context()
	choices, err := cli.PublishChoices(ctx, nil, nil)
	if err != nil || len(choices) != 1 || !strings.Contains(choices[0].Label, "timber") {
		t.Fatal(choices, err)
	}
	choices[0].Selected = true
	opts := cli.PublishOptions{Dir: filepath.Join(home, "team"), Module: "trees"}
	p, err := cli.PreparePublication(ctx, nil, opts, choices)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"source/garden/trees", "permission", "timber", "codex", "Use cedar", "native.path", "memory/trees.md"} {
		if !strings.Contains(p.Preview, part) {
			t.Fatal("missing", part, p.Preview)
		}
	}
	if err = p.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	snapshot, err := modules.Check(ctx, opts.Dir)
	if err != nil || len(snapshot.Modules) != 1 || len(snapshot.Modules[0].Entries) != 1 {
		t.Fatal(snapshot, err)
	}
	got := snapshot.Modules[0].Entries[0]
	if got.ID != id || got.Scope != e.Scope || got.Source != e.Source || len(got.Targets) != 1 ||
		got.Targets[0] != "codex" || got.Extensions["cairn.module"] != "source/garden/trees" ||
		got.Extensions["native.path"] != "memory/trees.md" {
		t.Fatal(got)
	}
	checkFile(t, filepath.Join(home, manifest), string(data))
	p, err = cli.PreparePublication(ctx, nil, opts, choices)
	if err != nil || !p.Updating {
		t.Fatal("did not detect existing module", err)
	}
	write(t, opts.Dir, "modules/trees/memories/"+id+".md", "Manual edit")
	if p.Apply(ctx) == nil {
		t.Fatal("overwrote manual edit")
	}
	checkFile(t, filepath.Join(opts.Dir, "modules/trees/memories", id+".md"), "Manual edit")
	e.Extensions["token"] = "synthetic-credential"
	data, err = json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	write(t, home, manifest, string(data))
	opts.Dir = filepath.Join(home, "second")
	p, err = cli.PreparePublication(ctx, nil, opts, choices)
	if err == nil || strings.Contains(err.Error()+p.Preview, "synthetic-credential") {
		t.Fatal("exposed sensitive metadata")
	}
	runProject(t, 1, "source", "init", opts.Dir, "--module", opts.Module, "--memory", id)
}

func TestPublicationApply(t *testing.T) {
	home := privateHome(t)
	t.Chdir(home)
	ctx := t.Context()
	runProject(t, 0, "memory", "add", "Private cedar")
	choices, err := cli.PublishChoices(ctx, testStore, nil)
	if err != nil || len(choices) != 1 {
		t.Fatal(choices, err)
	}
	choices[0].Selected = true
	opts := cli.PublishOptions{Dir: "team", Module: "trees"}
	dir, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"created", "replaced"} {
		p, issue := cli.PreparePublication(ctx, testStore, opts, choices)
		if issue != nil || !strings.Contains(p.Preview, filepath.Base(dir)) ||
			!strings.Contains(p.Example, "Run from") || !strings.Contains(p.Example, filepath.Base(dir)) {
			t.Fatal(p.Preview, p.Example, issue)
		}
		if change == "replaced" {
			if err = os.Rename(opts.Dir, "previous"); err != nil {
				t.Fatal(err)
			}
		}
		if err = os.Mkdir(opts.Dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if p.Apply(ctx) == nil {
			t.Fatal("accepted", change, "directory")
		}
		if files, issue := os.ReadDir(opts.Dir); issue != nil || len(files) != 0 {
			t.Fatal("wrote to unreviewed directory", files, issue)
		}
	}
}

func TestSourceAuthorCommands(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 1, "source", "init", "~/team", "--module", "review")
	for _, dir := range []string{".cairn", ".cairn/team", ".codex", ".local/state/cairn/team", "team/.git/tmp"} {
		runProject(t, 1, "source", "init", filepath.Join(home, dir), "--module", "review")
	}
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
		!strings.Contains(report, "cairn source add acme/team --as team --module migration\n") ||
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

func TestSourceInitLicence(t *testing.T) {
	home := privateHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "migration.md", "Add columns first")
	args := []string{"source", "init", dir, "--module", "migration", "--file", file}
	terms := slices.Concat(args, []string{"--licence", "Internal use"})
	preview := runProject(t, 0, terms...)
	for _, want := range []string{"Local directory", "Internal use", "README only", "Settings, subscriptions, caches and grants stay local."} {
		if !strings.Contains(preview, want) {
			t.Fatal("missing", want, preview)
		}
	}
	raw := runProject(t, 0, append(terms, "--json")...)
	var review struct {
		Approval string `json:"approval"`
	}
	if json.Unmarshal([]byte(raw), &review) != nil || review.Approval == "" {
		t.Fatal(raw)
	}
	for _, private := range []string{"Internal use", "Add columns first", home} {
		if strings.Contains(raw, private) {
			t.Fatal("unredacted review", raw)
		}
	}
	runProject(t, 1, append(args, "--licence", "Different", "--approve", review.Approval)...)
	runProject(t, 1, append(args, "--approve", review.Approval)...)
	runProject(t, 1, append(args, "--licence", "password=synthetic", "--json")...)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("unapproved publication", err)
	}
	saved := runProject(t, 0, append(terms, "--approve", review.Approval)...)
	if !strings.Contains(saved, "Internal use") ||
		!strings.Contains(saved, "cairn source add ./ --as team --module migration") {
		t.Fatal(saved)
	}
	for _, name := range []string{"cairn.modules.json", "modules/migration/cairn.json"} {
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || strings.Contains(string(raw), "Internal use") {
			t.Fatal("README terms in catalogue", name, err)
		}
	}
}

func TestAuthorBundle(t *testing.T) {
	home, _ := switchHome(t)
	projectSkill(t, home, "exports", "review", "")
	dir := filepath.Join(home, "exports", "review")
	args := []string{"source", "init", filepath.Join(home, "team"), "--module", "migration", "--json", "--bundle"}
	want := runProject(t, 0, append(args, dir)...)
	t.Chdir(filepath.Dir(dir))
	for _, path := range []string{"review", "review/", dir + "/"} {
		if got := runProject(t, 0, append(args, path)...); got != want {
			t.Fatalf("different preview for %q: %s", path, got)
		}
	}
	t.Run("link", func(t *testing.T) {
		projectSkill(t, home, "exports/real", "review", "")
		if err := os.Mkdir("real/leaf", 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink("real/leaf", "via"); err != nil {
			t.Skip(err)
		}
		runProject(t, 1, append(args, "via/../review/")...)
	})
	t.Chdir(dir)
	runProject(t, 1, append(args, "")...)
	if got := runProject(t, 0, append(args, ".")...); got != want {
		t.Fatalf("different preview for current directory: %s", got)
	}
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

func TestPublishRemovals(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "team")
	file := noteFile(t, home, "checks.md", "Check uploads")
	projectSkill(t, home, "exports", "review", "")
	bundle := filepath.Join(home, "exports/review")
	write(t, bundle, "guide.md", "Old guide")
	args := []string{"source", "init", dir, "--module", "team", "--bundle", bundle}
	approvedSource(t, append(args, "--file", "checks="+file)...)
	if err := os.Remove(filepath.Join(bundle, "guide.md")); err != nil {
		t.Fatal(err)
	}
	args = append(args, "--remove", "checks")
	const memory = "modules/team/memories/checks.md"
	const asset = "modules/team/skills/review/guide.md"
	preview := runProject(t, 0, args...)
	if !strings.Contains(preview, "Remove file "+memory+"\nRemove file "+asset+"\n") ||
		!strings.Contains(preview, "Old guide") {
		t.Fatal(preview)
	}
	redacted := runProject(t, 0, append(args, "--json")...)
	var report struct {
		RemovedFileCount int `json:"removed_file_count"`
	}
	if json.Unmarshal([]byte(redacted), &report) != nil || report.RemovedFileCount != 2 ||
		strings.Contains(redacted, "guide") {
		t.Fatal(redacted)
	}
	checkFile(t, filepath.Join(dir, memory), "Check uploads")
	checkFile(t, filepath.Join(dir, asset), "Old guide")
	approvedSource(t, args...)
	for _, name := range []string{memory, asset} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal(name, err)
		}
	}
	checkFile(t, filepath.Join(dir, "modules/team/skills/review/notes.md"), "Read me")
	runProject(t, 0, "source", "check", dir)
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
		!strings.Contains(command, "--skills") || strings.Contains(command, "--to") {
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

func TestSourceCheckPin(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	dir := t.TempDir()
	if err := os.CopyFS(filepath.Join(dir, "team"), os.DirFS("../repository/modules/testdata/catalogue")); err != nil {
		t.Fatal(err)
	}
	sourceGit(t, dir, "init", "--template=", "-b", "main")
	sourceGit(t, dir, "add", "team")
	sourceGit(t, dir, "commit", "-m", "initial")
	home := privateHome(t)
	t.Chdir(dir)
	ref := sourceGit(t, dir, "rev-parse", "HEAD")
	report := execute(t, testStore, 0, "source", "check", ".", "--ref", ref, "--path", "team")
	const add = "source add ./ --as team --module onboarding,go-standards,review-skills --ref "
	command := add + ref + " --path team --skills"
	if !strings.Contains(report, "cairn "+command+"\n") {
		t.Fatal(report)
	}
	approvedSource(t, strings.Fields(command)...)
	approvedSource(t, "source", "add", "./", "--as", "team", "--module", "onboarding", "--to", "codex")
	approvedSource(t, "module", "disable-skills", "team/review-skills")

	sourceGit(t, dir, "commit", "--allow-empty", "-m", "new pin")
	ref = sourceGit(t, dir, "rev-parse", "HEAD")
	report = execute(t, testStore, 0, "source", "check", ".", "--ref", ref, "--path", "team")
	command = add + ref + " --path team"
	if !strings.Contains(report, "cairn "+command+"\n") {
		t.Fatal(report)
	}
	approvedSource(t, strings.Fields(command)...)
	raw, err := os.ReadFile(filepath.Join(home, ".cairn/cairn.json"))
	var m models.Manifest
	if err != nil || json.Unmarshal(raw, &m) != nil || len(m.Plugins) != 1 || m.Plugins[0].Ref != ref ||
		len(m.Plugins[0].Modules) != 3 {
		t.Fatal(string(raw), err)
	}
	for _, module := range m.Plugins[0].Modules {
		want := ""
		if module.ID == "onboarding" {
			want = "codex"
		}
		wantSkills := module.ID != "review-skills"
		if module.Skills != wantSkills || strings.Join(module.Providers, ",") != want {
			t.Fatal(module)
		}
	}
}
