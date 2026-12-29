package filesystem

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/text/unicode/norm"
)

// PortablePathKey compares destinations across checkouts without changing their stored spelling.
func PortablePathKey(name string) string {
	return strings.ToLower(norm.NFC.String(name))
}

// DirectoryID returns a machine-local directory identity for approval digests
// across separate commands. Never store this value in a portable library.
func DirectoryID(path string) (string, error) {
	_, id, err := DirectoryInfo(path)
	return id, err
}

// DirectoryInfo obtains the SameFile guard and approval ID from one open directory.
func DirectoryInfo(path string) (os.FileInfo, string, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, "", errors.New("cannot open directory for review")
	}
	defer root.Close()
	dir, err := root.Open(".")
	if err != nil {
		return nil, "", errors.New("cannot open directory for review")
	}
	defer dir.Close()
	info, err := dir.Stat()
	if err != nil {
		return nil, "", errors.New("cannot identify directory")
	}
	id, err := directoryID(dir)
	return info, id, err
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
