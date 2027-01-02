package tui

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/pkg/models"
)

func (m *Model) setupRoot() tea.Cmd {
	return m.input("Choose a library directory", m.prefs.Config.Root, func(path string) tea.Cmd {
		if !filepath.IsAbs(path) {
			m.status = "Enter an absolute directory"
			return nil
		}
		if os.Getenv("CAIRN_ROOT") != "" && path != m.prefs.Config.Root {
			m.status = "CAIRN_ROOT sets the library location. Unset it to switch."
			return nil
		}
		return m.run("Reading preferences", false, func(_ context.Context) result {
			prefs, err := config.ReadSettings(path)
			if err != nil {
				return result{err: err}
			}
			return result{apply: func(ui *Model) { ui.prefs = prefs; ui.providerPicker(setup) }}
		})
	})
}

func (m *Model) providerPicker(source string) {
	m.goTo(choose)
	m.choices = m.prefs.Enabled()
	m.source = source
	m.back = source
}

func (m *Model) toggleProvider() {
	providers := config.Providers()
	picker := m.page == providerSync || m.page == choose && m.source == firstRun
	if picker && m.pos == len(providers) {
		m.importTopics, m.topicsSet = !m.importTopics, true
		m.status = ""
		return
	}
	tool := providers[m.pos]
	m.toggleChoice(tool)
	if picker && tool == claudeName && !m.topicsSet {
		m.importTopics = slices.Contains(m.choices, tool)
	}
}

func (m *Model) toggleChoice(name string) {
	i := slices.Index(m.choices, name)
	if i < 0 {
		m.choices = append(m.choices, name)
	} else {
		m.choices = slices.Delete(m.choices, i, i+1)
	}
	m.status = ""
}

func (m *Model) saveProviders() tea.Cmd {
	if m.source == firstRun {
		return m.initialSync()
	}
	value := strings.Join(m.choices, ",")
	if value == "" {
		value = config.NoProviders
	}
	if m.source != setup {
		return m.changeSetting(config.ProvidersKey, value)
	}
	prefs := m.prefs
	if err := prefs.Change(config.ProvidersKey, value); err != nil {
		m.status = failedPrefix + err.Error()
		return nil
	}
	if os.Getenv("CAIRN_ROOT") == "" {
		if err := prefs.Change(config.RootKey, prefs.Config.Root); err != nil {
			m.status = failedPrefix + err.Error()
			return nil
		}
	}
	summary := fmt.Sprintf(
		"Library\n%s\n\nProviders\n%s\n\nLocal database  ·  %s\n\n%s\n%s\n\nSave settings and prepare the library. Your agent files stay untouched.",
		prefs.Config.Root,
		cmp.Or(agentNames(m.choices), "No providers"),
		prefs.Config.Driver,
		filepath.Join(prefs.Config.Root, config.PreferencesFile),
		filepath.Join(prefs.PrivateDir, "profile.toml"),
	)
	return m.ask("Finish setup?", summary, func() tea.Cmd {
		return m.startLibrary(prefs)
	})
}

func (m *Model) startLibrary(prefs config.Settings) tea.Cmd {
	open := m.open
	return m.run("Preparing your library", true, func(ctx context.Context) result {
		if err := prefs.Save(config.ProvidersKey); err != nil {
			return result{err: err}
		}
		if err := prefs.Save(config.RootKey); err != nil {
			return result{err: err}
		}
		return synced(ctx, prefs, open)
	})
}

func (m *Model) selectedSetting() (config.Field, bool) {
	f := m.prefs.Fields()[m.pos]
	return f, strings.HasPrefix(f.Source, "CAIRN_")
}

