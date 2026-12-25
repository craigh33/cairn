package gittransport

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func reflogBirth(file *os.File) string {
	var stat unix.Statx_t
	if unix.Statx(int(file.Fd()), "", unix.AT_EMPTY_PATH, unix.STATX_BTIME|unix.STATX_INO, &stat) != nil ||
		stat.Mask&unix.STATX_BTIME == 0 || stat.Btime.Nsec == 0 {
		return ""
	}
	return fmt.Sprintf("%x-%x-%x-%x-%x", stat.Dev_major, stat.Dev_minor, stat.Ino, stat.Btime.Sec, stat.Btime.Nsec)
}
