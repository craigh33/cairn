package policy_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/craigh33/cairn/internal/agentskills/policy"
	"github.com/craigh33/cairn/internal/repository/dotfiles"
	"github.com/craigh33/cairn/internal/repository/modules"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	plain  = "---\nname: check\ndescription: Check docs\n---\nRead docs."
	manual = "---\nname: check\ndescription: Check docs\ndisable-model-invocation: true\n---\nRead docs."
)

func writeCheckout(t *testing.T, source, activation, doc string) (string, models.Entry) {
	t.Helper()
	entry := models.Entry{
		ID: "check", Kind: models.Bundle, Path: "personal/skills/check",
		Source:     models.Origin{Tool: source, Format: "agent-skills"},
		Activation: activation, Revision: 1, Updated: time.Unix(1, 0).UTC(),
	}
	if source == "cursor" {
		entry.Scope = models.Scope{Project: "demo"}
		entry.Path = "projects/demo/skills/check"
		entry.Targets = []string{"cursor"}
	}
	dir := t.TempDir()
	data, err := json.Marshal(models.Manifest{Version: 1, Entries: []models.Entry{entry}})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "cairn.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(dir, entry.Path)
	if err = os.MkdirAll(bundle, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(bundle, "SKILL.md"), []byte(doc), 0600); err != nil {
		t.Fatal(err)
	}
	return dir, entry
}

func TestVerifySource(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, source, activation, doc string
		changed, broken               bool
	}{
		{"profile disabled", "codex", "disabled", plain, false, false},
		{"manual", "claude", "manual", manual, false, false},
		{"removed restriction", "claude", "manual", plain, true, false},
		{"new restriction", "claude", "", manual, true, false},
		{"Cursor manual", "cursor", "manual", manual, false, false},
		{"Cursor removed restriction", "cursor", "manual", plain, true, false},
		{"Cursor new restriction", "cursor", "", manual, true, false},
		{"generic source", "cairn", "", manual, false, false},
		{"broken reference", "cairn", "", plain + " [missing](missing.md)", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir, entry := writeCheckout(t, tc.source, tc.activation, tc.doc)
			item, err := dotfiles.ReadEntry(t.Context(), dir, entry)
			if (err != nil) != tc.changed || (err != nil && !strings.Contains(err.Error(), "policy changed")) ||
				(len(item.Warnings) > 0) != tc.broken || item.Activation != tc.activation {
				t.Fatal("unexpected checkout decision", item, err)
			}
			snapshot, err := modules.Check(t.Context(), dir)
			if err != nil || len(snapshot.Modules) != 1 {
				t.Fatal(snapshot, err)
			}
			mod := snapshot.Modules[0]
			if (len(mod.Rejected) == 1) != (tc.changed || tc.broken) || len(mod.Rejected)+len(mod.Entries) != 1 {
				t.Fatal("unexpected catalogue decision", mod)
			}
			if len(mod.Entries) == 1 && mod.Entries[0].Activation != tc.activation {
				t.Fatal("catalogue lost skill policy", mod)
			}
		})
	}
}

func TestUnrestricted(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, doc, metadata string
		allowed             bool
	}{
		{"plain", plain, "", true},
		{"Claude manual", manual, "", false},
		{"Claude tools", plain + " allowed-tools: Read", "", false},
		{"Codex manual", plain, "policy:\n  allow_implicit_invocation: false", false},
		{"Codex tools", plain, "dependencies:\n  tools: []", false},
		{"invalid metadata", plain, "policy: [", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			files := []models.File{{Path: "SKILL.md", Data: []byte(tc.doc)}}
			if tc.metadata != "" {
				files = append(files, models.File{Path: "agents/openai.yaml", Data: []byte(tc.metadata)})
			}
			if policy.Unrestricted(files) != tc.allowed {
				t.Fatal("unexpected native policy")
			}
		})
	}
}
