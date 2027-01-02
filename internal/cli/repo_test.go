package cli_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
)

func TestRepoBackup(t *testing.T) {
	home := privateHome(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	remote := filepath.Join(t.TempDir(), "bare")
	init := exec.CommandContext(t.Context(), "git", "init", "--bare", "--template=", remote)
	init.Dir = home
	init.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=" + home,
		"GIT_CONFIG_GLOBAL=" + os.DevNull,
		"GIT_CONFIG_NOSYSTEM=1",
	}
	if err := init.Run(); err != nil {
		t.Fatal(err)
	}
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	note := privateVersion(t, id)
	const preference = "projects/garden/preferences.toml"
	const rule = "version = 1\nproject = 'garden'\n\n[[rules]]\nsource = 'codex'\ntext = 'Check formatting'\n"
	write(t, home, ".cairn/"+preference, rule)
	runProject(t, 1, "repo", "set", remote, "--branch", "main")
	runProject(t, 1, "repo", "set", "https://fake:SECRET@example.org/repo")
	runProject(t, 0, "repo", "set", remote, "--branch", "working")
	preview := runProject(t, 0, "repo", "push", "--dry-run", "--json")
	p := checkBackupPreview(t, preview, home, remote, note.Content, preference)
	runProject(t, 1, "repo", "push", "--approve", "wrong")
	prefs, err := config.ReadSettings("")
	if err != nil || cli.LastRepoPush(prefs) != "No Git push recorded here" {
		t.Fatal("preview or rejected approval recorded as a push", err)
	}
	result := runProject(t, 0, "repo", "push", "--approve", p.Approval)
	if last := cli.LastRepoPush(prefs); !strings.Contains(last, "UTC · working · "+remote+"/.cairn") {
		t.Fatal("missing Git backup time or destination", last)
	}
	if !strings.Contains(result, "Working branch working") || !strings.Contains(result, note.Path) ||
		!strings.Contains(result, "Direct Git backup · ~/.cairn") {
		t.Fatal(result)
	}
	again := runProject(t, 0, "repo", "push")
	if !strings.Contains(again, "No changes") {
		t.Fatal(again)
	}
	target := filepath.Join(t.TempDir(), "restore")
	preview = runProject(t, 0, "repo", "restore", target, "--json")
	var revision struct {
		Commit string `json:"commit"`
	}
	err = json.Unmarshal([]byte(preview), &revision)
	if err != nil || revision.Commit == "" || strings.Contains(preview, note.Content) ||
		strings.Contains(preview, home) || strings.Contains(preview, remote) {
		t.Fatal("invalid restore preview", err)
	}
	summary := runProject(t, 0, "repo", "restore", target)
	if !strings.Contains(summary, "--apply --commit "+revision.Commit) || !strings.Contains(summary, preference) ||
		strings.Contains(summary, "Check formatting") {
		t.Fatal(summary)
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("preview wrote restored files")
	}
	second := strings.Fields(runProject(t, 0, "memory", "add", "Remember fir"))[0]
	runProject(t, 0, "memory", "push", second)
	preview = runProject(t, 0, "repo", "push", "--dry-run", "--json")
	if err := json.Unmarshal([]byte(preview), &p); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "push", "--approve", p.Approval)
	runProject(t, 1, "repo", "restore", target, "--apply", "--commit", revision.Commit)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("moved branch wrote restored files")
	}
	preview = runProject(t, 0, "repo", "restore", target, "--json")
	if err := json.Unmarshal([]byte(preview), &revision); err != nil {
		t.Fatal(err)
	}
	runProject(t, 0, "repo", "restore", target, "--apply", "--commit", revision.Commit)
	checkFile(t, filepath.Join(target, note.Path), note.Content)
	checkFile(t, filepath.Join(target, preference), rule)
	checkFile(t, filepath.Join(target, privateVersion(t, second).Path), "Remember fir")
	requireNoSetupFiles(t, target, "repo.json")
}

