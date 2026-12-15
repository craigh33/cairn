package cli_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func TestVaultOptIn(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "Hill notes", "Work", "Decisions")
	write(t, dir, "one/Plan.md", "SYNTHETIC_PRIVATE first")
	write(t, dir, "two/Plan.md", "SYNTHETIC_PRIVATE second")
	write(t, dir, "sensitive.md", "token=example")
	write(t, home, "Hill notes/Personal.md", "SYNTHETIC_PRIVATE personal")
	if r := runRefresh(t); r.New != 0 || r.VaultUnavailable {
		t.Fatal(r)
	}
	args := []string{"vault", "connect", dir}
	preview := runProject(t, 0, args...)
	if !strings.Contains(preview, "duplicate title") || !strings.Contains(preview, "potentially sensitive") ||
		strings.Contains(preview, home) ||
		strings.Contains(preview, "SYNTHETIC_PRIVATE") {
		t.Fatal(preview)
	}
	if _, err := os.Stat(filepath.Join(home, ".local/state/cairn/obsidian.toml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("preview created connection")
	}
	runProject(t, 1, "vault", "connect", home, "--apply")
	runProject(t, 1, "vault", "connect", filepath.Join(home, ".cairn"), "--apply")
	runProject(t, 1, "vault", "connect", dir, "--agents", "--apply")
	runProject(t, 1, "vault", "connect", dir, "--note", "../Personal.md", "--apply")
	runProject(t, 0, "vault", "connect", dir, "--note", "one/Plan.md", "--apply")
	write(t, dir, "new.md", "SYNTHETIC_PRIVATE new")
	if r := runRefresh(t); r.VaultNotes != 1 || r.Unchanged != 1 {
		t.Fatal(r)
	}
	got := runProject(t, 0, "memory", "list", "--json")
	var notes []models.Memory
	if json.Unmarshal([]byte(got), &notes) != nil || len(notes) != 1 || notes[0].Content != "SYNTHETIC_PRIVATE first" ||
		strings.Contains(got, home) {
		t.Fatal(got)
	}
	write(t, dir, "one/Plan.md", "changed")
	if r := runRefresh(t); r.Updated != 1 {
		t.Fatal(r)
	}
	id := notes[0].ID
	runProject(t, 0, "memory", "update", "--revision", "2", id, "edited locally")
	write(t, dir, "one/Plan.md", "changed again")
	if r := runRefresh(t); len(r.Conflicts) != 1 || r.Conflicts[0] != id {
		t.Fatal(r)
	}
	if !strings.Contains(runProject(t, 0, "memory", "show", id), "edited locally") {
		t.Fatal("local edit overwritten")
	}
	if data, err := os.ReadFile(filepath.Join(dir, "one/Plan.md")); err != nil || string(data) != "changed again" {
		t.Fatal("vault modified")
	}
}

func TestVaultProjectRecall(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "Vault")
	const name = "Work/Decision.md"
	const private = "SYNTHETIC_PRIVATE"
	raw := "---\naliases: [" + private + "]\n---\n%%" + private + "%%\nowner:: " + private + "\n" + strings.Repeat(
		"à",
		1800,
	) + "Migration via cedar"
	write(t, dir, name, raw)
	write(t, dir, "Personal.md", "Migration "+private)
	runRefresh(t)
	runProject(t, 0, "vault", "connect", dir, "--apply")
	runProject(t, 0, "switch", "claude", "--with-memory", "--apply")
	check := func(want bool) {
		t.Helper()
		search := runProject(t, 0, "agent", "search", "migration")
		if strings.Contains(search, "cedar") != want || strings.Contains(search, private) ||
			len([]rune(search)) > 1300 {
			t.Fatal(search)
		}
	}
	check(false)
	runProject(t, 0, "vault", "connect", dir, "--here", "--note", name, "--apply")
	check(false)
	runProject(t, 0, "vault", "connect", dir, "--here", "--note", name, "--agents", "--apply")
	check(true)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	check(true)
	if out := runProject(t, 0, "agent", "search", private); strings.Contains(out, "obsidian") {
		t.Fatal("private properties searchable")
	}
	if err := os.Rename(filepath.Join(dir, name), filepath.Join(dir, "Moved.md")); err != nil {
		t.Fatal(err)
	}
	if r := runRefresh(t); r.VaultMissing != 1 || r.New != 0 {
		t.Fatal(r)
	}
	check(false)
	write(t, dir, name, raw)
	check(true)
	if err := os.Rename(dir, dir+" offline"); err != nil {
		t.Fatal(err)
	}
	if r := runRefresh(t); !r.VaultUnavailable {
		t.Fatal(r)
	}
	check(false)
	runProject(t, 0, "vault", "disconnect", "--apply")
	if err := os.Rename(dir+" offline", dir); err != nil {
		t.Fatal(err)
	}
	check(false)
	if r := runRefresh(t); r.VaultNotes != 0 || r.VaultUnavailable {
		t.Fatal(r)
	}
}

