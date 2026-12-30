package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func resumeDiscussion(t *testing.T, home string) (models.Thread, *repository.Notes) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("requires Git")
	}
	repo := filepath.Join(home, "garden")
	sourceGit(t, home, "init", "--template=", "-b", "main", repo)
	sourceGit(t, repo, "commit", "--allow-empty", "-m", "base")
	t.Chdir(repo)
	write(t, home, ".cairn/settings.toml", "version=1\nproviders=['claude','codex']\n")
	execute(t, testStore, 0, "setup", "codex:startup", "claude:memory", "--project", "garden", "--apply")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	db, err := testStore(t.Context(), prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.DB.Close() })
	const sample = "Title: Rollout\n1 user: Replace directly?\n2 agent: Leave this out\n3 agent: No, keep old reads.\n|   add_column()\n4 user: How to roll back?"
	thread, err := service.ParseTranscript([]byte(sample), prefs.Machine.Project, "codex", "initial")
	if err != nil {
		t.Fatal(err)
	}
	thread.Turns[3].Open = true
	if err = db.SaveThread(t.Context(), thread, 0); err != nil {
		t.Fatal(err)
	}
	return thread, db
}

func transferCommand(t *testing.T, want int, input string, args ...string) string {
	t.Helper()
	var out, diag bytes.Buffer
	cmd := cli.Command("test", &out, &diag, testStore, nil)
	cmd.SetArgs(append([]string{"thread"}, args...))
	cmd.SetIn(strings.NewReader(input))
	var got int
	synctest.Test(t, func(t *testing.T) {
		got = cli.ExitCode(cmd.ExecuteContext(t.Context()), &diag)
	})
	if got != want || want != 0 && out.Len() != 0 || strings.Contains(diag.String(), "SYNTHETIC_PRIVATE") {
		t.Fatalf("exit %d, expected %d, %s", got, want, diag.String())
	}
	return out.String()
}

func TestThreadResumeCommand(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, _ := resumeDiscussion(t, home)
		args := []string{"resume", thread.ID, "--to", "claude", "--anchor", "4", "--turns", "1,3-4", "--json"}
		const query = "Give a rollback plan"
		var preview cli.ThreadResumePlan
		raw := transferCommand(t, 0, query, args...)
		if err := json.Unmarshal(
			[]byte(raw),
			&preview,
		); err != nil || preview.Approval == "" ||
			!slices.Equal(preview.Omitted, []int{2}) {
			t.Fatal("review", err)
		}
		if strings.Contains(raw, "Leave this out") || !strings.Contains(preview.Payload, thread.Turns[2].Text) ||
			!strings.Contains(preview.Payload, query) || !strings.Contains(preview.Payload, "open question") {
			t.Fatal("wrong selection")
		}
		apply := slices.Concat(args, []string{"--approve", preview.Approval})
		if got := transferCommand(t, 0, query, apply...); got != preview.Payload || len(got) != preview.Bytes {
			t.Fatal("copy differed from review")
		}
		transferCommand(t, 1, "SYNTHETIC_PRIVATE", apply...)
		transferCommand(t, 1, "<think>SYNTHETIC_PRIVATE</think>", args...)
		transferCommand(t, 1, "token=SYNTHETIC_PRIVATE", args...)
		transferCommand(t, 1, strings.Repeat("a", 65537), args...)
		transferCommand(t, 1, query, append(apply, "--mode", "both")...)
		transferCommand(t, 1, query, append(apply, "--turns", "1-4")...)
		transferCommand(t, 1, query, append(apply, "--to", "codex")...)
		transferCommand(t, 1, query, append(args, "--to", "unknown")...)
		if got := execute(
			t,
			testStore,
			0,
			"agent",
			"session-start",
			"codex",
		); strings.Contains(got, "rollback") ||
			strings.Contains(got, "add_column") {
			t.Fatal("discussion entered startup")
		}
	})
}