func TestRepoBackupNewBranch(t *testing.T) {
	home, repo := projectHome(t)
	remote := filepath.Join(home, "bare")
	sourceGit(t, repo, "clone", "--bare", "--no-local", ".", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember oak"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "repo", "set", remote)
	approvedSource(t, "repo", "push")

	// The base contains all the same files, but the working branch is new.
	runProject(t, 0, "repo", "set", remote, "--base", "cairn", "--branch", "copy")
	prefs, err := config.ReadSettings("")
	if err != nil || cli.LastRepoPush(prefs) != "No Git push recorded here" {
		t.Fatal("changed destination retained an unrelated push", err)
	}
	p, err := cli.PrepareRepoPush(t.Context())
	if err != nil || !p.Empty() || p.Tips.Head != "" || !p.NeedsApproval() {
		t.Fatal("expected a new branch with no file changes", err)
	}
	if err := p.Apply(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	last := cli.LastRepoPush(prefs)
	if !strings.Contains(last, "UTC · copy · "+remote+"/.cairn") {
		t.Fatal("missing push for a new branch", last)
	}
	runProject(t, 0, "repo", "set", remote, "--base", "cairn", "--branch", "copy")
	if got := cli.LastRepoPush(prefs); got != last {
		t.Fatal("saving the same destination lost its push", got)
	}
}

func TestLastRepoPush(t *testing.T) {
	privateHome(t)
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	const noPush = "No Git push recorded here"
	if got := cli.LastRepoPush(prefs); got != noPush {
		t.Fatal("missing binding", got)
	}
	const remote = "git@github.com:fixture/dotfiles.git"
	storage, err := prefs.GrantStorageID()
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{
		"github": remote, "storage": storage, "base": "main", "branch": "cairn", "folder": ".cairn",
		"review": true, "pushedAt": 1, "pushedBranch": "one-off",
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, prefs.PrivateDir, "repo.json", string(data))
	runProject(t, 0, "repo", "set", "--github", remote)
	if got := cli.LastRepoPush(prefs); got != "Last push 1970-01-01 00:00 UTC · one-off · "+remote+"/.cairn" {
		t.Fatal("saving the same GitHub destination lost the one-off branch", got)
	}
	runProject(t, 0, "repo", "set", remote)
	if got := cli.LastRepoPush(prefs); got != noPush {
		t.Fatal("changed route retained a push", got)
	}
	write(t, prefs.PrivateDir, "repo.json", "{")
	if got := cli.LastRepoPush(prefs); !strings.Contains(got, "unavailable") {
		t.Fatal("unreadable backup history", got)
	}
}

func checkBackupPreview(t *testing.T, preview, home, remote, content, preference string) cli.RepoPush {
	t.Helper()
	var p cli.RepoPush
	if err := json.Unmarshal(
		[]byte(preview),
		&p,
	); err != nil || p.Approval == "" || p.Route != "direct" || p.Source != "~/.cairn" ||
		strings.Contains(preview, home) || strings.Contains(preview, remote) ||
		strings.Contains(preview, content) || !strings.Contains(preview, preference) ||
		!strings.Contains(preview, "inactive") || strings.Contains(preview, "Check formatting") {
		t.Fatal(preview, err)
	}
	return p
}

const repoSSH = `#!/bin/sh
if test -n "${CLOSE_ON_FETCH:-}"; then echo CLOSED > "$HOME/cairn.state"; fi
case "$*" in
  *git-upload-pack*) exec git-upload-pack "$HOME/bare" ;;
  *git-receive-pack*) exec git-receive-pack "$HOME/bare" ;;
  *" -G "*) exit 0 ;;
  *) exit 1 ;;
esac
`

const repoGH = `#!/bin/sh
set -eu
for arg do
  case "$arg" in
    query=mutation*) create=yes ;;
    base=*) base=${arg#base=} ;;
    branch=*) branch=${arg#branch=} ;;
    *cedar*|*'Remember fir'*) exit 1 ;;
  esac
done
if [ "${create:-}" = yes ]; then
  echo "$branch" >> "$HOME/creates"
  test -z "${FAIL_CREATE:-}" || exit 1
  echo OPEN > "$HOME/$branch.state"
  echo '{"data":{"createPullRequest":{"pullRequest":{"number":4}}}}'
  exit
fi
cd "$HOME/bare"
tip=$(git rev-parse --verify "refs/heads/$base")
head=null
if oid=$(git rev-parse --verify "refs/heads/$branch" 2>/dev/null); then
  head='{"target":{"oid":"'$oid'"},"branchProtectionRule":null,"rules":{"totalCount":0}}'
else
  oid=$tip
fi
open='{"totalCount":0,"nodes":[]}'
history=$open
if test -f "$HOME/$branch.state"; then
  state=$(cat "$HOME/$branch.state")
  if [ "$state" = MERGED ]; then oid=$tip; fi
  nodes=$(printf '{"totalCount":1,"nodes":[{"number":4,"headRepository":{"id":"R_1"},"baseRefName":"%s",
    "headRefName":"%s","headRefOid":"%s","state":"%s","reviewDecision":"CHANGES_REQUESTED"}]}' \
    "$base" "$branch" "$oid" "$state")
  if [ "$state" = OPEN ]; then open=$nodes; else history=$nodes; fi
fi
printf '{"data":{"repository":{"id":"R_1","nameWithOwner":"fixture/dotfiles","defaultBranchRef":{"name":"main"},
  "base":{"target":{"oid":"%s"}},"head":%s,"open":%s,"history":%s}}}\n' "$tip" "$head" "$open" "$history"
`

func TestRestoreRepo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX fake ssh")
	}
	home, repo := projectHome(t)
	remote := filepath.Join(home, "bare")
	sourceGit(t, repo, "clone", "--bare", "--no-local", ".", remote)
	if err := os.WriteFile(filepath.Join(home, "ssh"), []byte(repoSSH), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	t.Setenv("XDG_CONFIG_HOME", home)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "repo", "set", remote)
	approvedSource(t, "repo", "push")
	head := sourceGit(t, remote, "rev-parse", "cairn")

	const address = "git@github.com:fixture/dotfiles.git"
	target := filepath.Join(t.TempDir(), "restore")
	runProject(t, 0, "repo", "set", "--github", address)
	if preview := runProject(t, 0, "repo", "restore", target); !strings.Contains(preview, "--apply --commit "+head) {
		t.Fatal(preview)
	}
	write(t, home, ".gitconfig", "[url \"git@example.invalid:mirror/\"]\ninsteadOf = git@github.com:fixture/\n")
	runProject(t, 1, "repo", "restore", target)
	runProject(t, 1, "repo", "restore", target, "--apply", "--commit", head)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("restored from a rewritten address")
	}
	runProject(t, 0, "repo", "set", address)
	runProject(t, 0, "repo", "restore", target)
	runProject(t, 0, "repo", "set", "--github", address)
	write(t, home, ".gitconfig", "[url \"git@example.invalid:mirror/\"]\npushInsteadOf = git@github.com:fixture/\n")
	next := sourceGit(t, remote, "commit-tree", "cairn^{tree}", "-p", head, "-m", "updated")
	sourceGit(t, remote, "update-ref", "refs/heads/cairn", next, head)
	runProject(t, 1, "repo", "restore", target, "--apply", "--commit", head)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatal("restored a changed branch")
	}
	runProject(t, 0, "repo", "restore", target, "--apply", "--commit", next)
	checkFile(t, filepath.Join(target, privateVersion(t, id).Path), "Remember cedar")
}

