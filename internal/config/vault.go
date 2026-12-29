package config

import (
	"errors"
	"path/filepath"

	"github.com/pelletier/go-toml/v2"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

const vaultProfile = "obsidian.toml"

// Vault holds one machine-local folder selection. Only a repository binding opts into recall.
type Vault struct {
	Folder     string            `toml:"folder,omitempty"`
	Project    string            `toml:"project,omitempty"`
	Repository string            `toml:"repository,omitempty"`
	Storage    string            `toml:"storage,omitempty"`
	Notes      []string          `toml:"notes,omitempty"`
	Bindings   map[string]string `toml:"bindings,omitempty"`
	// Relinks keeps reviewed IDs by storage, folder, scope and path hash after disconnect.
	Relinks  map[string]string `toml:"relinks,omitempty"`
	original []byte
}

// Vault reads the optional private connection without touching the vault.
func (s *Settings) Vault() (Vault, error) {
	var v Vault
	raw, err := read(s.PrivateDir, vaultProfile, &v)
	v.original = raw
	return v, err
}

// SaveVault checks the original private profile before replacing or clearing it.
func (s *Settings) SaveVault(v Vault) error {
	data, err := toml.Marshal(v)
	if err != nil {
		return errors.New("cannot encode vault selection")
	}
	plan := filesystem.NewPlan(s.PrivateDir)
	if err = plan.Add(models.File{Path: vaultProfile, Data: data}, v.original); err != nil {
		return err
	}
	return plan.Apply(filepath.Join(s.PrivateDir, "backups"))
}

// StorageID binds consent to the reviewed library and database without storing credentials.
func (s *Settings) StorageID() string {
	return models.StableID("storage", models.Scope{}, s.Config.Root+"\x00"+s.Config.Driver+"\x00"+s.Config.Database)
}

// GrantStorageID also checks where local paths point when an agent runs
// from a different directory. The database and library may not exist yet.
func (s *Settings) GrantStorageID() (string, error) {
	target := *s
	var err error
	target.Config.Root, err = ResolvePath(s.Config.Root)
	if err != nil {
		return "", err
	}
	if s.Config.Driver == SQLite {
		target.Config.Database, err = ResolvePath(s.Config.Database)
		if err != nil {
			return "", err
		}
	}
	return target.StorageID(), nil
}

// CheckVault keeps input trees separate from every location Cairn may write.
func (s *Settings) CheckVault(dir string) error {
	protected := []string{s.Config.Root, s.PrivateDir}
	if s.Config.Driver == SQLite {
		protected = append(protected, s.Config.Database)
	}
	for _, name := range protected {
		target, err := ResolvePath(name)
		if err != nil || inside(dir, target) || inside(target, dir) {
			return errors.New("select a folder separate from the library, private profile and database")
		}
	}
	return nil
}
