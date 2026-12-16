//go:build !windows && !plan9

package filesystem

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

func directoryID(dir *os.File) (string, error) {
	info, err := dir.Stat()
	if err != nil {
		return "", errors.New("cannot identify directory")
	}
	data, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", errors.New("cannot identify directory")
	}
	return fmt.Sprintf("%x-%x", data.Dev, data.Ino), nil
}