func TestVaultReviewDrift(t *testing.T) {
	home, _ := switchHome(t)
	dir := filepath.Join(home, "Vault")
	write(t, dir, "Test.md", "original")
	p, err := cli.OpenVault()
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.Browse(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	p, err = p.Select(nil, "", false, false)
	if err != nil {
		t.Fatal(err)
	}
	write(t, dir, "Test.md", "changed")
	if _, err = p.Apply(t.Context(), switchStore); err == nil {
		t.Fatal("accepted different text")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	v, err := prefs.Vault()
	if err != nil || v.Folder != "" {
		t.Fatal("saved stale selection")
	}
	write(t, dir, "Test.md", "original")
	runProject(t, 0, "vault", "connect", dir, "--project", "other", "--apply")
	if _, err = p.Apply(t.Context(), switchStore); err == nil {
		t.Fatal("overwrote concurrent selection")
	}
}

func TestVaultRequiresBothGrants(t *testing.T) {
	home, repo := switchHome(t)
	write(t, home, "Vault/Plan.md", "Migration decision")
	runRefresh(t)
	runProject(t, 0, "vault", "connect", "~/Vault", "--here", "--agents", "--apply")
	runProject(t, 1, "agent", "search", "migration")
	runProject(t, 0, "switch", "codex", "--with-memory", "--on-start", "--apply")
	if got := runProject(t, 0, "agent", "session-start", "codex"); strings.Contains(got, "Migration decision") {
		t.Fatal("vault content in startup hook")
	}
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	var notes []models.Memory
	got := runProject(t, 0, "memory", "list", "--project", prefs.Machine.Project, "--json")
	if json.Unmarshal([]byte(got), &notes) != nil || len(notes) != 1 {
		t.Fatal(got)
	}
	runProject(t, 1, "agent", "correct", notes[0].ID, "1", "override")
	other := filepath.Join(home, "other")
	write(t, other, ".git/HEAD", "fixture")
	t.Chdir(other)
	runProject(t, 0, "switch", "codex", "--with-memory", "--project", prefs.Machine.Project, "--apply")
	if got = runProject(t, 0, "agent", "search", "migration"); strings.Contains(got, "decision") {
		t.Fatal("same project name exposed vault to another repository")
	}
	t.Chdir(repo)
	runProject(t, 0, "switch", "codex", "--with-memory", "--project", prefs.Machine.Project, "--apply")
	if got = runProject(t, 0, "agent", "search", "migration"); !strings.Contains(got, "decision") {
		t.Fatal(got)
	}
	runProject(t, 0, "vault", "disconnect", "--apply")
	if got = runProject(t, 0, "agent", "search", "migration"); strings.Contains(got, "decision") {
		t.Fatal("disconnected vault accessible")
	}
	runProject(t, 0, "vault", "connect", "~/Vault", "--apply")
}

func TestVaultInlinePropertiesStayPrivate(t *testing.T) {
	home, _ := switchHome(t)
	body := strings.Join([]string{
		"owner:: %% private comment %% HiddenOwner",
		"HiddenKey %% detail %%:: value",
		"owner:%% split %%: HiddenValue",
		"owner:: %% comment starts",
		"HiddenComment",
		"%% Public decision",
		"Visible %% HiddenMiddle %% note",
		"%% HiddenUnclosed",
	}, "\n")
	write(t, home, "Vault/Plan.md", body)
	runRefresh(t)
	runProject(t, 0, "switch", "codex", "--with-memory", "--apply")
	runProject(t, 0, "vault", "connect", "~/Vault", "--here", "--agents", "--apply")
	result := runProject(t, 0, "agent", "search", "Public")
	if !strings.Contains(result, "Public decision") || !strings.Contains(result, "Visible") ||
		strings.Contains(result, "Hidden") {
		t.Fatal("inline properties outside comments reached the agent")
	}
}
