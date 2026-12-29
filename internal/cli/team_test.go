package cli_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/mappers/claude"
	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	teamFile = ".claude/rules/docs.md"
	teamText = "---\npaths: ['docs/**']\n---\nUse a checklist.\n"
)

func TestTeamSuggestions(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	const preference = "Use a short review summary"
	write(
		t,
		home,
		".cairn/"+ruleFile,
		"version=1\nproject='garden'\n[[rules]]\nsource='claude'\ntext='"+preference+"'\n",
	)
	scope := models.Scope{Project: "garden"}
	doc := markdown.Document("codex", "AGENTS.md", scope, models.Guidance, []byte("Run the project checks.\n"))
	doc.Extensions["cairn.managed"] = "codex"
	private := markdown.Document("codex", "AGENTS.md", models.Scope{}, models.Guidance, []byte("Private default"))
	plan := filesystem.NewPlan(filepath.Join(home, ".cairn"))
	if err := dotfiles.Import(plan, []models.Artifact{doc, private}); err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	key := copyKey(t)
	items, err := cli.TeamSuggestions(t.Context(), nil)
	if err != nil || len(items) != 2 || items[0].Key != key || items[1].Key != doc.ID {
		t.Fatal("unexpected selection", items, err)
	}
	dir := filepath.Join(home, "style")
	args := reviewedSource(t, "team", "offer", doc.ID, key, "--output", dir)
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("preview wrote output")
	}
	runProject(t, 0, args...)
	runProject(t, 1, args...)
	raw, err := os.ReadFile(filepath.Join(dir, "cairn.json"))
	if err != nil || strings.Contains(string(raw), "cairn.managed") || strings.Contains(string(raw), private.ID) {
		t.Fatal("export included personal settings or approvals", err)
	}
	if _, err = os.Stat(filepath.Join(dir, "settings.toml")); !os.IsNotExist(err) {
		t.Fatal("settings travelled")
	}
	_, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	write(t, dir, "settings.toml", "providers=['other']\n")
	before := runProject(t, 0, "agent", "session-start", "codex")
	metadata := runProject(t, 0, "team", "list", "--from", dir, "--json")
	if strings.Contains(metadata, preference) || strings.Contains(metadata, dir) {
		t.Fatal("private review in metadata")
	}
	pending := reviewedSource(t, "team", "accept", "style/"+key, "--from", dir)
	document := reviewedSource(t, "team", "accept", "style/"+doc.ID, "--from", dir, "--to", "codex")
	runRefresh(t)
	if len(suggestions(t).Items) > 0 || runProject(t, 0, "agent", "session-start", "codex") != before {
		t.Fatal("preview affected agent startup")
	}
	if _, err = os.Stat(filepath.Join(repo, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatal("preview wrote a provider file")
	}
	runProject(t, 0, pending...)
	runProject(t, 1, pending...)
	rules := suggestions(t)
	if len(rules.Items) != 1 || rules.Items[0].Text != preference || len(rules.Items[0].Targets) != 0 ||
		strings.Contains(runProject(t, 0, "agent", "session-start", "codex"), preference) {
		t.Fatal("expected inactive suggestion")
	}
	runProject(t, 0, "preferences", "approve", rules.Items[0].ID, "1", "codex")
	if !strings.Contains(runProject(t, 0, "agent", "session-start", "codex"), preference) {
		t.Fatal("recipient not activated")
	}
	runProject(t, 0, document...)
	if data, e := os.ReadFile(filepath.Join(repo, "AGENTS.md")); e != nil || string(data) != string(doc.Files[0].Data) {
		t.Fatal("missing project guidance", e)
	}
}

