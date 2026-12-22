package filesystem_test

import (
	"context"
	"errors"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
)

func TestLock(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	const name = "guard.lock"
	first, err := filesystem.Lock(t.Context(), dir, name)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	if _, err = filesystem.TryLock(dir, name); !errors.Is(err, filesystem.ErrLocked) {
		t.Fatal("two writers acquired the same reservation", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = filesystem.Lock(ctx, dir, name); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled reservation", err)
	}
	if err = first.Close(); err != nil {
		t.Fatal(err)
	}
	second, err := filesystem.TryLock(dir, name)
	if err != nil {
		t.Fatal(err)
	}
	if err = second.Close(); err != nil {
		t.Fatal(err)
	}
}
