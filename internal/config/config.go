// Package config resolves machine-local settings.
package config

import (
	"errors"
	"os"
	"path/filepath"
)

// Config holds local settings. Never serialise the database connection.
type Config struct {
	Driver   string
	Database string
	Root     string
	ReadOnly bool // Inspect private notes without creating or migrating a database.
}

// Load resolves environment overrides and local defaults.
func Load() (Config, error) {
	s, err := localProfile()
	return s.Config, err
}

// LoadDriver selects the database after an explicit driver override.
func LoadDriver(driver string) (Config, error) {
	s, err := localProfile()
	if err != nil {
		return Config{}, err
	}
	s.Config.Driver = driver
	s.Config.Database = s.DatabaseFor(driver)
	return s.Config, nil
}

// CheckPrivateDatabase rejects SQLite files within the portable checkout,
// including redirected storage through an existing parent link.
func (c Config) CheckPrivateDatabase() error {
	if c.Driver != SQLite {
		return nil
	}
	root, err := ResolvePath(c.Root)
	if err != nil {
		return err
	}
	db, err := ResolvePath(c.Database)
	if err != nil {
		return err
	}
	if inside(root, db) {
		return errors.New("keep the private SQLite file outside the portable library")
	}
	return nil
}

// ResolvePath follows existing ancestors while preserving paths yet to be created.
func ResolvePath(name string) (string, error) {
	absolute, err := filepath.Abs(name)
	if err != nil {
		return "", errors.New("cannot locate storage")
	}
	var tail string
	for {
		_, err = os.Lstat(absolute)
		if !errors.Is(err, os.ErrNotExist) || absolute == filepath.Dir(absolute) {
			break
		}
		tail = filepath.Join(filepath.Base(absolute), tail)
		absolute = filepath.Dir(absolute)
	}
	target, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", errors.New("cannot resolve storage")
	}
	return filepath.Join(target, tail), nil
}
