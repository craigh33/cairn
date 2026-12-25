package filesystem_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

func TestExclusiveLibraryWrite(t *testing.T) {
	t.Parallel()
	dir, backup := t.TempDir(), t.TempDir()
	initial := compete(t, dir, backup, nil)
	compete(t, dir, backup, initial)
}

// Exercise both creation and replacement against a shared baseline.
func compete(t *testing.T, dir, backup string, before []byte) []byte {
	t.Helper()
	const name = "projects/garden/preferences.toml"
	const writers = 10
	start := make(chan struct{})
	success := make(chan string, writers)
	for i := range writers {
		data := fmt.Sprintf("version %d, writer %d", len(before), i)
		plan := filesystem.NewPlan(dir)
		if err := plan.BindRoot(); err != nil {
			t.Fatal(err)
		}
		if err := plan.Add(models.File{Path: name, Data: []byte(data)}, before); err != nil {
			t.Fatal(err)
		}
		go func() {
			defer plan.Release()
			<-start
			if plan.ApplyExclusive(backup, nil) != nil {
				success <- ""
				return
			}
			success <- data
		}()
	}
	close(start)
	var winner string
	for range writers {
		if saved := <-success; saved != "" {
			if winner != "" {
				t.Fatal("two writers succeeded")
			}
			winner = saved
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || winner == "" || string(data) != winner {
		t.Fatal("lost winning change", err)
	}
	return data
}

func TestExclusiveLockAlreadyHeld(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lock := filepath.Join(dir, ".cairn-preferences.lock")
	if err := os.Mkdir(lock, 0o700); err != nil {
		t.Fatal(err)
	}
	plan := filesystem.NewPlan(dir)
	if err := plan.BindRoot(); err != nil {
		t.Fatal(err)
	}
	defer plan.Release()
	if err := plan.Add(models.File{Path: "preferences.toml", Data: []byte("test")}, nil); err != nil {
		t.Fatal(err)
	}
	if plan.ApplyExclusive("", nil) == nil {
		t.Fatal("accepted competing write")
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatal("removed someone else's lock")
	}
	if _, err := os.Stat(filepath.Join(dir, "preferences.toml")); !os.IsNotExist(err) {
		t.Fatal("changed destination")
	}
}
