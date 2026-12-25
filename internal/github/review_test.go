package github_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/github"
)

const (
	repo    = "garden/notes"
	base    = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	head    = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	branch  = "feat/backup"
	link    = "https://github.com/garden/notes/pull/42"
	working = `{"target":{"oid":"` + head + `"},"branchProtectionRule":null,"rules":{"totalCount":0}}`
	pull    = `{"headRepository":{"id":"R1"},"number":42,"baseRefName":"main","headRefName":"feat/backup",
		"headRefOid":"` + head + `","state":"OPEN","reviewDecision":"CHANGES_REQUESTED"}`
	created = `{"data":{"createPullRequest":{"pullRequest":{"number":42}}}}`
)

func TestRepository(t *testing.T) {
	t.Parallel()
	for _, remote := range []string{repo, "https://github.com/garden/notes", "https://github.com/garden/notes.git",
		"git@github.com:garden/notes.git", "git@github.com:garden/notes", "https://GitHub.com/garden/notes"} {
		if got, err := github.Repository(remote); err != nil || got != repo {
			t.Errorf("%s: %q, %v", remote, got, err)
		}
	}
	for _, remote := range []string{"", "local:notes", "https://user:private@github.com/garden/notes",
		"https://github.com.example.org/garden/notes.git", "git@alias:garden/notes", "ssh://other@github.com/garden/notes",
		"http://github.com/garden/notes", "https://github.com:443/garden/notes", "https://github.com/garden%2Fnotes",
		"garden/notes?private", "garden/notes#private", "garden/notes.git.git", "garden/notes/", "garden/../notes",
		"github.com/garden/notes", "garden/.git", "garden/..", "owner//notes", "-owner/notes", "garden/notes\n"} {
		if got, err := github.Repository(remote); got != "" || err == nil || strings.Contains(err.Error(), "private") {
			t.Errorf("%q: %q, %v", remote, got, err)
		}
	}
}

// TestMain also runs as gh on the test-only PATH, with one response per invocation.
func TestMain(m *testing.M) {
	if strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe") != "gh" {
		os.Exit(m.Run())
	}
	if os.Getenv("GH_HOST") != "github.com" || os.Getenv("GH_PROMPT_DISABLED") != "1" || os.Getenv("GH_DEBUG") != "" {
		os.Exit(2)
	}
	dir := os.Getenv("CAIRN_TEST_GH_DIR")
	if !filepath.IsAbs(dir) {
		os.Exit(2)
	}
	calls := filepath.Join(dir, "calls")
	previous, _ := os.ReadFile(calls)
	if err := os.WriteFile(calls, append(previous, 'x'), 0o600); err != nil {
		os.Exit(2)
	}
	path := filepath.Join(dir, strconv.Itoa(len(previous)))
	if err := os.WriteFile(path+".args", []byte(strings.Join(os.Args[1:], "\n")), 0o600); err != nil {
		os.Exit(2)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		os.Exit(2)
	}
	switch string(data) {
	case "denied":
		_, _ = os.Stderr.WriteString("private error")
		_, _ = os.Stdout.WriteString("private output")
		os.Exit(1)
	case "wait":
		time.Sleep(time.Minute)
	default:
		_, _ = os.Stdout.Write(data)
	}
	os.Exit(0)
}

