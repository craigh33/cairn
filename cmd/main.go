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
	"github.com/craigh33/cairn/internal/tui"
)

// GoReleaser sets version to the release tag at build time.
var version = "dev"

func main() {
	root := cli.Command(
		version,
		os.Stdout,
		os.Stderr,
		openStore,
		func(ctx context.Context) int { return tui.Launch(ctx, version, openStore) },
	)
	os.Exit(cli.ExitCode(root.ExecuteContext(context.Background()), os.Stderr))
}

func openStore(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
	switch cfg.Driver {
	case "sqlite":
		if cfg.ReadOnly {
			return sqlite.Preview(ctx, cfg.Database)
		}
		return sqlite.Open(ctx, cfg.Database)
	case "postgres":
		if cfg.ReadOnly {
			return postgres.Preview(ctx, cfg.Database)
		}
		return postgres.Open(ctx, cfg.Database)
	default:
		return nil, errors.New("unknown driver, choose sqlite or postgres")
	}
}
