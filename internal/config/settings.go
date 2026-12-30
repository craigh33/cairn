package config

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/codex"
)

const (
	external = "[external]"
	// PreferencesFile contains only shareable presentation and provider preferences.
	PreferencesFile = "settings.toml"
	profileFile     = "profile.toml"
	// RootKey identifies the machine's checkout location.
	RootKey = "root"
	// DriverKey selects the local storage backend.
	DriverKey = "driver"
	// ThemeKey controls terminal colours.
	ThemeKey = "theme"
	// NoProviders selects a library without any connected agents.
	NoProviders = "none"
	// ProvidersKey defines the ordered provider menu.
	ProvidersKey = "providers"
	// PathKey selects a private SQLite file.
	PathKey = "sqlite_path"
	// ServiceKey selects a PostgreSQL connection from the user's service file.
	ServiceKey = "postgres_service"
	// ProjectKey selects a project and repository for interactive sessions.
	ProjectKey = "project"
	// SQLite is the default database driver.
	SQLite = "sqlite"
	// Auto follows terminal colour support.
	Auto = "auto"
	// Light selects colours for a light terminal background.
	Light = "light"
	// Dark selects colours for a dark terminal background.
	Dark = "dark"
	// Plain disables colours.
	Plain = "plain"
)

// Providers returns provider names in the default display order.
func Providers() []string { return []string{"claude", "codex", "cursor", "kiro", "antigravity"} }

// Preferences contains the complete portable settings allowlist.
type Preferences struct {
	Version int    `toml:"version"`
	Theme   string `toml:"theme,omitempty"`
	// An omitted list asks on first run. An explicit empty list keeps all agents disconnected.
	Providers []string `toml:"providers,omitzero"`
	// ClaudeTopics overrides the legacy default without changing project providers.
	ClaudeTopics *bool `toml:"claude_topics,omitempty"`
}

// ImportsClaudeTopics reports whether refresh may read Claude Code project topics.
func (p Preferences) ImportsClaudeTopics() bool {
	if p.ClaudeTopics != nil {
		return *p.ClaudeTopics
	}
	return slices.Contains(p.Providers, "claude")
}

// Local holds only machine-specific, non-secret overrides.
type Local struct {
	Version    int    `toml:"version"`
	Root       string `toml:"root,omitempty"`
	Driver     string `toml:"driver,omitempty"`
	Project    string `toml:"project,omitempty"`
	Repository string `toml:"repository,omitempty"`
	Service    string `toml:"postgres_service,omitempty"`
	SQLitePath string `toml:"sqlite_path,omitempty"`
}

// Settings tracks the two independent file baselines for conflict checks.
type Settings struct {
	Config                  Config
	Portable                Preferences
	Machine                 Local
	PrivateDir              string
	localData, portableData []byte
}

// Field describes an effective, non-secret preference.
type Field struct {
	Key    string `json:"key"`
	Value  string `json:"value"`
	Source string `json:"source"`
	Scope  string `json:"scope"`
}

func read(dir, name string, dest any) ([]byte, error) {
	data, exists, err := filesystem.NewPlan(dir).Read(name)
	if err != nil || !exists {
		return nil, err
	}
	if toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(dest) != nil {
		return nil, fmt.Errorf("invalid or unsupported settings in %s", name)
	}
	return data, nil
}

func (p Preferences) validate() error {
	if p.Version != 1 {
		return errors.New("settings.toml requires version = 1")
	}
	if !slices.Contains([]string{"", Auto, Light, Dark, Plain, "ocean", "heather"}, p.Theme) {
		return errors.New("choose auto, light, dark, ocean, heather or plain")
	}
	for i, v := range p.Providers {
		if !slices.Contains(Providers(), v) || slices.Contains(p.Providers[:i], v) {
			return errors.New("choose distinct supported providers")
		}
	}
	return nil
}

