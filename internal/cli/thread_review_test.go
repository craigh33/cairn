package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestThreadProject(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		ctx := t.Context()
		action := cli.ThreadAction{Project: thread.Project, ID: thread.ID, Action: "delete", Revision: thread.Revision}
		plan, err := action.Review(ctx, testStore)
		if err != nil {
			t.Fatal(err)
		}
		repo := filepath.Join(home, "garden")
		if err = os.Rename(filepath.Join(repo, ".git"), filepath.Join(home, "old-git")); err != nil {
			t.Fatal(err)
		}
		sourceGit(t, repo, "init", "--template=", "-b", "main", ".")
		transferCommand(t, 1, "", "list")
		transferCommand(t, 1, "", "show", thread.ID)
		const paste = "Title: Example\n1 user: SYNTHETIC_PRIVATE"
		transferCommand(t, 1, paste, "import", "--source", "codex", "--stream", "other")
		if _, err = action.Review(ctx, testStore); err == nil || !strings.Contains(err.Error(), "project bind") {
			t.Fatal("missing checkout warning", err)
		}
		approvedSource(t, "project", "bind", "separate")
		if _, items, e := cli.ProjectThreads(ctx, testStore, ""); e != nil || len(items) != 0 {
			t.Fatal("replacement inherited discussions", e)
		}
		transferCommand(t, 1, "", "show", thread.ID)
		approvedSource(t, "project", "bind", thread.Project)
		if plan.Apply(ctx, testStore) == nil {
			t.Fatal("reused approval from the previous checkout")
		}
		got, err := cli.ReadThread(ctx, testStore, thread.ID)
		if err != nil || got.ID != thread.ID || projectStatus(t).Access {
			t.Fatal("owner access after rebinding", err)
		}
	})
}

func TestThreadAction(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		ctx := t.Context()
		project, items, err := cli.ProjectThreads(ctx, testStore, "")
		if err != nil || len(items) != 1 || project != thread.Project {
			t.Fatal("wrong discussion list", err)
		}
		stale := cli.ThreadAction{Project: "other", ID: thread.ID, Revision: thread.Revision, Action: "delete"}
		if _, err = stale.Review(ctx, testStore); err == nil {
			t.Fatal("accepted a selection from another project")
		}
		request := cli.ThreadAction{
			Project:  thread.Project,
			ID:       thread.ID,
			Revision: thread.Revision,
			Action:   "export",
			Turns:    []int{1, 3},
		}
		t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "other-profile"))
		write(t, home, "other-project/.git/HEAD", "fixture")
		dirs := []string{
			".cairn", "garden", ".local/state/cairn", "other-project",
			"other-profile", ".codex", ".claude", ".agents/skills",
		}
		if _, err = os.Stat(filepath.Join(home, ".CAIRN")); err == nil {
			dirs = append(dirs, ".CAIRN/nested", ".LOCAL/STATE/CAIRN", "OTHER-PROFILE/sessions")
		}
		for _, dir := range dirs {
			if err := os.MkdirAll(filepath.Join(home, dir), 0o700); err != nil {
				t.Fatal(err)
			}
			request.Value = filepath.Join(home, dir, "discussion.json")
			if _, err := request.Review(ctx, testStore); err == nil {
				t.Error("private export allowed", dir)
			}
		}
	})
}

func TestPrepareExport(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		ctx := t.Context()
		request := cli.ThreadAction{
			Project:  thread.Project,
			ID:       thread.ID,
			Revision: thread.Revision,
			Action:   "export",
			Turns:    []int{1, 3},
		}
		path := filepath.Join(home, "discussion.json")
		request.Value = path
		plan, err := request.Review(ctx, testStore)
		if err != nil || !strings.Contains(plan.Summary(), "add_column") ||
			!strings.Contains(plan.Summary(), thread.Turns[2].SourceID) ||
			strings.Contains(plan.Summary(), "Leave this out") {
			t.Fatal(plan.Summary(), err)
		}
		write(t, home, "discussion.json", "Keep")
		if plan.Apply(ctx, testStore) == nil {
			t.Fatal("overwrote an existing file")
		}
		checkFile(t, path, "Keep")
		request.Value = filepath.Join(home, "new.json")
		plan, err = request.Review(ctx, testStore)
		if err != nil {
			t.Fatal(err)
		}
		if err = plan.Apply(ctx, testStore); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(request.Value)
		if err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
			t.Fatal("export permissions", err)
		}
		data, err := os.ReadFile(request.Value)
		if err != nil {
			t.Fatal(err)
		}
		got, err := service.DecodeThread(data)
		if err != nil || got.ID == thread.ID || len(got.Turns) != 2 || got.Turns[1].ID != thread.Turns[2].ID ||
			got.Turns[1].SourcePosition != 3 {
			t.Fatal(got, err)
		}
	})
}

