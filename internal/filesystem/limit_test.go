package filesystem_test

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
)

func TestReadLimit(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	plan := filesystem.NewPlan(root)
	if _, ok, err := plan.ReadLimit("missing", 2); ok || err != nil {
		t.Fatal("missing file", err)
	}
	if err := os.WriteFile(filepath.Join(root, "skill"), []byte("note"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, limit := range []int64{0, 4, 5} {
		if data, ok, err := plan.ReadLimit("skill", limit); !ok || err != nil || string(data) != "note" {
			t.Fatal(limit, ok, err)
		}
	}
	for _, limit := range []int64{-1, 3, math.MaxInt64} {
		if data, ok, err := plan.ReadLimit("skill", limit); ok || err == nil || len(data) != 0 {
			t.Fatal("unexpected partial read", limit)
		}
	}
	if _, ok, err := plan.ReadLimit("../escape", 4); ok || err == nil {
		t.Fatal("escaped root")
	}
}