func TestThreadReplyCommand(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, db := resumeDiscussion(t, home)
		args := []string{
			"reply",
			thread.ID,
			"--from",
			"claude",
			"--retry",
			"first",
			"--anchor",
			"4",
			"--pair",
			"--json",
		}
		const pair = `{"question":"Give a rollback plan","answer":"Keep both fields while old readers exist."}`
		var review cli.ThreadReplyPlan
		raw := transferCommand(t, 0, pair, args...)
		if err := json.Unmarshal([]byte(raw), &review); err != nil || review.Added != 2 || review.Approval == "" {
			t.Fatal(err)
		}
		if got, err := db.Thread(
			t.Context(),
			thread.Project,
			thread.ID,
		); err != nil ||
			got.Revision != thread.Revision {
			t.Fatal("preview wrote turns", err)
		}
		apply := slices.Concat(args, []string{"--approve", review.Approval})
		transferCommand(t, 1, strings.Replace(pair, "Keep", "SYNTHETIC_PRIVATE", 1), apply...)
		transferCommand(t, 1, pair, append(apply, "--from", "codex")...)
		transferCommand(t, 1, pair, append(apply, "--anchor", "3")...)
		transferCommand(t, 1, pair, append(apply, "--retry", "other")...)
		transferCommand(t, 1, "tool: SYNTHETIC_PRIVATE", append(args, "--pair=false")...)
		transferCommand(t, 0, pair, apply...)
		if got := transferCommand(t, 0, pair, apply...); !strings.Contains(got, `"added":0`) {
			t.Fatal(got)
		}
		saved, err := db.Thread(t.Context(), thread.Project, thread.ID)
		if err != nil || len(saved.Turns) != 6 || saved.Turns[4].Speaker != "user" ||
			saved.Turns[5].ParentID != saved.Turns[4].ID {
			t.Fatal("wrong reply", err)
		}
		back := []string{"resume", thread.ID, "--to", "codex", "--anchor", "6", "--turns", "1,3-6", "--json"}
		var resume cli.ThreadResumePlan
		if err = json.Unmarshal([]byte(transferCommand(t, 0, "Next?", back...)), &resume); err != nil {
			t.Fatal(err)
		}
		got := transferCommand(t, 0, "Next?", append(back, "--approve", resume.Approval)...)
		if got != resume.Payload || !strings.Contains(got, "Keep both fields") ||
			!strings.Contains(got, "agent · claude") ||
			strings.Contains(got, "Leave this out") {
			t.Fatal("return copy differed")
		}
	})
}