func TestTeamPlanRestorePreference(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	write(
		t,
		home,
		".cairn/"+ruleFile,
		"version=1\nproject='garden'\n[[rules]]\nsource='claude'\ntext='Keep reviews short'\n",
	)
	root := filepath.Join(home, "style")
	key := copyKey(t)
	approvedSource(t, "team", "offer", key, "--output", root)
	approvedSource(t, "team", "keep", "style/"+key, "--from", root)
	args := []string{"team", "accept", "style/" + key, "--from", root}
	approval := reviewedSource(t, args...)
	backup := filepath.Join(home, ".local/state/cairn/backups")
	write(t, home, ".local/state/cairn/backups", "unavailable")
	runProject(t, 1, approval...)
	saved := suggestions(t)
	if len(saved.Items) != 1 || len(saved.Items[0].Targets) != 0 {
		t.Fatal(saved)
	}
	if !strings.Contains(runProject(t, 0, "team", "list", "--from", root), "Kept local") {
		t.Fatal("lost prior decision")
	}
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, approval...)
	retry := reviewedSource(t, args...)
	runProject(t, 0, "preferences", "approve", saved.Items[0].ID, "1", "codex")
	runProject(t, 1, retry...)
	saved = suggestions(t)
	approvedSource(t, args...)
	if !reflect.DeepEqual(suggestions(t), saved) {
		t.Fatal("retry changed the private suggestion")
	}
	if !strings.Contains(runProject(t, 0, "team", "list", "--from", root), "Previously accepted") {
		t.Fatal("missing decision after retry")
	}
	if strings.Contains(runProject(t, 0, args...), "--approve") {
		t.Fatal("accepted a duplicate preference")
	}
}

func TestTeamPlanInstall(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	item, err := claude.Rule(teamFile, models.Scope{Project: "garden"}, []byte(teamText))
	if err != nil {
		t.Fatal(err)
	}
	first, second := filepath.Join(home, "design"), filepath.Join(home, "writers")
	plan := filesystem.NewPlan(filepath.Join(home, ".cairn"))
	if err = dotfiles.Import(plan, []models.Artifact{item}); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{first, second} {
		approvedSource(t, "team", "offer", item.ID, "--output", root)
	}
	write(t, second, item.Path, strings.Replace(teamText, "checklist", "table", 1))
	args := []string{"team", "accept", "design/" + item.ID, "--from", first, "--from", second, "--to", "claude"}
	wrong := runProject(t, 0, append(args[:len(args)-1:len(args)-1], "codex")...)
	if !strings.Contains(wrong, "selector") || strings.Contains(wrong, "--approve") {
		t.Fatal(wrong)
	}
	view := runProject(t, 0, args...)
	for _, want := range []string{"writers/", "-Use a table.", "+Use a checklist.", "docs/**", "Recipient · claude"} {
		if !strings.Contains(view, want) {
			t.Fatal(view)
		}
	}
	approval := reviewedSource(t, args...)
	write(t, first, item.Path, teamText+"Changed wording only")
	runProject(t, 1, approval...)
	write(t, first, item.Path, teamText)
	write(t, repo, teamFile, "My local guidance")
	runProject(t, 1, approval...)
	override := runProject(t, 0, args...)
	if !strings.Contains(override, "-My local guidance") || !strings.Contains(override, "Local override") ||
		strings.Contains(override, "team remove") {
		t.Fatal(override)
	}
	approvedSource(t, "team", "keep", "design/"+item.ID, "--from", first)
	if !strings.Contains(runProject(t, 0, "team", "list", "--from", first), "Kept local") {
		t.Fatal("forgot decision")
	}
	name := filepath.Join(repo, teamFile)
	if err = os.Remove(name); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(home, ".local/state/cairn/backups")
	write(t, home, ".local/state/cairn/backups", "unavailable")
	runProject(t, 1, reviewedSource(t, args...)...)
	if err := os.Remove(backup); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("left a rule without a receipt", err)
	}
	write(t, repo, teamFile, teamText)
	if !strings.Contains(runProject(t, 0, args...), "Local override") {
		t.Fatal("accepted an identical unmanaged file")
	}
	if err := os.Remove(name); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, args...)
	if data, e := os.ReadFile(name); e != nil || string(data) != teamText {
		t.Fatal("rule changed on transfer", e)
	}
}

