package cli

import (
	"crypto/sha256"
	"debug/buildinfo"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/google/uuid"
	"github.com/spf13/cobra"
)

const binaryName = "cairn"

func installCommand(out, diagnostics io.Writer) *cobra.Command {
	var directory string
	var replace bool
	cmd := &cobra.Command{
		Use:     "install",
		Short:   "Copy a manual download to your user bin directory",
		Example: "  ./cairn install  # Manual downloads only. Homebrew users run cairn directly.",
		Args:    cobra.NoArgs,
		RunE: func(_ *cobra.Command, _ []string) error {
			path, err := installBinary(directory, replace)
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			if _, err = fmt.Fprintln(out, "Installed", path); err != nil {
				return exitError(1)
			}
			found, _ := exec.LookPath(binaryName)
			if found != path {
				_, err = fmt.Fprintln(out, "Run the full path above, or add its directory to PATH.")
			} else {
				_, err = fmt.Fprintln(out, "Run cairn to get started.")
			}
			if err != nil {
				return exitError(1)
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&directory, "dir", "", "installation directory (defaults to your user bin directory)")
	cmd.Flags().BoolVar(&replace, "replace", false, "replace an existing manual installation")
	return cmd
}

func installLocation(directory string) (string, string, error) {
	const windows = runtime.GOOS == "windows"
	name := binaryName
	if windows {
		name += ".exe"
	}
	if directory == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", "", errors.New("choose an installation directory with --dir")
		}
		directory = filepath.Join(home, ".local", "bin")
		if windows {
			base := os.Getenv("LOCALAPPDATA")
			if !filepath.IsAbs(base) {
				base = filepath.Join(home, "AppData", "Local")
			}
			directory = filepath.Join(base, "Programs", "Cairn")
		}
	}
	dir, err := filepath.Abs(directory)
	return dir, name, err
}

func installBinary(directory string, replace bool) (string, error) {
	dir, name, err := installLocation(directory)
	if err != nil {
		return "", err
	}
	source, err := os.Executable()
	if err != nil {
		return "", errors.New("cannot locate running executable")
	}
	if err = checkManualInstall(source, dir, name); err != nil {
		return "", err
	}
	file, err := os.Open(source)
	if err != nil {
		return "", err
	}
	defer file.Close()
	const private = 0o700
	if err = os.MkdirAll(dir, private); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	path := filepath.Join(dir, name)
	info, err := root.Lstat(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if info != nil {
		same, checkErr := checkInstalled(root, name, info, file, replace)
		if checkErr != nil || same {
			return path, checkErr
		}
	}
	tmp := ".cairn-" + uuid.NewString()
	dst, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, private)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Remove(tmp) }()
	_, writeErr := io.Copy(dst, file)
	if err = errors.Join(writeErr, dst.Sync(), dst.Close()); err != nil {
		return "", err
	}
	if info == nil {
		return path, root.Link(tmp, name)
	}
	current, err := root.Lstat(name)
	if err != nil || !os.SameFile(info, current) {
		return "", errors.New("installation changed, retry")
	}
	return path, root.Rename(tmp, name)
}

func checkInstalled(root *os.Root, name string, info os.FileInfo, src *os.File, replace bool) (bool, error) {
	if !info.Mode().IsRegular() {
		return false, errors.New("refusing to replace a link or non-regular file")
	}
	existing, err := root.Open(name)
	if err != nil {
		return false, err
	}
	defer existing.Close()
	srcInfo, err := src.Stat()
	if err != nil {
		return false, err
	}
	if os.SameFile(srcInfo, info) {
		return true, nil
	}
	if info.Size() == srcInfo.Size() {
		a, b := sha256.New(), sha256.New()
		if _, err = io.Copy(a, io.NewSectionReader(src, 0, srcInfo.Size())); err != nil {
			return false, err
		}
		if _, err = io.Copy(b, existing); err != nil {
			return false, err
		}
		if string(a.Sum(nil)) == string(b.Sum(nil)) {
			return true, nil
		}
	}
	if !replace {
		return false, errors.New("destination exists, use --replace to upgrade Cairn or choose --dir")
	}
	build, err := buildinfo.Read(existing)
	if err != nil || build.Path != "github.com/craigh33/cairn/cmd" {
		return false, errors.New("refusing to replace an unrecognised executable")
	}
	return false, nil
}
