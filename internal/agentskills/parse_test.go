package agentskills_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/agentskills"
)

func TestMetadataBoundaries(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		desc, compat int
		valid        bool
	}{
		{strings.Repeat("a", 64), 1024, 500, true}, {strings.Repeat("a", 65), 1, 1, false},
		{"a--b", 1, 1, false}, {"a-", 1, 1, false}, {"-a", 1, 1, false}, {"a", 1025, 1, false}, {"a", 1, 501, false}, {"a", 0, 1, false},
	} {
		data := "---\nname: " + tc.name + "\ndescription: " + strings.Repeat(
			"é",
			tc.desc,
		) + "\ncompatibility: " + strings.Repeat(
			"x",
			tc.compat,
		) + "\n---\n"
		_, err := agentskills.Parse(tc.name, []byte(data))
		if (err == nil) != tc.valid {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}

func TestRejectExternalLink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../../private", filepath.Join(dir, "demo", "helper")); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if _, _, err := agentskills.Read(
		t.Context(),
		root,
		"demo",
	); err == nil ||
		!strings.Contains(err.Error(), "unsafe") {
		t.Fatal(err)
	}
}