func TestPrepareRepoRestore(t *testing.T) {
	_, repo := projectHome(t)
	dir := t.TempDir()
	remote := filepath.Join(dir, "bare")
	write(t, repo, ".tmux.conf", "unrelated")
	sourceGit(t, repo, "add", ".tmux.conf")
	sourceGit(t, repo, "commit", "-m", "unrelated files")
	sourceGit(t, repo, "clone", "--bare", "--no-local", ".", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	entry := privateVersion(t, id)
	runProject(t, 0, "repo", "set", remote, "--branch", "review", "--path", "home/.cairn")
	approvedSource(t, "repo", "push")
	head := sourceGit(t, remote, "rev-parse", "review")
	sourceGit(t, remote, "update-ref", "refs/heads/main", head)
	sourceGit(t, remote, "branch", "-D", "review")

	home := privateHome(t)
	t.Chdir(home)
	runProject(t, 0, "repo", "set", remote, "--branch", "review", "--path", "home/.cairn")
	target := filepath.Join(home, "recovered")
	runProject(t, 1, "repo", "restore", target)
	runProject(t, 1, "repo", "restore", target, "--apply")
	runProject(t, 1, "repo", "restore", target, "--from", "main")
	runProject(t, 1, "repo", "restore", target, "--from", "base", "--apply", "--commit", head)
	raw := runProject(t, 0, "repo", "restore", target, "--from", "base", "--json")
	var plan cli.RepoRestore
	if err := json.Unmarshal([]byte(raw), &plan); err != nil || plan.Approval == "" || plan.Commit != head ||
		plan.From != "base" || plan.Branch != "main" || plan.Folder != "home/.cairn" ||
		strings.Contains(raw, entry.Content) || strings.Contains(raw, home) || strings.Contains(raw, remote) {
		t.Fatal(raw, err)
	}
	summary := runProject(t, 0, "repo", "restore", target, "--from", "base")
	resolved, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(summary, "Restore into "+filepath.Join(resolved, "recovered")+"\n") {
		t.Fatal(summary)
	}
	for _, want := range []string{"Branch main", head, entry.Path, "--from base --apply --approve " + plan.Approval} {
		if !strings.Contains(summary, want) {
			t.Fatal(summary)
		}
	}
	runProject(t, 1, "repo", "restore", target+"-other", "--from", "base", "--apply", "--approve", plan.Approval)
	apply := []string{"repo", "restore", target, "--from", "base", "--apply", "--approve", plan.Approval}
	runProject(t, 1, append(apply, "--commit", "wrong")...)
	review, err := cli.PrepareRepoRestore(t.Context(), target, "base")
	if err != nil {
		t.Fatal(err)
	}
	next := sourceGit(t, remote, "commit-tree", "main^{tree}", "-p", head, "-m", "advanced")
	sourceGit(t, remote, "update-ref", "refs/heads/main", next)
	runProject(t, 1, apply...)
	if review.Apply(t.Context()) == nil {
		t.Fatal("accepted a changed base with identical files")
	}
	requireNoSetupFiles(t, home, "recovered", "recovered-other")
	fresh, err := cli.PrepareRepoRestore(t.Context(), target, "base")
	if err != nil || fresh.Commit != next {
		t.Fatal("fresh review", err)
	}
	runProject(t, 0, "repo", "restore", target, "--from", "base", "--apply", "--approve", fresh.Approval)
	checkFile(t, filepath.Join(target, entry.Path), entry.Content)
	requireNoSetupFiles(t, target, ".tmux.conf", "repo.json", "memory-sync.json", "cairn.sqlite")
	requireNoSetupFiles(t, home, ".codex", ".claude", ".local/state/cairn/memory-sync.json")
	working, base, err := cli.RepoBranches()
	if err != nil || working != "review" || base != "main" {
		t.Fatal("restore changed the backup binding", err)
	}
}

func TestRepoRestore(t *testing.T) {
	home, repo := projectHome(t)
	remote := filepath.Join(home, "bare")
	sourceGit(t, repo, "clone", "--bare", "--no-local", ".", remote)
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 0, "repo", "set", remote)
	approvedSource(t, "repo", "push")
	sourceGit(t, remote, "update-ref", "refs/heads/main", "cairn")
	target := filepath.Join(home, "restore")
	review, err := cli.PrepareRepoRestore(t.Context(), target, "base")
	if err != nil {
		t.Fatal(err)
	}
	runProject(t, 1, "repo", "restore", target, "--from", "working", "--apply", "--approve", review.Approval)
	other := filepath.Join(home, "other")
	sourceGit(t, repo, "clone", "--bare", "--no-local", remote, other)
	runProject(t, 0, "repo", "set", other)
	runProject(t, 1, "repo", "restore", target, "--from", "base", "--apply", "--approve", review.Approval)
	if review.Apply(t.Context()) == nil {
		t.Fatal("accepted another repository at the same commit")
	}
	requireNoSetupFiles(t, home, "restore")
}

