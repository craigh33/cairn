package kiro_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/kiro"
)

const nativeRoot = ".kiro/skills"
const sharedRoot = ".agents/skills"

func linkReview(t *testing.T, dir, root, target string) {
	t.Helper()
	base := filepath.Join(dir, root)
	if err := os.MkdirAll(base, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(base, "review")); err != nil {
		t.Fatal(err)
	}
}

func TestSharedSkillAlias(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ physical, link string }{{nativeRoot, sharedRoot}, {sharedRoot, nativeRoot}} {
		t.Run(tc.physical, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			folder := filepath.Join(dir, tc.physical, "review")
			if err := os.MkdirAll(folder, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(
				filepath.Join(folder, "SKILL.md"),
				[]byte("---\nname: review\ndescription: Check\n---\nReview."),
				0o600,
			); err != nil {
				t.Fatal(err)
			}
			linkReview(t, dir, tc.link, "../../"+tc.physical+"/review")
			p := kiro.New(dir)
			verifyAliases(t, p, tc.physical, tc.link)
			if tc.link == nativeRoot {
				if _, err := p.Skills(t.Context(), models.Scope{}); err == nil {
					t.Fatal("followed alias to disabled root")
				}
			}
		})
	}
}

func TestInvalidSharedAliases(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"../../.agents/skills/review", "../../.agents/skills/other", "/tmp/review", "../../.other/skills/review", "../../.agents/skills/../skills/review"} {
		dir := t.TempDir()
		linkReview(t, dir, nativeRoot, target)
		if _, err := kiro.New(dir).WithSharedSkills().Skills(t.Context(), models.Scope{}); err == nil {
			t.Fatal("accepted", target)
		}
	}
	dir := t.TempDir()
	linkReview(t, dir, nativeRoot, "../../.agents/skills/review")
	linkReview(t, dir, sharedRoot, "../../.kiro/skills/review")
	if _, err := kiro.New(dir).WithSharedSkills().Skills(t.Context(), models.Scope{}); err == nil {
		t.Fatal("accepted cycle")
	}
}

func verifyAliases(t *testing.T, p kiro.Provider, physical, link string) {
	t.Helper()
	for _, scope := range []models.Scope{{}, {Project: "demo"}} {
		items, err := p.WithSharedSkills().Skills(t.Context(), scope)
		if err != nil || len(items) != 1 {
			t.Fatal(items, err)
		}
		warnings := strings.Join(items[0].Warnings, " ")
		if items[0].Extensions["native.path"] != physical+"/review" ||
			!strings.Contains(warnings, link+"/review") ||
			strings.Count(warnings, "Codex, Cursor, Kiro and Antigravity may discover") != 1 {
			t.Fatal(items)
		}
	}
}
