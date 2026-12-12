// Command cairn manages portable context for coding agents.
package main

import (
	"context"
	"errors"
	"os"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/internal/repository/postgres"
	"github.com/craigh33/cairn/internal/repository/sqlite"
)

// GoReleaser sets version to the release tag at build time.
var version = "dev"

func main() {
	os.Exit(cli.Execute(context.Background(), os.Args[1:], version, os.Stdout, os.Stderr, openStore))
}

func openStore(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
	switch cfg.Driver {
	case "sqlite":
		return sqlite.Open(ctx, cfg.Database)
	case "postgres":
		return postgres.Open(ctx, cfg.Database)
	default:
		return nil, errors.New("unknown driver, choose sqlite or postgres")
	}
}
