//go:build !darwin && !linux && !windows

package gittransport

import "os"

func reflogBirth(_ *os.File) string { return "" }
