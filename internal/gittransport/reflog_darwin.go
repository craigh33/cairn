package gittransport

import (
	"fmt"
	"os"
	"syscall"
)

func reflogBirth(file *os.File) string {
	var stat syscall.Stat_t
	if syscall.Fstat(int(file.Fd()), &stat) != nil || stat.Birthtimespec.Nsec == 0 {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x", stat.Dev, stat.Ino, stat.Birthtimespec.Sec, stat.Birthtimespec.Nsec)
}