func TestPrepareRepoPush(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX fake ssh and gh")
	}
	home, repo := projectHome(t)
	remote := filepath.Join(home, "bare")
	for _, path := range []string{".zshrc", ".config/tool", ".tmux.conf"} {
		write(t, repo, path, "unchanged")
		sourceGit(t, repo, "add", path)
	}
	sourceGit(t, repo, "commit", "-m", "dotfiles")
	sourceGit(t, repo, "branch", "stable")
	sourceGit(t, repo, "clone", "--bare", "--no-local", ".", remote)
	for name, data := range map[string]string{"ssh": repoSSH, "gh": repoGH} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(data), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	runProject(t, 0, "repo", "set", "--github", "git@github.com:fixture/dotfiles.git")
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	runProject(t, 1, "repo", "set", "--github", remote)
	runProject(t, 1, "repo", "push", "--base", "stable", "--branch", "main")
	first := runProject(t, 0, "repo", "push", "--dry-run", "--base", "stable", "--branch", "test")
	if !strings.Contains(first, "Base stable · Working branch test") ||
		!strings.Contains(first, "--base 'stable' --branch 'test'") || strings.Contains(first, "Remember cedar") {
		t.Fatal(first)
	}
	if branches := sourceGit(t, remote, "branch", "--format=%(refname:short)"); branches != "main\nstable" {
		t.Fatal(branches)
	}
	preview, err := cli.PrepareRepoPush(t.Context())
	if err != nil || preview.Route != "github" || preview.Base != "main" || preview.Branch != "cairn" ||
		!preview.NeedsApproval() || !strings.Contains(preview.Summary(), privateVersion(t, id).Path) {
		t.Fatal(preview, err)
	}
	runProject(t, 1, "repo", "push", "--branch", "test", "--approve", preview.Approval)
	t.Setenv("FAIL_CREATE", "yes")
	runProject(t, 1, "repo", "push", "--approve", preview.Approval)
	t.Setenv("FAIL_CREATE", "")
	head := sourceGit(t, remote, "rev-parse", "cairn")
	retry, err := cli.PrepareRepoPush(t.Context())
	if err != nil || !retry.Empty() || !retry.NeedsApproval() || retry.Diff == nil || retry.Diff.Empty() {
		t.Fatal(retry, err)
	}
	result := runProject(t, 0, "repo", "push", "--approve", retry.Approval, "--json")
	var pushed cli.RepoPush
	const url = "https://github.com/fixture/dotfiles/pull/4"
	if err = json.Unmarshal([]byte(result), &pushed); err != nil || pushed.PullRequest == nil ||
		pushed.PullRequest.URL != url || pushed.PullRequest.HeadSHA != head ||
		pushed.PullRequest.State != "OPEN" || strings.Contains(result, "Remember cedar") {
		t.Fatal(result, err)
	}
	if again := runProject(t, 0, "repo", "push"); !strings.Contains(again, "No changes") ||
		!strings.Contains(again, url) || strings.Contains(again, "--approve") {
		t.Fatal(again)
	}

	checkFile(t, filepath.Join(home, "creates"), "cairn\ncairn\n")
}