func TestPrepareExportReplacement(t *testing.T) {
	home := privateHome(t)
	thread, _ := resumeDiscussion(t, home)
	dir := filepath.Join(home, "exports")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	request := cli.ThreadAction{
		Project: thread.Project, ID: thread.ID, Revision: thread.Revision,
		Action: "export", Value: filepath.Join(dir, "discussion.json"),
	}
	plan, err := request.Review(t.Context(), testStore)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(dir, filepath.Join(home, "moved")); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	fresh, err := request.Review(t.Context(), testStore)
	if err != nil || fresh.Approval == plan.Approval {
		t.Fatal("replacement retained the original approval", err)
	}
	if plan.Apply(t.Context(), testStore) == nil {
		t.Fatal("accepted a replaced export folder")
	}
	if _, err = os.Lstat(request.Value); !os.IsNotExist(err) {
		t.Fatal("unexpected export", err)
	}
}

func TestPrepareExportProfile(t *testing.T) {
	home := privateHome(t)
	thread, _ := resumeDiscussion(t, home)
	ctx := t.Context()
	request := cli.ThreadAction{Project: thread.Project, ID: thread.ID, Revision: thread.Revision, Action: "export"}
	profile := filepath.Join(home, "profile-data")
	nested := filepath.Join(home, ".claude")
	for _, dir := range []string{profile, filepath.Join(home, "outside")} {
		if err := os.MkdirAll(filepath.Join(dir, "subdir"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(profile, nested); err != nil {
		t.Skip("requires symlinks")
	}
	if err := os.Symlink(filepath.Join(home, "outside"), filepath.Join(profile, "alias")); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{".claude/subdir", "profile-data/subdir", ".claude/alias/subdir"} {
		request.Value = filepath.Join(home, dir, "discussion.json")
		if _, err := request.Review(ctx, testStore); err == nil {
			t.Error("exported into a profile", dir)
		}
	}
	request.Value = filepath.Join(home, "outside", "subdir", "discussion.json")
	if _, err := request.Review(ctx, testStore); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareDecision(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, db := resumeDiscussion(t, home)
		ctx := t.Context()
		decision := cli.ThreadAction{
			Project:  thread.Project,
			ID:       thread.ID,
			Action:   "promote",
			Turns:    []int{3},
			Revision: 1,
		}
		plan, err := decision.Review(ctx, testStore)
		if err != nil || !strings.Contains(plan.Summary(), "--turns 3") ||
			!strings.Contains(plan.Summary(), thread.Turns[2].Text) {
			t.Fatal(plan.Summary(), err)
		}
		if notes, e := db.ListAll(ctx); e != nil || len(notes) != 0 {
			t.Fatal("decision created early", e)
		}
		if err = plan.Apply(ctx, testStore); err != nil {
			t.Fatal(err)
		}
		if plan.Apply(ctx, testStore) == nil {
			t.Fatal("duplicate decision")
		}
		scope := models.Scope{Project: thread.Project}
		notes, err := db.List(ctx, scope)
		if err != nil || len(notes) != 1 || notes[0].Content != thread.Turns[2].Text ||
			notes[0].Source.Tool != "cairn" {
			t.Fatal("wrong project decision", err)
		}
		if err = db.DeleteThread(ctx, thread.Project, thread.ID, thread.Revision); err != nil {
			t.Fatal(err)
		}
		if notes, err = db.List(ctx, scope); err != nil || len(notes) != 1 {
			t.Fatal("removed independent decision", err)
		}
	})
}

func TestThreadActionReview(t *testing.T) {
	for _, action := range []string{"delete", "edit", "retire"} {
		t.Run(action, func(t *testing.T) {
			historyDrivers(t, func(t *testing.T, home string) {
				thread, db := resumeDiscussion(t, home)
				promote := []string{"thread", "promote", thread.ID, "--turns", "3"}
				approved := reviewedSource(t, promote...)
				execute(t, testStore, 0, approved...)
				notes, err := db.ListAll(t.Context())
				if err != nil || len(notes) != 1 {
					t.Fatal("missing promoted decision", err)
				}
				id := notes[0].ID
				switch action {
				case "delete":
					execute(t, testStore, 0, "memory", "delete", "--revision", "1", id)
				case "edit":
					execute(t, testStore, 0, "memory", "update", "--revision", "1", id, "New decision")
					execute(t, testStore, 0, "memory", "delete", "--revision", "2", id)
				case "retire":
					approvedSource(t, "memory", "retire", id)
				}
				execute(t, testStore, 1, promote...)
				execute(t, testStore, 1, approved...)
				if notes, err = db.ListAll(t.Context()); err != nil || len(notes) != 0 {
					t.Fatal("restored a removed decision", err)
				}
			})
		})
	}
}

func TestThreadPlanApply(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, db := resumeDiscussion(t, home)
		execute(t, testStore, 0, "memory", "add", "token=SYNTHETIC_PRIVATE")
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		approvedSource(t, "thread", "promote", thread.ID, "--turns", "3")
		notes, err := db.List(t.Context(), models.Scope{Project: thread.Project})
		if err != nil || len(notes) != 1 {
			t.Fatal("expected a single decision", err)
		}
		checkFile(t, filepath.Join(home, ".cairn", notes[0].Path), thread.Turns[2].Text)
		got := startWithStore(t, "codex", testStore)
		if !strings.Contains(got, "add_column()") || strings.Contains(got, "Leave this out") ||
			strings.Contains(got, "Replace directly") || strings.Contains(got, "roll back") {
			t.Fatal("unexpected startup context", got)
		}
	})
}

