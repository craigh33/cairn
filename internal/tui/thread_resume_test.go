package tui_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/sqlite"
	"github.com/craigh33/cairn/pkg/service"
)

func TestReviewThreadCopy(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("requires Git")
	}
	s, db, thread := threadSession(t)
	t.Setenv("PATH", filepath.Dir(git))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	fixture(t, os.Getenv("HOME"), "garden/.git/HEAD", "ref: refs/heads/main\n")
	for _, args := range [][]string{
		{"init", "--template=", "--quiet"},
		{"-c", "user.name=Fixture", "-c", "user.email=test@example.invalid", "commit", "--allow-empty", "-m", "Start"},
	} {
		if data, e := exec.CommandContext(t.Context(), git, args...).CombinedOutput(); e != nil {
			t.Fatal(e, string(data))
		}
	}
	setup, err := cli.PrepareProjectSetup(
		t.Context(),
		[]cli.SwitchOptions{{Tool: "claude", Project: thread.Project, Recall: true}},
		func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
			return sqlite.Preview(ctx, cfg.Database)
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err = setup.Apply(); err != nil {
		t.Fatal(err)
	}
	s.model.Update(tea.WindowSizeMsg{Width: 110, Height: 36})
	s.complete(s.press(tea.KeyEnter))
	s.press(' ')
	s.press(tea.KeyDown)
	s.press(tea.KeyDown)
	s.press(' ')
	s.press(tea.KeyEnter)
	s.press(tea.KeyPgDown)
	for range 3 {
		s.press(tea.KeyUp)
	}
	s.press(tea.KeyEnter)
	s.show("› Agent")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.show("› claude")
	s.press(tea.KeyEnter)
	s.show("› Include")
	s.press(tea.KeyEnter)
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("› Question")
	s.press(tea.KeyEnter)
	s.show(thread.Project)
	const question = "What about rollback?"
	s.model.Update(tea.PasteMsg{Content: question})
	s.press('\x13')
	// Each transfer rechecks the branch with a one-second Git deadline.
	transfer := func(key rune) {
		t.Helper()
		cmd := s.press(key)
		synctest.Test(t, func(t *testing.T) {
			session{t, s.model}.complete(cmd)
		})
	}

	s.show("› Review and copy")
	transfer(tea.KeyEnter)
	s.show("Copy to the clipboard?")
	s.show("Fresh claude session")
	s.show("Omitted turns [2]")
	s.show("Recap")
	s.show(question)
	if strings.Contains(s.model.View().Content, "transaction") {
		t.Fatal("preview included omitted evidence")
	}
	if s.press(tea.KeyEnter) != nil {
		t.Fatal("default action copied data")
	}
	s.show("› Review and copy")
	transfer(tea.KeyEnter)
	cmd := s.press('y')
	batch := cmd().(tea.BatchMsg)
	var copied tea.Msg
	synctest.Test(t, func(_ *testing.T) { copied = batch[0]() })
	_, copyCmd := s.model.Update(copied)
	if copyCmd == nil {
		t.Fatal("missing clipboard command", s.model.View().Content)
	}
	want, err := service.ResumeThread(thread, []int{1, 3}, 3, "recap", question)
	if err != nil || fmt.Sprint(copyCmd()) != want.Payload {
		t.Fatal("wrong clipboard selection", err)
	}
	s.show("› Paste answer")
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "Discard this answer"})
	s.press(tea.KeyUp)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: " "})
	s.press(tea.KeyDown)
	s.press(tea.KeyEnter)
	s.show("paste its visible answer first")
	s.press(tea.KeyUp)
	s.press(tea.KeyEnter)
	s.model.Update(tea.PasteMsg{Content: "Keep both readers.\r\n\tThen migrate."})
	s.show("› Review and save reply")
	transfer(tea.KeyEnter)
	s.show("Save reply in this discussion?")
	s.show(question)
	s.show("Keep both readers.")
	s.press(tea.KeyEsc)
	prior, err := db.Thread(t.Context(), thread.Project, thread.ID)
	if err != nil || prior.Revision != thread.Revision {
		t.Fatal("saved on cancel", err)
	}
	transfer(tea.KeyEnter)
	prior.Title, prior.Revision = "Updated in another session", prior.Revision+1
	if err = db.SaveThread(t.Context(), prior, thread.Revision); err != nil {
		t.Fatal(err)
	}
	transfer('y')
	s.show("review the reply again")
	s.show("› Review and save reply")
	transfer(tea.KeyEnter)
	s.show(question)
	s.show("Keep both readers.")
	transfer('y')
	s.show("Reply saved")
	saved, err := db.Thread(t.Context(), thread.Project, thread.ID)
	if err != nil || len(saved.Turns) != 5 {
		t.Fatal("expected an appended question and answer", err)
	}
	if saved.Turns[3].Text != question || saved.Turns[3].ParentID != thread.Turns[2].ID ||
		saved.Turns[4].ParentID != saved.Turns[3].ID ||
		saved.Turns[4].Origin != "claude" ||
		saved.Turns[4].Text != "Keep both readers.\n\tThen migrate." {
		t.Fatal("reply or parent changed", err)
	}
}
