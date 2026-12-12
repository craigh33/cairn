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
}

// Load resolves environment overrides and local defaults.
func Load() (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, errors.New("cannot resolve home directory")
	}
	cfg := Config{
		Driver:   os.Getenv("CAIRN_DRIVER"),
		Database: os.Getenv("CAIRN_DATABASE"),
		Root:     os.Getenv("CAIRN_ROOT"),
	}
	if cfg.Driver == "" {
		cfg.Driver = "sqlite"
	}
	if cfg.Root == "" {
		cfg.Root = filepath.Join(home, ".dotfiles", "cairn")
	}
	if cfg.Database == "" && cfg.Driver == "sqlite" {
		cfg.Database = filepath.Join(home, ".local", "state", "cairn", "cairn.sqlite")
	}
	return cfg, nil
}