func TestThreadPlanRetry(t *testing.T) {
	const profile = ".local/state/cairn/profile.toml"
	for _, file := range []string{".cairn/cairn.json", ".cairn/settings.toml", profile} {
		home := privateHome(t)
		thread, db := resumeDiscussion(t, home)
		execute(t, testStore, 0, "sync", "--to", "codex", "--apply")
		args := reviewedSource(t, "thread", "promote", thread.ID, "--turns", "3")
		before, err := os.ReadFile(filepath.Join(home, file))
		if err != nil {
			t.Fatal(err)
		}
		replacement := "{"
		if file == profile {
			replacement = "version=1\nroot='" + filepath.ToSlash(home) + "/.cairn/.'\n"
		}
		open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			store, err := testStore(ctx, cfg)
			if err != nil || cfg.ReadOnly {
				return store, err
			}
			store.BeforeWrite = func(context.Context, ...string) (repository.WriteGuard, error) {
				// Break publication after the decision commits.
				return repository.WriteGuard{Release: func() {
					write(t, home, file, replacement)
				}}, nil
			}
			return store, nil
		}
		var out, diag bytes.Buffer
		cmd := cli.Command("test", &out, &diag, open, nil)
		cmd.SetArgs(args)
		code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag)
		if code != 1 || !strings.Contains(diag.String(), "saved locally, retry cairn sync") {
			t.Fatal(file, "missing sync recovery instructions", code, diag.String())
		}
		if notes, e := db.ListAll(t.Context()); e != nil || len(notes) != 1 {
			t.Fatal("decision was not saved", e)
		}
		write(t, home, file, string(before))
		execute(t, testStore, 0, "sync")
		if got := startWithStore(t, "codex", testStore); !strings.Contains(got, "add_column()") {
			t.Fatal("missing decision after sync", got)
		}
	}
}

