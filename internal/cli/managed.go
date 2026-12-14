package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Check every executable on PATH because a manual copy can shadow a linked keg.
// Resolve links without invoking brew or executing any discovered program.
func checkManualInstall(source, directory, name string) error {
	paths := []string{source, filepath.Join(directory, name)}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if filepath.IsAbs(dir) {
			paths = append(paths, filepath.Join(dir, name))
		}
	}
	if prefix := os.Getenv("HOMEBREW_PREFIX"); filepath.IsAbs(prefix) {
		paths = append(paths, filepath.Join(prefix, "bin", name))
	}
	for _, candidate := range paths {
		resolved, err := filepath.EvalSymlinks(candidate)
		if err != nil {
			continue
		}
		if err = checkManager(filepath.Dir(resolved)); err != nil {
			return err
		}
	}
	// Also reject a destination in an existing keg with an empty bin directory.
	if resolved, err := filepath.EvalSymlinks(directory); err == nil {
		directory = resolved
	}
	return checkKeg(directory)
}

func checkManager(dir string) error {
	if strings.HasPrefix(dir, "/nix/store/") || strings.HasPrefix(dir, "/snap/cairn/") || dir == "/usr/bin" {
		return errors.New("managed installation detected. Use your package manager to update Cairn")
	}
	return checkKeg(dir)
}

// Both tap formulae install into <cellar>/<formula>/<version>/bin.
func checkKeg(dir string) error {
	formulaDir := filepath.Dir(filepath.Dir(dir))
	cellar := filepath.Dir(formulaDir)
	formula := filepath.Base(formulaDir)
	if filepath.Base(dir) == "bin" && (formula == binaryName || formula == "cairn-rc") &&
		(filepath.Base(cellar) == "Cellar" || cellar == os.Getenv("HOMEBREW_CELLAR")) {
		return fmt.Errorf(
			"managed by Homebrew. Run cairn to open it or brew upgrade craigh33/cairn/%s to update it",
			formula,
		)
	}
	return nil
}
