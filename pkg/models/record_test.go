package models_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
)

func TestDocumentedManifest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		path  string
		valid bool
	}{{"valid/cairn.json", true}, {"invalid.json", false}} {
		data, err := os.ReadFile("../../docs/architecture/testdata/" + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		var manifest models.Manifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			t.Fatal(err)
		}
		if err := manifest.Validate(); (err == nil) != tc.valid {
			t.Fatalf("%s: %v", tc.path, err)
		}
		if tc.valid {
			entry := manifest.Entries[0]
			for _, change := range []func(*models.Entry){
				func(e *models.Entry) { e.Path = "other.md" },
				func(e *models.Entry) { e.ID = "other" },
			} {
				duplicate := entry
				change(&duplicate)
				bad := models.Manifest{Version: 1, Entries: []models.Entry{entry, duplicate}}
				if bad.Validate() == nil {
					t.Fatal("ambiguous record accepted")
				}
			}
		}
	}
}

func TestPathsStayWithinScope(t *testing.T) {
	t.Parallel()
	for _, path := range []string{".", "../escape", "a/../b", "/home/test", "C:/temp", "a\\b", "a//b"} {
		if models.ValidPath(path) {
			t.Errorf("unsafe path %q", path)
		}
	}
	if (models.Scope{Directory: "subdir"}).Validate() == nil {
		t.Error("directory lacks a project")
	}
}

func TestRetirement(t *testing.T) {
	t.Parallel()
	hash := strings.Repeat("a", 64)
	m := models.Retirement{
		ID:           "decision",
		ScopeID:      models.StableID("retired", models.Scope{}, ""),
		Revision:     1,
		Fingerprints: []string{hash},
	}
	valid := models.Manifest{Version: 1, Entries: []models.Entry{}, Retired: []models.Retirement{m}}
	if err := valid.Validate(); err != nil {
		t.Fatal(err)
	}
	later := m
	later.Revision = 2
	later.Fingerprints = []string{strings.Repeat("b", 64), hash}
	merged, err := later.Merge(m)
	if err != nil || merged.Revision != 2 || !slices.Equal(merged.Fingerprints, []string{hash, later.Fingerprints[0]}) {
		t.Fatal(merged, err)
	}
	later.ScopeID = models.StableID("retired", models.Scope{Project: "other"}, "")
	if _, err = m.Merge(later); err == nil {
		t.Fatal("merged different scopes")
	}
	records, err := valid.MergeRetirements(map[string]models.Retirement{m.ID: merged, "other": later})
	if err != nil || len(records) != 1 || records[0].Revision != 2 || valid.Retired[0].Revision != 1 {
		t.Fatal(records, err)
	}
	for _, invalid := range []func(*models.Retirement){
		func(r *models.Retirement) { r.ScopeID = "../private" },
		func(r *models.Retirement) { r.ID = "team/shared/decision" },
		func(r *models.Retirement) { r.Revision = 0 },
		func(r *models.Retirement) { r.Fingerprints = nil },
		func(r *models.Retirement) { r.Fingerprints = []string{strings.ToUpper(hash)} },
		func(r *models.Retirement) { r.Fingerprints = []string{hash, hash} },
	} {
		r := m
		invalid(&r)
		if r.Validate() == nil {
			t.Fatal(r)
		}
	}
	valid.Retired = append(valid.Retired, m)
	if valid.Validate() == nil {
		t.Fatal("duplicate retirement")
	}
}

func TestValidName(t *testing.T) {
	t.Parallel()
	grammar := regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,127}$`)
	check := func(s string) {
		t.Helper()
		if models.ValidName(s) != grammar.MatchString(s) {
			t.Errorf("changed identifier grammar for %q", s)
		}
	}
	for _, name := range []string{"", "a", "9.B-c_d", "Glèann", "a\n", strings.Repeat("a", 128), strings.Repeat("a", 129)} {
		check(name)
	}
	for i := range 256 {
		b := string([]byte{byte(i)})
		check(b + "a")
		check("a" + b)
	}
}

func BenchmarkValidName(b *testing.B) {
	for b.Loop() {
		if !models.ValidName("cairn-frontend-8f329b40") {
			b.Fatal("rejected a project identifier")
		}
	}
}

func TestManifestPlugins(t *testing.T) {
	t.Parallel()
	m := models.Manifest{Version: 1, Entries: []models.Entry{}, Plugins: []models.Plugin{{
		ID: "team", Repo: "example/team", Modules: []models.ModuleSelection{{ID: "docs", Enabled: true}, {ID: "api"}},
	}}}
	if m.Validate() == nil {
		t.Fatal("v1 accepted subscriptions")
	}
	m.Version = 2
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var got models.Manifest
	if err = json.Unmarshal(raw, &got); err != nil || got.Plugins[0].Modules[1].Enabled {
		t.Fatal("disabled module changed on restore", err)
	}
	m.Plugins[0].Modules[1].ID = "DOCS"
	if m.Validate() == nil {
		t.Fatal("case-insensitive duplicate accepted")
	}
}
