package gittransport

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

func reflogBirth(file *os.File) string {
	var info syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info) != nil ||
		info.CreationTime.Nanoseconds()%int64(time.Second) == 0 {
		return ""
	}
	return fmt.Sprintf(
		"%x-%x-%x-%x",
		info.VolumeSerialNumber,
		info.FileIndexHigh,
		info.FileIndexLow,
		info.CreationTime.Nanoseconds(),
	)
}
