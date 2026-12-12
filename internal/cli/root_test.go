package cli_test

import (
	"bytes"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestVersionReportsReleaseTag(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.Run([]string{"--version"}, "v0.1.0", &stdout, &stderr)

	if code != 0 || stdout.String() != "cairn v0.1.0\n" || stderr.Len() != 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}

func TestUnsupportedCommandFailsWithoutWritingToStdout(t *testing.T) {
	var stdout, stderr bytes.Buffer

	code := cli.Run([]string{"unknown"}, "dev", &stdout, &stderr)

	if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
}