func TestTeamRequestSelection(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	scope := models.Scope{Project: "garden"}
	first, second := filepath.Join(home, "design"), filepath.Join(home, "writers")
	const design = "---\npaths: ['manual/**', 'docs/**']\n---\nUse a checklist.\n"
	const writers = "---\npaths: ['docs/**', 'manual/**']\n---\nUse a table.\n"
	item, err := claude.Rule(teamFile, scope, []byte(design))
	if err != nil {
		t.Fatal(err)
	}
	other, err := claude.Rule(
		".claude/rules/style.md",
		scope,
		[]byte(writers),
	)
	if err != nil {
		t.Fatal(err)
	}
	third := filepath.Join(home, "guides")
	subset, err := claude.Rule(".claude/rules/guide.md", scope, []byte(teamText))
	if err != nil {
		t.Fatal(err)
	}
	for root, doc := range map[string]models.Artifact{first: item, second: other, third: subset} {
		plan := filesystem.NewPlan(root)
		if err = dotfiles.Import(plan, []models.Artifact{doc}); err != nil {
			t.Fatal(err)
		}
		if err = plan.Apply(""); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{
		"team",
		"accept",
		"design/" + item.ID,
		"--from",
		first,
		"--from",
		second,
		"--from",
		third,
		"--to",
		"claude",
	}
	view := runProject(t, 0, args...)
	if !strings.Contains(view, "writers/"+other.ID) || !strings.Contains(view, "-Use a table.") ||
		strings.Contains(view, "guides/"+subset.ID) {
		t.Fatal(view)
	}
	approval := reviewedSource(t, args...)
	write(t, second, other.Path, strings.Replace(writers, "table", "diagram", 1))
	runProject(t, 1, approval...)
	if _, err = os.Stat(filepath.Join(repo, teamFile)); !os.IsNotExist(err) {
		t.Fatal("stale comparison wrote project guidance")
	}
	approvedSource(t, args...)
	checkFile(t, filepath.Join(repo, teamFile), design)
}

func TestTeamPlanApply(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	item, err := claude.Rule(teamFile, models.Scope{Project: "garden"}, []byte(teamText))
	if err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(home, "design")
	plan := filesystem.NewPlan(first)
	if err = dotfiles.Import(plan, []models.Artifact{item}); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	args := []string{"team", "accept", "design/" + item.ID, "--from", first, "--to", "claude"}
	approvedSource(t, args...)
	name := filepath.Join(repo, teamFile)
	approval := reviewedSource(t, args...)
	changed := strings.Replace(teamText, "docs/", "notes/", 1)
	write(t, first, item.Path, changed)
	runProject(t, 1, args...)
	m, _, err := dotfiles.Load(filesystem.NewPlan(first))
	if err != nil {
		t.Fatal(err)
	}
	m.Entries[0].Activation = strings.Replace(item.Activation, "docs/", "notes/", 1)
	m.Entries[0].Revision++
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	write(t, first, "cairn.json", string(raw))
	runProject(t, 1, approval...)
	if !strings.Contains(runProject(t, 0, "team", "list", "--from", first), "Pending") {
		t.Fatal("applied a stale decision")
	}
	runRefresh(t)
	if data, e := os.ReadFile(name); e != nil || string(data) != teamText {
		t.Fatal("automatic upstream update", e)
	}
	approvedSource(t, args...)
	if data, e := os.ReadFile(name); e != nil || string(data) != changed {
		t.Fatal("missing approved update", e)
	}
}

func TestTeamPlanInstallEdited(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	item := markdown.Document(
		"claude",
		"CLAUDE.md",
		models.Scope{Project: "garden"},
		models.Guidance,
		[]byte("First version"),
	)
	source := filepath.Join(home, "design")
	plan := filesystem.NewPlan(source)
	if err := dotfiles.Import(plan, []models.Artifact{item}); err != nil {
		t.Fatal(err)
	}
	if err := plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	accept := []string{"team", "accept", "design/" + item.ID, "--from", source, "--to", "claude"}
	approvedSource(t, accept...)
	write(t, repo, "CLAUDE.md", "Local edit")
	write(t, source, item.Path, "New version")
	name, saved := filepath.Join(repo, "CLAUDE.md"), filepath.Join(home, "saved.md")
	checkBlocked := func() {
		t.Helper()
		view := runProject(t, 0, accept...)
		if !strings.Contains(view, "cairn team remove FILE --to claude") || strings.Contains(view, "--approve") {
			t.Fatal(view)
		}
	}
	checkBlocked()
	checkFile(t, name, "Local edit")
	if err := os.Rename(name, saved); err != nil {
		t.Fatal(err)
	}
	checkBlocked()
	approvedSource(t, "team", "remove", "CLAUDE.md", "--to", "claude")
	approvedSource(t, accept...)
	checkFile(t, name, "New version")
	checkFile(t, saved, "Local edit")
}

func TestTeamPlanWithdraw(t *testing.T) {
	home, repo := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	item, err := claude.Rule(teamFile, models.Scope{Project: "garden"}, []byte(teamText))
	if err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(home, "design")
	plan := filesystem.NewPlan(source)
	if err = dotfiles.Import(plan, []models.Artifact{item}); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	approvedSource(t, "team", "accept", "design/"+item.ID, "--from", source, "--to", "claude")
	name := filepath.Join(repo, teamFile)
	remove := []string{"team", "remove", teamFile, "--to", "claude"}
	approval := reviewedSource(t, remove...)
	write(t, repo, teamFile, "Edited locally")
	runProject(t, 1, approval...)
	if !strings.Contains(runProject(t, 0, remove...), "edited locally") {
		t.Fatal("expected withdrawal warning")
	}
	if data, e := os.ReadFile(name); e != nil || string(data) != "Edited locally" {
		t.Fatal("edited copy lost", e)
	}
	write(t, repo, teamFile, teamText)
	approvedSource(t, remove...)
	if _, err = os.Stat(name); !os.IsNotExist(err) {
		t.Fatal("file not withdrawn")
	}
}

func TestTeamRequestReview(t *testing.T) {
	home, _ := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	item, err := claude.Rule(teamFile, models.Scope{Project: "garden"}, []byte(teamText))
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(home, "team")
	plan := filesystem.NewPlan(root)
	if err = dotfiles.Import(plan, []models.Artifact{item}); err != nil {
		t.Fatal(err)
	}
	if err = plan.Apply(""); err != nil {
		t.Fatal(err)
	}
	request := cli.TeamRequest{
		Action:  "accept",
		Folders: []string{root},
		Keys:    []string{"team/" + item.ID},
		To:      "claude",
	}
	original, err := request.Review(t.Context(), switchStore)
	if err != nil || original.Blocked {
		t.Fatal(original.Details(), err)
	}
	for _, body := range []string{
		strings.Replace(teamText, "paths:", "hooks: []\npaths:", 1),
		strings.Replace(teamText, "docs/", "../", 1),
		teamText + "@other.md",
		teamText + "token=private",
	} {
		write(t, root, item.Path, body)
		if _, err = request.Review(t.Context(), switchStore); err == nil {
			t.Fatal("accepted unsafe rule")
		}
	}
	write(t, root, item.Path, teamText)
	write(t, root, ruleFile, "version=1\nproject='garden'\nrules=[]\napprovals=['claude']\n")
	if _, err = request.Review(t.Context(), switchStore); err == nil {
		t.Fatal("accepted permissions")
	}
	if err = os.Remove(filepath.Join(root, ruleFile)); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(filepath.Join(root, item.Path), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err = request.Review(t.Context(), switchStore); err == nil {
		t.Fatal("accepted executable document")
	}
	if err = os.Chmod(filepath.Join(root, item.Path), 0o600); err != nil {
		t.Fatal(err)
	}
	_, other := switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--project", "garden", "--apply")
	if err = original.Apply(t.Context(), switchStore); err == nil {
		t.Fatal("approval crossed checkouts")
	}
	if _, err = os.Stat(filepath.Join(other, teamFile)); !os.IsNotExist(err) {
		t.Fatal("wrote to another checkout")
	}
}
