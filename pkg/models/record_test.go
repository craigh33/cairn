package models_test

import (
	"encoding/json"
	"os"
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