func (l Local) validate() error {
	if l.Version != 1 || !slices.Contains([]string{"", SQLite, "postgres"}, l.Driver) {
		return errors.New("invalid local profile version or driver")
	}
	if l.Service != "" && !models.ValidName(l.Service) {
		return errors.New("enter a PostgreSQL service name")
	}
	if (l.Project == "") != (l.Repository == "") || (l.Project != "" && !models.ValidName(l.Project)) {
		return errors.New("use project-name=/absolute/path")
	}
	for _, p := range []string{l.Root, l.SQLitePath, l.Repository} {
		if p != "" && (!filepath.IsAbs(p) || strings.ContainsAny(p, "\r\n\x00")) {
			return errors.New("use an absolute local path")
		}
	}
	return nil
}

// LocalProfile reads machine settings without opening the portable library.
func LocalProfile() (Settings, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Settings{}, errors.New("cannot resolve home directory")
	}
	s := Settings{PrivateDir: filepath.Join(home, ".local", "state", "cairn")}
	s.localData, err = read(s.PrivateDir, profileFile, &s.Machine)
	if err != nil {
		return Settings{}, err
	}
	if s.localData == nil {
		s.Machine.Version = 1
	}
	if err = s.Machine.validate(); err != nil {
		return Settings{}, err
	}
	s.Config.Root = cmp.Or(os.Getenv("CAIRN_ROOT"), s.Machine.Root, filepath.Join(home, ".cairn"))
	s.Config.Driver = cmp.Or(os.Getenv("CAIRN_DRIVER"), s.Machine.Driver, SQLite)
	s.Config.Database = s.DatabaseFor(s.Config.Driver)
	return s, nil
}

// DatabaseFor resolves the private connection for the selected driver.
func (s *Settings) DatabaseFor(driver string) string {
	if value := os.Getenv("CAIRN_DATABASE"); value != "" {
		return value
	}
	if driver == SQLite {
		return cmp.Or(s.Machine.SQLitePath, filepath.Join(s.PrivateDir, "cairn.sqlite"))
	}
	if driver == "postgres" && s.Machine.Service != "" {
		return "service=" + s.Machine.Service
	}
	return ""
}

func (s *Settings) checkRoot(root string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("cannot resolve home directory")
	}
	if err = codex.New(home).WithHome(os.Getenv("CODEX_HOME")).CheckPath(root); err != nil {
		return err
	}
	for _, path := range []string{s.PrivateDir, s.Machine.SQLitePath} {
		if path != "" && inside(root, path) {
			return errors.New("choose a checkout separate from private storage")
		}
	}
	return nil
}

func inside(root, path string) bool {
	abs, err := filepath.Abs(root)
	if err != nil {
		return true
	}
	rel, err := filepath.Rel(abs, path)
	return err == nil && filepath.IsLocal(rel)
}

// ReadSettings opens the portable preferences at the explicit or locally configured root.
func ReadSettings(root string) (Settings, error) {
	s, err := LocalProfile()
	if err != nil {
		return Settings{}, err
	}
	if root != "" {
		s.Config.Root = root
	}
	if err = s.checkRoot(s.Config.Root); err != nil {
		return Settings{}, err
	}
	s.portableData, err = read(s.Config.Root, PreferencesFile, &s.Portable)
	if err != nil {
		return Settings{}, err
	}
	if s.portableData == nil {
		s.Portable.Version = 1
	}
	return s, s.Portable.validate()
}

// Enabled returns the provider menu with the preferred provider first.
func (s *Settings) Enabled() []string {
	if s.Portable.Providers == nil {
		return Providers()
	}
	return slices.Clone(s.Portable.Providers)
}

