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
