package config_test

import (
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/config"
)

func TestPortableRoot(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CAIRN_DATABASE", "")
	t.Setenv("CAIRN_DRIVER", "")

	for _, root := range []string{"", filepath.Join(home, "repo", ".cairn"), filepath.Join(home, ".dotfiles", "cairn")} {
		t.Setenv("CAIRN_ROOT", root)
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		want := root
		if want == "" {
			want = filepath.Join(home, ".cairn")
		}
		if cfg.Root != want {
			t.Errorf("portable checkout = %q, want %q", cfg.Root, want)
		}
		if db := filepath.Join(home, ".local", "state", "cairn", "cairn.sqlite"); cfg.Database != db {
			t.Errorf("private database = %q, want %q", cfg.Database, db)
		}
	}
}
