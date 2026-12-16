package cli_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/service"
)

func TestPortableImportReport(t *testing.T) {
	t.Parallel()
	repo, root := t.TempDir(), t.TempDir()
	const text = "Synthetic team guidance"
	write(t, repo, ".kiro/steering/a.md", text)
	write(t, repo, ".kiro/steering/b.md", text)
	args := []string{"--from", "kiro", "--project", "demo", "--repo", repo, "--root", root}
	items := scan(t, args)
	if len(items) != 2 {
		t.Fatalf("expected two entries: %v", items)
	}
	run := func(exit int, flags ...string) string {
		t.Helper()
		cmd := append([]string{"import", "--json"}, args...)
		cmd = append(cmd, flags...)
		return transfer(t, exit, append(cmd, items[0].ID, items[1].ID)...)
	}
	checkReport := func(first, second string) {
		t.Helper()
		raw := run(0, "--report")
		var report []service.PortableDecision
		if json.Unmarshal([]byte(raw), &report) != nil || len(report) != 2 ||
			report[0].ID != items[0].ID || report[0].Action != first || report[1].Action != second ||
			report[0].Source != items[0].Source || report[0].Kind != items[0].Kind || report[0].Scope != items[0].Scope ||
			strings.Contains(
				raw,
				text,
			) || strings.Contains(raw, repo) || strings.Contains(strings.ToLower(raw), "fingerprint") {
			t.Fatalf("unexpected report %s", raw)
		}
	}
	checkReport("new", "duplicate")
	preview := run(0, "--dry-run")
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal("read-only review changed the checkout")
	}
	if actual := run(
		0,
	); actual != preview || !strings.Contains(actual, items[0].Path) ||
		strings.Contains(actual, items[1].Path) {
		t.Fatal("expected only first copy", actual)
	}
	checkReport("unchanged", "duplicate")
	if run(0) != "[]\n" {
		t.Fatal("repeat imported a duplicate")
	}
	if !strings.Contains(run(0, "--keep-duplicates"), items[1].Path) {
		t.Fatal("explicit duplicate approval was ignored")
	}
	checkReport("unchanged", "unchanged")
	write(t, repo, ".kiro/steering/a.md", "Different input")
	write(t, root, items[1].Path, "Changed at destination")
	checkReport("conflict", "conflict")
	run(1, "--keep-duplicates")
	if data, err := os.ReadFile(
		filepath.Join(root, items[1].Path),
	); err != nil ||
		string(data) != "Changed at destination" {
		t.Fatal("conflicting copy overwritten")
	}
}

func TestPortableReviewRechecksSelection(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	w := cli.Workspace{Root: t.TempDir(), Repo: t.TempDir(), Tool: "kiro", Project: "demo"}
	write(t, w.Repo, ".kiro/steering/a.md", "First")
	write(t, w.Repo, ".kiro/steering/b.md", "First")
	write(t, w.Repo, ".kiro/steering/c.md", "Other")
	items, err := w.Discover(ctx, io.Discard)
	if err != nil || len(items) != 3 {
		t.Fatalf("discover: %v", err)
	}
	prepare := func(ids ...string) cli.Review {
		t.Helper()
		r, e := w.Prepare(ctx, items, ids, "", io.Discard)
		if e != nil {
			t.Fatal(e)
		}
		t.Cleanup(r.Release)
		return r
	}
	if err = prepare(items[0].ID).Apply(); err != nil {
		t.Fatal(err)
	}
	r := prepare(items[1].ID, items[2].ID)
	if !r.HasDuplicates() || len(r.Files()) != 2 {
		t.Fatal("expected one duplicate and one new document")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if !errors.Is(r.ApplyContext(cancelled), context.Canceled) {
		t.Fatal("cancelled review applied")
	}
	write(t, w.Root, items[0].Path, "Manual edit")
	if err = r.Apply(); err == nil || !strings.Contains(err.Error(), "library changed") {
		t.Fatal("stale duplication review applied", err)
	}
	r = prepare(items[2].ID)
	write(t, w.Repo, ".kiro/steering/c.md", "New source")
	if err = r.Apply(); err == nil || !strings.Contains(err.Error(), "source changed") {
		t.Fatal("stale source applied", err)
	}
	if _, err = os.Stat(filepath.Join(w.Root, items[2].Path)); !os.IsNotExist(err) {
		t.Fatal("unexpected write")
	}
}

func prepareCheckout(t *testing.T, root string) cli.Review {
	t.Helper()
	w := cli.Workspace{Root: root, Repo: t.TempDir(), Tool: "kiro", Project: "demo"}
	write(t, w.Repo, ".kiro/steering/a.md", "Selected rule")
	items, err := w.Discover(t.Context(), io.Discard)
	if err != nil || len(items) != 1 {
		t.Fatal("missing candidate", err)
	}
	r, err := w.Prepare(t.Context(), items, []string{items[0].ID}, "", io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Release)
	return r
}

func TestPortableReviewCheckout(t *testing.T) {
	t.Parallel()
	for _, scenario := range []string{"replaced", "redirected", "missing"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			checkChangedCheckout(t, scenario)
		})
	}
}