func TestThreadPlanConflict(t *testing.T) {
	for _, tc := range []struct {
		target, onlyProject string
		missingHook         bool
		want                int
	}{
		{"codex", "", false, 1},
		{"codex", "", true, 1},
		{"local", "", false, 1},
		{"codex", "other", false, 0},
		{"codex", "other", true, 0},
	} {
		home := privateHome(t)
		thread, db := resumeDiscussion(t, home)
		execute(t, testStore, 0, "sync", "--to", tc.target, "--apply")
		if tc.onlyProject != "" {
			execute(t, testStore, 0, "filters", tc.target, "--only-project", tc.onlyProject, "--apply")
		}
		args := reviewedSource(t, "thread", "promote", thread.ID, "--turns", "3")
		if tc.missingHook {
			if err := os.Rename(
				filepath.Join(home, ".codex/hooks.json"),
				filepath.Join(home, "hooks.json"),
			); err != nil {
				t.Fatal(err)
			}
		}
		open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			store, err := testStore(ctx, cfg)
			if err != nil || cfg.ReadOnly {
				return store, err
			}
			store.BeforeWrite = func(_ context.Context, ids ...string) (repository.WriteGuard, error) {
				write(t, home, ".cairn/projects/garden/notes/"+ids[0]+".md", "keep this file")
				return repository.WriteGuard{}, nil
			}
			return store, nil
		}
		var out, diag bytes.Buffer
		cmd := cli.Command("test", &out, &diag, open, nil)
		cmd.SetArgs(args)
		code := cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag)
		notes, err := db.ListAll(t.Context())
		if err != nil || len(notes) != 1 {
			t.Fatal("missing private decision", err)
		}
		msg := diag.String()
		if code != tc.want {
			t.Fatal(tc, "unexpected exit", code, msg)
		}
		if code == 1 && (!strings.Contains(msg, "saved locally") || !strings.Contains(msg, "retry cairn sync") ||
			!strings.Contains(msg, notes[0].Path) || !strings.Contains(msg, "move") || strings.Contains(msg, home)) {
			t.Fatal(tc.target, "missing conflict guidance", msg)
		}
		file := filepath.Join(home, ".cairn", notes[0].Path)
		checkFile(t, file, "keep this file")
		if err = os.Rename(file, filepath.Join(home, "kept.md")); err != nil {
			t.Fatal(err)
		}
		execute(t, testStore, 0, "sync")
		checkFile(t, file, thread.Turns[2].Text)
	}
}

func TestMarkTurns(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		ctx := t.Context()
		for i, action := range []string{"resolve", "open", "redact"} {
			a := cli.ThreadAction{
				Project:  thread.Project,
				ID:       thread.ID,
				Action:   action,
				Turns:    []int{4},
				Revision: int64(i + 1),
			}
			next, e := a.Review(ctx, testStore)
			if e != nil {
				t.Fatal(action, e)
			}
			if e = next.Apply(ctx, testStore); e != nil {
				t.Fatal(action, e)
			}
			if next.Apply(ctx, testStore) == nil {
				t.Fatal("stale approval", action)
			}
		}
		_, items, e := cli.ProjectThreads(ctx, testStore, "How to roll back")
		if e != nil || len(items) != 0 {
			t.Fatal("redacted result", e)
		}
	})
}

func TestProjectThreads(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		ctx := t.Context()
		a := cli.ThreadAction{Project: thread.Project, ID: thread.ID, Action: "delete", Revision: thread.Revision}
		plan, err := a.Review(ctx, testStore)
		if err != nil {
			t.Fatal(err)
		}
		if err = plan.Apply(ctx, testStore); err != nil {
			t.Fatal(err)
		}
		if _, items, e := cli.ProjectThreads(ctx, testStore, ""); e != nil || len(items) != 0 {
			t.Fatal("deleted discussion", e)
		}
		if _, err = cli.ReadThread(ctx, testStore, thread.ID); err == nil {
			t.Fatal("deleted discussion opened")
		}
	})
}
