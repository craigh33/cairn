//go:build !windows

package filesystem

import (
	"errors"
	"os"
	"syscall"
)

func tryLockFile(file *os.File) error {
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLocked
	} else if err != nil {
		return errors.New("cannot reserve private file")
	}
	return nil
}