func fakeGH(t *testing.T, replies ...string) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("HOME", dir)
	t.Setenv("CAIRN_TEST_GH_DIR", dir)
	t.Setenv("GH_CONFIG_DIR", dir)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("GH_HOST", "wrong.example")
	t.Setenv("GH_DEBUG", "api")
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "gh"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err = os.Link(exe, filepath.Join(dir, name)); err != nil {
		t.Fatal(err)
	}
	for i, reply := range replies {
		if err := os.WriteFile(filepath.Join(dir, strconv.Itoa(i)), []byte(reply), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func snapshot(workingBranch string, open, history []string) string {
	return fmt.Sprintf(`{"data":{"repository":{
		"id":"R1","nameWithOwner":"garden/notes","defaultBranchRef":{"name":"main"},
		"base":{"target":{"oid":"%s"},"branchProtectionRule":{"id":"protected"}},
		"head":%s,"open":{"totalCount":%d,"nodes":[%s]},"history":{"totalCount":%d,"nodes":[%s]}}}}`,
		base, workingBranch, len(open), strings.Join(open, ","), len(history), strings.Join(history, ","))
}

func TestInspect(t *testing.T) {
	fork := strings.Replace(pull, "R1", "fork", 1)
	closed := strings.Replace(pull, "OPEN", "CLOSED", 1)
	merged := strings.Replace(pull, "OPEN", "MERGED", 1)
	conflict := strings.Replace(pull, "main", "release", 1)
	unknown := strings.Replace(pull, `{"id":"R1"}`, "null", 1)
	plain := snapshot(working, nil, nil)
	for _, tc := range []struct {
		name, reply, wantHead, state string
		reject                       bool
	}{
		{"missing branch", snapshot("null", nil, nil), "", "", false},
		{"protected base", plain, head, "", false},
		{"fork", snapshot(working, []string{fork}, nil), head, "", false},
		{"open", snapshot(working, []string{fork, pull}, []string{closed}), head, "OPEN", false},
		{"merged", snapshot("null", nil, []string{merged, closed}), "", "MERGED", false},
		{"closed", snapshot(working, nil, []string{closed, merged}), head, "CLOSED", false},
		{"different base", snapshot(working, []string{pull, conflict}, nil), "", "", true},
		{"unknown source", snapshot(working, []string{unknown}, nil), "", "", true},
		{"missing protection", strings.Replace(plain, `"branchProtectionRule":null,`, "", 1), "", "", true},
		{"default branch", strings.Replace(plain, `"name":"main"`, `"name":"feat/backup"`, 1), "", "", true},
		{"protected branch", strings.Replace(plain, "null", `{"id":"protected"}`, 1), "", "", true},
		{"ruleset", strings.Replace(plain, `"totalCount":0`, `"totalCount":1`, 1), "", "", true},
		{"partial results", strings.Replace(plain, `"open":{"totalCount":0`, `"open":{"totalCount":1`, 1), "", "", true},
		{"renamed", strings.Replace(plain, repo, "garden/other", 1), "", "", true},
		{"missing base", strings.Replace(plain, base, "", 1), "", "", true},
		{"unexpected decision", snapshot(working, []string{strings.Replace(pull, "CHANGES_REQUESTED", "private", 1)}, nil), "", "", true},
		{"auth", "denied", "", "", true},
		{"api error", strings.Replace(plain, `"data"`, `"errors":[{"message":"private"}],"data"`, 1), "", "", true},
		{"too large", plain + strings.Repeat(" ", 256<<10), "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fakeGH(t, tc.reply)
			got, err := github.Inspect(t.Context(), repo, "main", branch)
			checkCalls(t, dir, false)
			if tc.reject {
				if err == nil || strings.Contains(err.Error(), "private") || got != (github.Review{}) {
					t.Fatal(got, err)
				}
				return
			}
			if err != nil || got.HeadSHA != tc.wantHead || got.BaseSHA != base || got.State != tc.state {
				t.Fatal(got, err)
			}
			if tc.state != "" && (got.URL != link || got.PRHead != head || got.Decision != "CHANGES_REQUESTED") {
				t.Fatal(got)
			}
		})
	}
}

func TestInspectCommand(t *testing.T) {
	t.Run("raw fields", func(t *testing.T) {
		const special = "@file/{repo}-$HOME"
		dir := fakeGH(t, snapshot(working, nil, nil))
		if _, err := github.Inspect(t.Context(), repo, "main", special); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "0.args"))
		if err != nil ||
			!strings.HasPrefix(string(data), "api\ngraphql\n--hostname\ngithub.com\n-f\nquery=query Inspect") ||
			!strings.HasSuffix(string(data), "-f\nowner=garden\n-f\nname=notes\n-f\nbase=main\n-f\nbranch="+special+
				"\n-f\nbaseRef=refs/heads/main\n-f\nheadRef=refs/heads/"+special) {
			t.Fatal(string(data), err)
		}
	})
	t.Run("timeout", func(t *testing.T) {
		fakeGH(t, "wait")
		ctx, cancel := context.WithTimeout(t.Context(), 80*time.Millisecond)
		defer cancel()
		if _, err := github.Inspect(ctx, repo, "main", branch); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatal(err)
		}
	})
	t.Run("not installed", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := github.Inspect(t.Context(), repo, "main", branch)
		if err == nil || !strings.Contains(err.Error(), "install") {
			t.Fatal(err)
		}
	})
}

