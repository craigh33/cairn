package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/config"
)

func isolated(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	for _, key := range []string{"CAIRN_ROOT", "CAIRN_DRIVER", "CAIRN_DATABASE"} {
		t.Setenv(key, "")
	}
	return home
}

func load(t *testing.T, root string) config.Settings {
	t.Helper()
	s, err := config.ReadSettings(root)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func save(t *testing.T, s config.Settings, key, value string) {
	t.Helper()
	if err := s.Change(key, value); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(key); err != nil {
		t.Fatal(err)
	}
}

func TestPreferencesTravelWithoutMachineState(t *testing.T) {
	home := isolated(t)
	root := filepath.Join(home, "dotfiles", ".cairn")
	save(t, load(t, ""), config.RootKey, root)
	save(t, load(t, ""), config.ThemeKey, "heather")
	save(t, load(t, ""), config.ProvidersKey, "codex,claude")
	save(t, load(t, ""), config.ProjectKey, "demo="+home)
	save(t, load(t, ""), config.ServiceKey, "private-store")
	save(t, load(t, ""), config.DriverKey, "postgres")
	a := load(t, "")
	if a.Config.Root != root || a.Machine.Repository != home || a.Config.Database != "service=private-store" {
		t.Fatal("missing local values")
	}
	t.Setenv("CAIRN_ROOT", filepath.Join(home, "other"))
	t.Setenv("CAIRN_DATABASE", "private-value")
	b := load(t, root)
	if b.Config.Root != root || strings.Contains(fmt.Sprint(b.Fields()), "private-value") {
		t.Fatal("incorrect override or credential leak")
	}
	other := isolated(t)
	c := load(t, root)
	if c.Enabled()[0] != "codex" || c.Portable.Theme != "heather" || c.Machine.Project != "" ||
		c.Config.Driver != config.SQLite ||
		!strings.HasPrefix(c.Config.Database, other) {
		t.Fatal("clone did not separate local and portable settings")
	}
}

func TestDisconnectedProvidersSurvivePreferenceChanges(t *testing.T) {
	isolated(t)
	save(t, load(t, ""), config.ThemeKey, config.Plain)
	if load(t, "").Portable.Providers != nil {
		t.Fatal("unset providers must prompt on first launch")
	}
	save(t, load(t, ""), config.ProvidersKey, config.NoProviders)
	save(t, load(t, ""), config.ThemeKey, "heather")
	restored := load(t, "")
	if restored.Portable.Providers == nil || len(restored.Enabled()) != 0 {
		t.Fatal("empty selection re-enabled providers")
	}
	save(t, restored, config.ProvidersKey, "")
	if load(t, "").Portable.Providers != nil {
		t.Fatal("reset did not restore first-run choice")
	}
}

func TestSettingsRejectUnknownAndStaleWrites(t *testing.T) {
	isolated(t)
	s := load(t, "")
	save(t, s, config.ThemeKey, "plain")
	if err := s.Change(config.ThemeKey, "ocean"); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(config.ThemeKey); err == nil {
		t.Fatal("accepted stale edit")
	}
	if load(t, "").Portable.Theme != config.Plain {
		t.Fatal("lost concurrent edit")
	}
	for key, value := range map[string]string{"remote": "other", "theme": "unknown", "providers": "kiro,kiro", "driver": "mysql", "postgres_service": "user=admin", "sqlite_path": "relative"} {
		copySettings := s
		if copySettings.Change(key, value) == nil {
			t.Errorf("accepted %s", key)
		}
	}
	for _, value := range []string{"version=2", "version=1\nroot='private-value'", "version=1\nproviders=['unknown']", "version=1\npassword='private-value'"} {
		if err := os.WriteFile(filepath.Join(s.Config.Root, config.PreferencesFile), []byte(value), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := config.ReadSettings(""); err == nil || strings.Contains(err.Error(), "private-value") {
			t.Fatal("invalid file accepted or leaked")
		}
		if local, err := config.LocalProfile(); err != nil || local.PrivateDir != s.PrivateDir ||
			local.Config != s.Config {
			t.Fatal("portable preferences affected the local profile", err)
		}
	}
}