func (m *Model) settingsKey(key string) tea.Cmd {
	switch key {
	case "o":
		return m.openVault()
	case "p":
		return m.openDefaults()
	case keyEnter, "r":
	default:
		return nil
	}
	f, locked := m.selectedSetting()
	if locked {
		m.status = "Unset " + f.Source + " to change this setting"
		return nil
	}
	if key == "r" {
		return m.changeSetting(f.Key, "")
	}
	if f.Key == config.ProjectKey {
		return m.scope()
	}
	if f.Key == config.ProvidersKey {
		m.providerPicker(settings)
		return nil
	}
	label := f.Key
	switch f.Key {
	case config.ThemeKey:
		label = "Theme   auto · light · dark · ocean · heather · plain"
	case config.DriverKey:
		label = "Local driver   sqlite · postgres (requires a connection)"
	case config.RootKey:
		label = "Library   absolute directory"
	case config.ServiceKey:
		label = "PostgreSQL service name from .pg_service.conf"
	case config.PathKey:
		label = "Local SQLite file   absolute path"
	}
	return m.input(label, f.Value, func(value string) tea.Cmd {
		return m.changeSetting(f.Key, value)
	})
}

func (m *Model) changeSetting(key, value string) tea.Cmd {
	prefs := m.prefs
	if err := prefs.Change(key, value); err != nil {
		m.status = failedPrefix + err.Error()
		return nil
	}
	file := filepath.Join(prefs.PrivateDir, "profile.toml")
	if key == config.ThemeKey || key == config.ProvidersKey {
		file = filepath.Join(prefs.Config.Root, config.PreferencesFile)
	}
	newValue := value
	if newValue == "" {
		newValue = "Reset to default"
	}
	if key == config.ProvidersKey && len(m.receivers) > 0 {
		newValue += "\n\nMemory sync stays on for " + agentNames(m.receivers) +
			". Use g on Overview to change who receives notes."
	}
	open := m.open
	fromProviders := key == config.ProjectKey && m.back == providers
	return m.ask("Save "+key+"?", newValue+"\n\n"+file, func() tea.Cmd {
		return m.run("Saving settings", true, func(ctx context.Context) result {
			if err := prefs.Save(key); err != nil {
				return result{err: err}
			}
			if key == config.ProvidersKey {
				return synced(ctx, prefs, open)
			}
			if fromProviders {
				s, err := config.ReadSettings("")
				if err != nil {
					return result{err: err}
				}
				w := cli.Workspace{Project: s.Machine.Project, Repo: s.Machine.Repository, Root: s.Config.Root}
				state, err := providerInventory(ctx, w, s, open)
				return result{err: err, apply: func(ui *Model) {
					ui.project, ui.repo, ui.prefs = w.Project, w.Repo, s
					ui.openSources(state)
				}}
			}
			return refreshed(ctx, "Settings saved", cli.SyncReport{})
		})
	})
}

func (m *Model) scope() tea.Cmd {
	label := "Project name   ·   leave blank for personal"
	if m.repair.BoundRepository != "" {
		if m.page != settings {
			return m.openProjectBinding()
		}
		label = "Default project outside confirmed checkouts"
	}
	return m.input(label, m.prefs.Machine.Project, func(v string) tea.Cmd {
		v = strings.TrimSpace(v)
		if err := (models.Scope{Project: v}).Validate(); err != nil {
			m.status = failedPrefix + err.Error()
			return nil
		}
		if v == "" {
			return m.changeSetting(config.ProjectKey, "")
		}
		wd, _ := os.Getwd()
		if v == m.prefs.Machine.Project && m.prefs.Machine.Repository != "" {
			wd = m.prefs.Machine.Repository
		}
		m.page = m.back
		return m.input("Repository directory for "+v, wd, func(path string) tea.Cmd {
			abs, err := filepath.Abs(path)
			if err != nil || path == "" {
				m.status = "Enter a repository directory"
				return nil
			}
			info, err := os.Stat(abs)
			if err != nil || !info.IsDir() {
				m.status = "Choose an existing directory"
				return nil
			}
			return m.changeSetting(config.ProjectKey, v+"="+abs)
		})
	})
}
