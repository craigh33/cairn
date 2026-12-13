// Package sqlite opens private, local SQLite databases.
package sqlite

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // Register the pure Go SQLite driver.

	"github.com/craigh33/cairn/internal/database"
	"github.com/craigh33/cairn/internal/repository"
)

// Open opens a file with private creation permissions and a bounded lock wait.
func Open(ctx context.Context, path string) (*repository.Notes, error) {
	abs, err := filepath.Abs(path)
	if err != nil || os.MkdirAll(filepath.Dir(abs), 0o700) != nil {
		return nil, errors.New("cannot prepare database directory")
	}
	file, err := os.OpenFile(abs, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, errors.New("cannot open SQLite file")
	}
	if err := file.Close(); err != nil {
		return nil, errors.New("cannot close SQLite file")
	}
	// Keep the drive letter in the URI path. Otherwise file://C:/... treats C: as a host.
	localPath := filepath.ToSlash(abs)
	if !strings.HasPrefix(localPath, "/") {
		localPath = "/" + localPath
	}
	uri := url.URL{Scheme: "file", Path: localPath, RawQuery: "_pragma=busy_timeout(5000)"}
	db, err := database.Open(ctx, "sqlite", uri.String())
	if err != nil {
		return nil, err
	}
	return &repository.Notes{DB: db}, nil
}
