package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func TestRunHelp(t *testing.T) {
	t.Parallel()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"--help"}, "dev", &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	for _, line := range []string{
		"cairn module correct KEY --text TEXT [--approve CODE]",
		"cairn module copy|keep|accept|exclude|include KEY [--approve CODE]",
		"cairn team accept KEY --from FOLDER [--to PROVIDER] [--approve CODE]",
		"cairn team keep KEY --from FOLDER [--approve CODE]",
	} {
		if !strings.Contains(stdout.String(), line+"\n") {
			t.Errorf("missing %q", line)
		}
	}
}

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