func TestOpen(t *testing.T) {
	plain := snapshot(working, nil, nil)
	open := snapshot(working, []string{pull}, nil)
	merged := snapshot(working, nil, []string{strings.Replace(pull, "OPEN", "MERGED", 1)})
	closed := snapshot(working, nil, []string{strings.Replace(pull, "OPEN", "CLOSED", 1)})
	for _, tc := range []struct {
		name, before, mutation, after string
		reject                        bool
	}{
		{"create", plain, created, open, false},
		{"reuse", open, "", "", false},
		{"lost response", plain, "denied", open, false},
		{"missing confirmation", plain, `{"data":{"createPullRequest":null}}`, open, false},
		{"unconfirmed", plain, "denied", plain, true},
		{"failed verification", plain, created, "denied", true},
		{"different number", plain, created, strings.Replace(open, "42", "43", 1), true},
		{"missing branch", snapshot("null", nil, nil), "", "", true},
		{"base changed", strings.Replace(plain, base, head, 1), "", "", true},
		{"repository changed", strings.ReplaceAll(plain, "R1", "R2"), "", "", true},
		{"head changed", strings.Replace(plain, head, base, 1), "", "", true},
		{"base race", plain, created, strings.Replace(open, base, head, 1), true},
		{"head race", plain, created, strings.Replace(open, head, base, 1), true},
		{"stale pull request", strings.Replace(open, pull, strings.Replace(pull, head, base, 1), 1), "", "", true},
		{"closed", closed, "", "", true},
		{"already merged", merged, "", "", true},
		{"new changes", strings.Replace(merged, `"headRefOid":"`+head, `"headRefOid":"`+base, 1), created, open, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fakeGH(t, tc.before, tc.mutation, tc.after)
			expected := github.Review{RepositoryID: "R1", BaseSHA: base}
			got, err := github.Open(t.Context(), repo, "main", branch, head, expected)
			if tc.reject != (err != nil) || err != nil && strings.Contains(err.Error(), "private") {
				t.Fatal(got, err)
			}
			if !tc.reject &&
				(got.URL != link || got.State != "OPEN" || got.HeadSHA != head || got.PRHead != head || got.BaseSHA != base) {
				t.Fatal(got)
			}
			checkCalls(t, dir, tc.mutation != "")
		})
	}
}

func checkCalls(t *testing.T, dir string, mutation bool) {
	t.Helper()
	calls, _ := os.ReadFile(filepath.Join(dir, "calls"))
	if !mutation {
		if string(calls) != "x" {
			t.Fatal("expected one read")
		}
		return
	}
	const content = `title:"Update Cairn backup",body:"Review the portable Cairn changes before merging."`
	data, err := os.ReadFile(filepath.Join(dir, "1.args"))
	if string(calls) != "xxx" || err != nil ||
		!strings.HasPrefix(string(data), "api\ngraphql\n--hostname\ngithub.com\n-f\nquery=mutation Open") ||
		!strings.Contains(string(data), content) ||
		!strings.HasSuffix(string(data), "-f\nrepo=R1\n-f\nbase=main\n-f\nbranch="+branch) {
		t.Fatal(string(data), err)
	}
}
