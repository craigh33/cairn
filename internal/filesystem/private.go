package filesystem

import (
	"errors"
	"os"
	"runtime"

	"github.com/craigh33/cairn/pkg/models"
)

// ReplacePrivate persists a single private record under a caller-owned lock.
// Superseded data must not be copied into the backup tree.
func ReplacePrivate(dir, name string, data, old []byte) error {
	if !models.ValidName(name) {
		return errors.New("invalid private file name")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return errors.New("cannot open private directory")
	}
	defer root.Close()
	prior := change{file: models.File{Path: name, Data: data}, previous: old, exists: old != nil}
	if err = replace(root, prior.file, &prior, false); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	parent, err := root.Open(".")
	if err != nil {
		return errors.New("cannot open parent directory")
	}
	defer parent.Close()
	if parent.Sync() != nil {
		return errors.New("cannot persist private directory changes")
	}
	return nil
}
