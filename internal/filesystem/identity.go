package filesystem

import (
	"errors"
	"os"
)

// DirectoryID returns a machine-local directory identity for approval digests
// across separate commands. Never store this value in a portable library.
func DirectoryID(path string) (string, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return "", errors.New("cannot open directory for review")
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return "", errors.New("cannot open directory for review")
	}
	defer dir.Close()
	return directoryID(dir)
}

// FileID identifies an existing regular file across opens on the same machine.
func FileID(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", errors.New("cannot verify the private file")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("invalid private file")
	}
	return directoryID(file)
}