func prepareReply(t *testing.T, options cli.ThreadReplyOptions) cli.ThreadReplyPlan {
	t.Helper()
	plan, err := cli.PrepareThreadReply(t.Context(), testStore, options)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func TestTransferScope(t *testing.T) {
	home := privateHome(t)
	thread, db := resumeDiscussion(t, home)
	repo := filepath.Join(home, "garden")
	sourceGit(t, repo, "checkout", "-b", "feature")
	head, err := gittransport.CurrentHead(t.Context(), repo)
	if err != nil {
		t.Fatal(err)
	}
	if head.Birth == "" {
		t.Skip("no branch log creation time available")
	}
	selection := cli.ThreadResumeOptions{ID: thread.ID, To: "claude", Turns: []int{1, 4}, Anchor: 4, Question: "Next?"}
	answer := cli.ThreadReplyOptions{ID: thread.ID, From: "claude", Anchor: 4, Retry: "one", Text: "Stage it"}
	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		resume, err := cli.PrepareThreadResume(ctx, testStore, selection)
		if err != nil {
			t.Fatal(err)
		}
		reply := prepareReply(t, answer)
		sourceGit(t, repo, "checkout", "main")
		sourceGit(t, repo, "branch", "-d", "feature")
		sourceGit(t, repo, "checkout", "-b", "feature")
		var out bytes.Buffer
		err = resume.Apply(ctx, testStore, &out)
		if err == nil || !strings.Contains(err.Error(), "preview again") || out.Len() != 0 {
			t.Error("expected a new preview after recreating the branch", err)
		}
		if err = reply.Apply(ctx, testStore); err == nil || !strings.Contains(err.Error(), "review the reply again") {
			t.Error("expected a new reply review on the recreated branch", err)
		}
		current, err := db.Thread(ctx, thread.Project, thread.ID)
		if err != nil || current.Revision != thread.Revision {
			t.Fatal("stale approval changed the discussion", err)
		}
		fresh, err := cli.PrepareThreadResume(ctx, testStore, selection)
		if err != nil {
			t.Fatal(err)
		}
		if err = fresh.Apply(ctx, testStore, &out); err != nil || out.String() != resume.Payload {
			t.Fatal("new approval did not copy the reviewed text", err)
		}
		reply = prepareReply(t, answer)
		if err = reply.Apply(ctx, testStore); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTransferScopeDisconnect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX Git stub")
	}
	home := privateHome(t)
	thread, _ := resumeDiscussion(t, home)
	selection := cli.ThreadResumeOptions{ID: thread.ID, To: "claude", Turns: []int{1, 4}, Anchor: 4, Question: "Next?"}
	var out bytes.Buffer
	execute(t, testStore, 0, "agent", "disconnect")
	execute(t, testStore, 0, "setup", "claude:memory", "--project", "garden", "--apply")
	var plan cli.ThreadResumePlan
	var issue error
	synctest.Test(t, func(t *testing.T) {
		plan, issue = cli.PrepareThreadResume(t.Context(), testStore, selection)
	})
	if issue != nil {
		t.Fatal(issue)
	}
	generations, issue := filepath.Glob(
		filepath.Join(home, ".local", "state", "cairn", "checkouts", "*.generation"),
	)
	if issue != nil || len(generations) != 1 {
		t.Fatal("missing checkout generation", issue)
	}
	git, issue := exec.LookPath("git")
	if issue != nil {
		t.Fatal(issue)
	}
	bin := t.TempDir()
	t.Setenv("PROBES", filepath.Join(bin, "probes"))
	t.Setenv("GENERATION", generations[0])
	t.Setenv("REAL_GIT", git)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	const script = `#!/bin/sh
case "$*" in
  *symbolic-ref*)
    printf x >> "$PROBES"
    if [ "$(cat "$PROBES")" = xx ]; then
      printf %s 82803252-a721-47d2-b857-60291f5a9df7 > "$GENERATION"
    fi ;;
esac
exec "$REAL_GIT" "$@"
`
	if issue = os.WriteFile(filepath.Join(bin, "git"), []byte(script), 0o700); issue != nil {
		t.Fatal(issue)
	}
	synctest.Test(t, func(t *testing.T) {
		issue = plan.Apply(t.Context(), testStore, &out)
	})
	generation, err := os.ReadFile(generations[0])
	if err != nil || string(generation) != "82803252-a721-47d2-b857-60291f5a9df7" {
		t.Fatal("expected a disconnect during the second branch check", err)
	}
	if issue == nil || !strings.Contains(issue.Error(), "checkout or agent access changed") || out.Len() != 0 {
		t.Fatal("expected the disconnect to invalidate the copy", issue)
	}
}