// Fields lists settings without exposing a connection string.
func (s *Settings) Fields() []Field {
	project := ""
	if s.Machine.Project != "" {
		project = s.Machine.Project + "=" + s.Machine.Repository
	}
	sqlitePath := cmp.Or(s.Machine.SQLitePath, filepath.Join(s.PrivateDir, "cairn.sqlite"))
	service := s.Machine.Service
	if os.Getenv("CAIRN_DATABASE") != "" {
		if s.Config.Driver == SQLite {
			sqlitePath = external
		} else {
			service = external
		}
	}
	return []Field{
		field(ThemeKey, cmp.Or(s.Portable.Theme, Auto), s.Portable.Theme != "", ""),
		field(ProvidersKey, cmp.Or(strings.Join(s.Enabled(), ","), NoProviders), s.Portable.Providers != nil, ""),
		field(RootKey, s.Config.Root, s.Machine.Root != "", "CAIRN_ROOT"),
		field(DriverKey, s.Config.Driver, s.Machine.Driver != "", "CAIRN_DRIVER"),
		field(PathKey, sqlitePath, s.Machine.SQLitePath != "", "CAIRN_DATABASE"),
		field(ServiceKey, service, s.Machine.Service != "", "CAIRN_DATABASE"),
		field(ProjectKey, project, project != "", ""),
	}
}

func field(key, value string, set bool, env string) Field {
	f := Field{Key: key, Value: value, Scope: "portable", Source: "default"}
	if env != "" || key == ProjectKey {
		f.Scope = "local"
	}
	if set {
		f.Source = f.Scope
	}
	if env != "" && os.Getenv(env) != "" && (env != "CAIRN_DATABASE" || value == external) {
		f.Source = env
	}
	return f
}

// Change stages a validated change. An empty value resets the key.
func (s *Settings) Change(key, value string) error {
	switch key {
	case ThemeKey:
		s.Portable.Theme = value
	case ProvidersKey:
		s.Portable.Providers = nil
		if value == NoProviders {
			s.Portable.Providers = []string{}
		} else if value != "" {
			for v := range strings.SplitSeq(value, ",") {
				s.Portable.Providers = append(s.Portable.Providers, strings.TrimSpace(v))
			}
		}
	case RootKey:
		s.Machine.Root = value
	case DriverKey:
		s.Machine.Driver = value
	case ProjectKey:
		s.Machine.Project, s.Machine.Repository, _ = strings.Cut(value, "=")
	case ServiceKey:
		s.Machine.Service = value
	case PathKey:
		s.Machine.SQLitePath = value
	default:
		return errors.New("unknown setting")
	}
	return errors.Join(s.Portable.validate(), s.Machine.validate())
}

// Save commits the selected settings file with its original baseline.
func (s *Settings) Save(key string) error {
	if err := errors.Join(s.Portable.validate(), s.Machine.validate()); err != nil {
		return err
	}
	if key == RootKey || key == PathKey {
		if err := s.validatePaths(key); err != nil {
			return err
		}
	}
	dir, name, original := s.Config.Root, PreferencesFile, s.portableData
	var value any = s.Portable
	switch key {
	case RootKey, DriverKey, PathKey, ProjectKey, ServiceKey:
		dir, name, original, value = s.PrivateDir, profileFile, s.localData, s.Machine
	case ThemeKey, ProvidersKey:
	default:
		return errors.New("unknown setting")
	}
	data, err := toml.Marshal(value)
	if err != nil {
		return errors.New("cannot encode settings")
	}
	plan := filesystem.NewPlan(dir)
	if err = plan.Add(models.File{Path: name, Data: data}, original); err != nil {
		return err
	}
	return plan.Apply(filepath.Join(s.PrivateDir, "backups"))
}

func (s *Settings) validatePaths(key string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return errors.New("cannot resolve home directory")
	}
	root := cmp.Or(s.Machine.Root, filepath.Join(home, ".cairn"))
	if err = s.checkRoot(root); err != nil {
		return err
	}
	if key == PathKey {
		return s.checkRoot(s.Config.Root)
	}
	var prefs Preferences
	data, err := read(root, PreferencesFile, &prefs)
	if err != nil || data == nil {
		return err
	}
	return prefs.validate()
}

// EnsurePreferences seeds a new checkout without rewriting existing preferences.
func (s *Settings) EnsurePreferences() error {
	if s.portableData != nil {
		return nil
	}
	return s.Save(ProvidersKey)
}
