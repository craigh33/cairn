package gittransport

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

// Checkout identifies one checkout, including the linked worktree's private and common Git directories.
func Checkout(ctx context.Context, dir string) (Evidence, error) {
	var id Evidence
	if !filepath.IsAbs(dir) || ctx.Err() != nil {
		return id, errors.New("cannot verify the checkout")
	}
	marker := filepath.Join(dir, ".git")
	info, err := os.Lstat(marker)
	if err != nil || !info.IsDir() && !info.Mode().IsRegular() {
		return id, errors.New("missing checkout")
	}
	if info.IsDir() {
		if _, err = os.Lstat(filepath.Join(marker, "commondir")); os.IsNotExist(err) {
			id.Checkout, err = filesystem.DirectoryID(dir)
			if err == nil {
				id.GitDir, err = filesystem.DirectoryID(marker)
				id.Common = id.GitDir
			}
			return id, err
		}
	}
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return localRepo(dir).identity(probe)
}

// ProjectRemotes holds only the reviewed repository fingerprints, never URLs or credentials.
type ProjectRemotes struct {
	Remotes []string
	Ignored bool
}

// Remotes inspects only the local repository configuration without resolving aliases or contacting a host.
func Remotes(ctx context.Context, dir string) (ProjectRemotes, error) {
	var result ProjectRemotes
	if !filepath.IsAbs(dir) {
		return result, errors.New("choose a Git checkout")
	}
	probe, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	raw, err := localRepo(
		dir,
	).git(probe, "config", "--local", "--no-includes", "--null", "--get-regexp", `^remote\..*\.url$`)
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok && exit.ExitCode() == 1 {
			return result, nil
		}
		return result, errors.New("cannot inspect local Git remotes")
	}
	for row := range strings.SplitSeq(strings.TrimSuffix(raw, "\x00"), "\x00") {
		_, address, ok := strings.Cut(row, "\n")
		fingerprint := remoteFingerprint(address)
		if !ok || fingerprint == "" {
			result.Ignored = true
			continue
		}
		result.Remotes = append(result.Remotes, fingerprint)
	}
	slices.Sort(result.Remotes)
	result.Remotes = slices.Compact(result.Remotes)
	return result, ctx.Err()
}

func remoteFingerprint(address string) string {
	address = strings.TrimSuffix(address, "/")
	if !models.ValidRepository(address) || !strings.Contains(address, ":") {
		return ""
	}
	if scp, ok := strings.CutPrefix(address, "git@"); ok {
		address = "ssh://git@" + strings.Replace(scp, ":", "/", 1)
	}
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	defaultPort, ok := map[string]string{"https": "443", "ssh": "22"}[u.Scheme]
	if !ok {
		return ""
	}
	if port != "" && port != defaultPort {
		host += ":" + port
	}
	path := strings.TrimSuffix(strings.TrimPrefix(u.Path, "/"), ".git")
	if !strings.Contains(path, "/") {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256([]byte(host+"/"+path)))
}