func TestPrepareThreadResume(t *testing.T) {
	for _, change := range []string{"branch", "commit", "checkout", "disconnect", "reconnect", "label", "edited", "deleted", "canceled", "writer", "recipient", "storage"} {
		t.Run(change, func(t *testing.T) {
			home := privateHome(t)
			thread, db := resumeDiscussion(t, home)
			ctx := t.Context()
			o := cli.ThreadResumeOptions{ID: thread.ID, To: "claude", Turns: []int{1, 3}, Anchor: 3, Question: "Next?"}
			// Slow Git lookups must neither abort setup nor masquerade as a rejected review.
			var plan cli.ThreadResumePlan
			var err error
			synctest.Test(t, func(_ *testing.T) {
				plan, err = cli.PrepareThreadResume(ctx, testStore, o)
			})
			if err != nil || !strings.Contains(plan.Summary(), "fresh session") {
				t.Fatal(err)
			}
			repo := filepath.Join(home, "garden")
			var out bytes.Buffer
			var dest io.Writer = &out
			switch change {
			case "branch":
				sourceGit(t, repo, "checkout", "-b", "other")
			case "commit":
				sourceGit(t, repo, "commit", "--allow-empty", "-m", "next")
			case "checkout":
				other := filepath.Join(home, "other")
				sourceGit(t, repo, "worktree", "add", "-b", "feature", other)
				t.Chdir(other)
			case "disconnect":
				runProject(t, 0, "agent", "disconnect")
			case "label":
				runProject(t, 0, "setup", "codex:startup", "--project", "orchard", "--apply")
				runProject(t, 0, "agent", "disconnect")
				approvedSource(t, "project", "bind", "garden")
				runProject(t, 0, "settings", "set", "project", "garden="+repo)
			case "reconnect":
				runProject(t, 0, "agent", "disconnect")
				runProject(t, 0, "setup", "codex:startup", "claude:memory", "--apply")
			case "edited":
				thread.Title = "Changed"
				thread.Revision++
				err = db.SaveThread(ctx, thread, 1)
			case "deleted":
				err = db.DeleteThread(ctx, thread.Project, thread.ID, 1)
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			case "writer":
				dest = failingHookWriter{}
			case "recipient":
				plan.To = "codex"
			case "storage":
				t.Setenv("CAIRN_DATABASE", filepath.Join(home, "other.sqlite"))
			}
			if err != nil {
				t.Fatal(err)
			}
			synctest.Test(t, func(_ *testing.T) {
				err = plan.Apply(ctx, testStore, dest)
			})
			if err == nil || out.Len() > 0 || strings.Contains(err.Error(), "Next?") {
				t.Fatal("stale copy accepted", err)
			}
			if (change == "commit" || change == "branch") && !strings.Contains(err.Error(), "preview again") {
				t.Fatal("expected the checkout change to invalidate the review", err)
			}
		})
	}
}

func TestPrepareThreadReply(t *testing.T) {
	historyDrivers(t, func(t *testing.T, home string) {
		thread, db := resumeDiscussion(t, home)
		synctest.Test(t, func(t *testing.T) {
			// Use the inner context so SQLite lock retries can advance the fake clock.
			ctx := t.Context()
			first := prepareReply(t, cli.ThreadReplyOptions{
				ID: thread.ID, From: "claude", Anchor: 4, Retry: "one", Text: "Stage it",
			})
			other := cli.ThreadReplyOptions{ID: thread.ID, From: "codex", Anchor: 4, Retry: "two", Text: "Use a flag"}
			second := prepareReply(t, other)
			firstResult := make(chan error, 1)
			go func() { firstResult <- first.Apply(ctx, testStore) }()
			secondErr := second.Apply(ctx, testStore)
			firstErr := <-firstResult
			if (firstErr == nil) == (secondErr == nil) {
				t.Fatal("expected one successful writer", firstErr, secondErr)
			}
			conflict := secondErr
			if firstErr != nil {
				other = first.ThreadReplyOptions
				conflict = firstErr
			}
			switch conflict.Error() {
			case "discussion or checkout changed, review the reply again",
				"discussion changed or was deleted, review again":
			default:
				t.Fatal("expected a stale discussion review", conflict)
			}
			review := prepareReply(t, other)
			if err := review.Apply(ctx, testStore); err != nil {
				t.Fatal(err)
			}
		})
		got, err := db.Thread(t.Context(), thread.Project, thread.ID)
		if err != nil || len(got.Turns) != 6 || got.Turns[4].ParentID != got.Turns[5].ParentID {
			t.Fatal("lost sibling", err)
		}
	})
}
