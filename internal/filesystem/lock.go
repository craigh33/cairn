package filesystem

import (
	"context"
	"errors"
	"os"
	"time"

	"github.com/craigh33/cairn/pkg/models"
)

// ErrLocked indicates that another process already holds the reservation.
var ErrLocked = errors.New("another Cairn operation is in progress")

// TryLock takes an exclusive advisory lock. Close the returned file to release it.
func TryLock(dir, name string) (*os.File, error) {
	if !models.ValidName(name) || os.MkdirAll(dir, 0o700) != nil {
		return nil, errors.New("cannot prepare private lock directory")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("cannot open private lock directory")
	}
	defer root.Close()
	info, err := root.Lstat(name)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || !info.Mode().IsRegular()) {
		return nil, errors.New("invalid private lock file")
	}
	const private = 0o600
	lock, err := root.OpenFile(name, os.O_RDWR|os.O_CREATE, private)
	if err != nil {
		return nil, errors.New("cannot open private lock file")
	}
	if err = tryLockFile(lock); err != nil {
		_ = lock.Close()
		return nil, err
	}
	return lock, nil
}

// Lock waits for a private reservation until the caller cancels.
func Lock(ctx context.Context, dir, name string) (*os.File, error) {
	const retry = 10 * time.Millisecond
	for ctx.Err() == nil {
		lock, err := TryLock(dir, name)
		if !errors.Is(err, ErrLocked) {
			return lock, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(retry):
		}
	}
	return nil, ctx.Err()
}