func TestRepoPush(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX fake ssh and gh")
	}
	home, repo := projectHome(t)
	remote := filepath.Join(home, "bare")
	sourceGit(t, repo, "clone", "--bare", "--no-local", ".", remote)
	for name, data := range map[string]string{"ssh": repoSSH, "gh": repoGH} {
		if err := os.WriteFile(filepath.Join(home, name), []byte(data), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", home+":"+os.Getenv("PATH"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	runProject(t, 0, "repo", "set", "--github", "git@github.com:fixture/dotfiles.git")
	id := strings.Fields(runProject(t, 0, "memory", "add", "Remember cedar"))[0]
	runProject(t, 0, "memory", "push", id)
	base := sourceGit(t, remote, "rev-parse", "main")
	approvedSource(t, "repo", "push")
	head := sourceGit(t, remote, "rev-parse", "cairn")
	const url = "https://github.com/fixture/dotfiles/pull/4"
	second := strings.Fields(runProject(t, 0, "memory", "add", "Remember fir"))[0]
	runProject(t, 0, "memory", "push", second)
	update, err := cli.PrepareRepoPush(t.Context())
	if err != nil || !strings.Contains(update.Summary(), "CHANGES_REQUESTED") {
		t.Fatal(update, err)
	}
	t.Setenv("CLOSE_ON_FETCH", "1")
	if err := update.Apply(t.Context(), false); err == nil {
		t.Fatal("published after closure")
	}
	runProject(t, 1, "repo", "push")
	if sourceGit(t, remote, "rev-parse", "cairn") != head {
		t.Fatal("changed a closed review")
	}
	t.Setenv("CLOSE_ON_FETCH", "")
	write(t, home, "cairn.state", "OPEN")
	result := runProject(t, 0, "repo", "push", "--approve", update.Approval)
	updated := sourceGit(t, remote, "rev-parse", "cairn")
	if !strings.Contains(result, url) || !strings.Contains(result, updated) || updated == head ||
		sourceGit(t, remote, "rev-parse", "cairn^") != head || sourceGit(t, remote, "rev-parse", "main") != base {
		t.Fatal(result)
	}
	checkFile(t, filepath.Join(home, "creates"), "cairn\n")
	sourceGit(t, remote, "update-ref", "refs/heads/main", updated)
	sourceGit(t, remote, "branch", "-D", "cairn")
	runProject(t, 1, "repo", "push")
	write(t, home, "cairn.state", "MERGED")
	if again := runProject(t, 0, "repo", "push"); !strings.Contains(again, "No changes") {
		t.Fatal(again)
	}
	third := strings.Fields(runProject(t, 0, "memory", "add", "Remember pine"))[0]
	runProject(t, 0, "memory", "push", third)
	approvedSource(t, "repo", "push")
	if sourceGit(t, remote, "rev-parse", "cairn^") != updated {
		t.Fatal("new review did not start at merged base")
	}
}
