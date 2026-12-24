// Package gittransport confines Git transfers and local checkout inspections.
package gittransport

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	// MaxOutput limits one Git command's output, including a restored blob.
	MaxOutput = 8 << 20
	// MaxTransfer limits the size of the fetched object store.
	MaxTransfer = 128 << 20
)

type output struct{ data []byte }

func (o *output) Write(p []byte) (int, error) {
	if len(o.data)+len(p) > MaxOutput {
		return 0, errors.New("source Git output exceeds limit")
	}
	o.data = append(o.data, p...)
	return len(p), nil
}

// Run executes the Git plumbing for a single allowed transport inside an isolated directory.
func Run(ctx context.Context, dir, protocol string, input []byte, args ...string) ([]byte, error) {
	if len(args) == 0 || (protocol != "https" && protocol != "ssh" && protocol != "file") {
		return nil, errors.New("unsupported Git command or transport")
	}
	return run(ctx, dir, protocol, input, args...)
}

func run(ctx context.Context, dir, protocol string, input []byte, args ...string) ([]byte, error) {
	options := []string{"--no-pager", "--no-replace-objects", "-c", "core.hooksPath=" + os.DevNull,
		"-c", "http.followRedirects=false", "-c", "fetch.fsckObjects=true", "-c", "fetch.unpackLimit=1",
		"-c", "transfer.bundleURI=false", "-c", "credential.interactive=false"}
	//nolint:gosec // Fixed executable and arguments, validated ref and transport, no shell.
	cmd := exec.CommandContext(ctx, "git", append(options, args...)...)
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(input)
	cmd.Env = slices.DeleteFunc(
		os.Environ(),
		func(v string) bool { return strings.HasPrefix(strings.ToUpper(v), "GIT_") },
	)
	cmd.Env = append(
		cmd.Env,
		"GIT_LITERAL_PATHSPECS=1",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_LFS_SKIP_SMUDGE=1",
		"GIT_ALLOW_PROTOCOL="+protocol,
		"GIT_SSH_COMMAND=ssh -oBatchMode=yes -oStrictHostKeyChecking=yes",
	)
	if protocol == "file" || protocol == "" {
		cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
	}
	if protocol == "" {
		cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_OPTIONAL_LOCKS=0", "GIT_GRAFT_FILE="+os.DevNull)
	}
	var out output
	cmd.Stdout = &out
	cmd.WaitDelay = time.Second
	if args[0] == "fetch" {
		return nil, transfer(cmd, dir)
	}
	err := cmd.Run()
	return out.data, err
}

// Bound the private pack directory while the fetch is running as well as at completion.
func transfer(cmd *exec.Cmd, dir string) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	const interval = 50 * time.Millisecond
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			if err != nil {
				return err
			}
			return checkSize(dir)
		case <-ticker.C:
			if err := checkSize(dir); err != nil {
				_ = cmd.Process.Kill()
				return errors.Join(err, <-done)
			}
		}
	}
}

func checkSize(dir string) error {
	var size int64
	return filepath.WalkDir(filepath.Join(dir, "objects"), func(_ string, d fs.DirEntry, err error) error {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		info, err := d.Info()
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		size += info.Size()
		if size > MaxTransfer {
			return errors.New("source Git transfer too large")
		}
		return nil
	})
}
