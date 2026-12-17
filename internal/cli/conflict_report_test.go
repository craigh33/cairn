package cli_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

func TestConflictReportEmpty(t *testing.T) {
	home, _ := switchHome(t)
	db := filepath.Join(home, "store", "private.sqlite")
	t.Setenv("CAIRN_DATABASE", db)
	write(t, home, topicFixture, "SYNTHETIC_PRIVATE unimported")
	if runProject(t, 0, "conflicts", "--report", "--json") != `{"count":0,"keys":[]}`+"\n" {
		t.Fatal("expected an empty report")
	}
	if _, err := os.Stat(db); !os.IsNotExist(err) {
		t.Fatal("report created private storage")
	}
	write(t, home, "store/private.sqlite", "invalid database")
	runProject(t, 1, "conflicts", "--report", "--json")
	checkFile(t, db, "invalid database")
}

func TestConflictReportNative(t *testing.T) {
	home, _ := switchHome(t)
	db := filepath.Join(home, "store", "private.sqlite")
	t.Setenv("CAIRN_DATABASE", db)
	dir := filepath.Dir(topicFixture)
	write(t, home, topicFixture, "SYNTHETIC_PRIVATE plan")
	write(t, home, filepath.Join(dir, "guide.md"), "SYNTHETIC_PRIVATE guide")
	if r := runRefresh(t); r.New != 2 {
		t.Fatal(r)
	}
	if err := os.Rename(filepath.Join(home, dir), filepath.Join(home, "offline")); err != nil {
		t.Fatal(err)
	}
	var list []cli.MemoryConflict
	raw := runProject(t, 0, "conflicts", "--json")
	if json.Unmarshal([]byte(raw), &list) != nil || len(list) != 2 || list[0].Key >= list[1].Key {
		t.Fatal("expected two sorted conflicts")
	}
	before, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf(`{"count":2,"keys":[%q,%q]}`+"\n", list[0].Key, list[1].Key)
	for range 2 {
		if got := runProject(t, 0, "conflicts", "--report", "--json"); got != want {
			t.Fatal("expected only the count and sorted conflict keys")
		}
	}
	if after, err := os.ReadFile(db); err != nil || !bytes.Equal(before, after) {
		t.Fatal("report changed the database")
	}
}

func TestConflictReportReviewedFile(t *testing.T) {
	home, _ := switchHome(t)
	path := noteFile(t, home, "review.md", "SYNTHETIC_PRIVATE original")
	flags := []string{"--file", path, "--from", "codex", "--project", "example"}
	id := save(t, flags...).IDs[0]
	write(t, home, "review.md", "SYNTHETIC_PRIVATE incoming")
	m := pendingMemory(t, flags...)
	raw := runProject(t, 0, append([]string{"conflicts", "--report", "--json"}, flags...)...)
	if raw != fmt.Sprintf(`{"count":1,"keys":[%q]}`+"\n", m.Key) {
		t.Fatal("expected only the reviewed conflict key and count")
	}
	plain := runProject(t, 0, append([]string{"conflicts", "--report"}, flags...)...)
	if plain != "Pending conflicts (1)\n"+m.Key+"\n" {
		t.Fatal("unexpected text report")
	}
	args := approvalArgs(t, append([]string{m.Key, "--keep", "incoming"}, flags...)...)
	runProject(t, 1, append(args, "--report")...)
	if privateVersion(t, id).Content != "SYNTHETIC_PRIVATE original" {
		t.Fatal("report approved a pending change")
	}
	checkFile(t, path, "SYNTHETIC_PRIVATE incoming")
}

func TestConflictReportRejectsInvalidFlags(t *testing.T) {
	switchHome(t)
	unexpected := func(context.Context, config.Config) (*repository.Notes, error) {
		t.Error("opened storage for invalid arguments")
		return nil, context.Canceled
	}
	for _, args := range [][]string{
		{"key"}, {"--keep", "mine"}, {"--merge", "review.md"}, {"--approve", "code"}, {"--approve="},
		{"--file="}, {"--from", "codex"}, {"--project", "example"}, {"--from="}, {"--project="},
	} {
		cmd := append([]string{"conflicts", "--report", "--json"}, args...)
		if execute(t, unexpected, 1, cmd...) != "" {
			t.Fatal("unexpected report for invalid arguments")
		}
	}
}