func checkChangedCheckout(t *testing.T, scenario string) {
	t.Helper()
	root := t.TempDir()
	r := prepareCheckout(t, root)
	if err := os.Rename(root, filepath.Join(t.TempDir(), "moved")); err != nil {
		t.Fatal(err)
	}
	switch scenario {
	case "replaced":
		if err := os.Mkdir(root, 0o700); err != nil {
			t.Fatal(err)
		}
	case "redirected":
		if err := os.Symlink(t.TempDir(), root); err != nil {
			t.Skip(err)
		}
	}
	if r.Apply() == nil {
		t.Fatal("review applied to a changed checkout")
	}
	if _, err := os.Stat(root); scenario == "missing" && !os.IsNotExist(err) {
		t.Fatal("recreated missing checkout")
	}
}

func TestPortableReviewFirstUseAndLink(t *testing.T) {
	t.Parallel()
	first := filepath.Join(t.TempDir(), "new", ".cairn") + string(filepath.Separator)
	link := filepath.Join(t.TempDir(), ".cairn")
	if err := os.Symlink(t.TempDir(), link); err != nil {
		t.Skip(err)
	}
	for _, root := range []string{first, link} {
		r := prepareCheckout(t, root)
		if err := r.Apply(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(root, "cairn.json")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPortableReportRespectsScopeAndUntrackedFiles(t *testing.T) {
	t.Parallel()
	dir, root := t.TempDir(), t.TempDir()
	const file = "review.md"
	write(t, dir, file, "Shared text")
	args := []string{"--file", filepath.Join(dir, file), "--root", root}
	personal := scan(t, args)[0]
	transfer(t, 0, append(append([]string{"import"}, args...), personal.ID)...)
	args = append(args, "--project", "demo")
	project := scan(t, args)[0]
	report := append(append([]string{"import", "--report"}, args...), project.ID)
	if text := transfer(t, 0, report...); !strings.Contains(text, "new library entry") {
		t.Fatal("collapsed project and personal notes", text)
	}
	write(t, root, project.Path, "Untracked")
	if text := transfer(t, 0, report...); !strings.Contains(text, "conflict") || strings.Contains(text, "Untracked") {
		t.Fatal("missing destination conflict or content disclosed", text)
	}
	transfer(t, 1, append(append([]string{"import", "--keep-duplicates"}, args...), project.ID)...)
	write(t, dir, file, "password=synthetic-private-value")
	if text := transfer(t, 1, report...); text != "" {
		t.Fatal("sensitive content should be rejected before any report")
	}
}

func TestPortableReviewRejectsRecreatedDirectory(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	r := prepareCheckout(t, root)
	if err := os.Remove(root); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if r.Apply() == nil {
		t.Fatal("recreated directory inherited approval")
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
		t.Fatal("wrote to recreated directory", err)
	}
}
