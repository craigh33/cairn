package cli_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
)

func runHelp(t *testing.T) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cli.Run([]string{"--help"}, "dev", &stdout, &stderr); code != 0 || stderr.Len() != 0 {
		t.Fatalf("exit %d, stderr %q", code, stderr.String())
	}
	return stdout.String()
}

func TestRunHelp(t *testing.T) {
	t.Parallel()
	help := runHelp(t)
	for _, line := range []string{
		"cairn module correct KEY --text TEXT [--approve CODE]",
		"cairn module copy|keep|accept|exclude|include KEY [--approve CODE]",
		"cairn team accept KEY --from FOLDER [--to PROVIDER] [--approve CODE]",
		"cairn team keep KEY --from FOLDER [--approve CODE]",
		"In filters, --project garden excludes garden. Use --only-project garden to include only garden.",
		"For memory add, search, show, update, delete, backup, restore, pull and push,",
		"put --json, --driver and --database before the text, ID or path.",
		"For import, diff and apply, put --json before any IDs.",
	} {
		if !strings.Contains(help, line+"\n") {
			t.Errorf("missing %q", line)
		}
	}
}

func TestRunHelpFilters(t *testing.T) {
	t.Parallel()
	help := runHelp(t)
	root := cli.Command("dev", &bytes.Buffer{}, &bytes.Buffer{}, nil, nil)
	filters, _, err := root.Find([]string{"filters"})
	if err != nil {
		t.Fatal(err)
	}
	if err = filters.ParseFlags([]string{"codex", "--json"}); err != nil || !filters.Flags().Changed("json") ||
		filters.Flags().NArg() != 1 || filters.Flags().Arg(0) != "codex" {
		t.Fatal("expected filters to accept --json after the provider", err)
	}
	for _, line := range []string{
		"cairn filters PROVIDER [--json]",
		"cairn filters PROVIDER (--project NAME | --source NAME | --entry ID | --clear) [--apply]",
		"cairn filters PROVIDER (--only-project NAME | --only-source NAME | --only-entry ID) [--apply]",
		"cairn filters PROVIDER (--skill BINDING/MODULE/ID | --only-skill BINDING/MODULE/ID | --clear-skills) [--apply]",
		"cairn filters PROVIDER (--pause | --resume) [--apply]",
	} {
		if !strings.Contains(help, line+"\n") {
			t.Errorf("missing %q", line)
		}
		for word := range strings.FieldsSeq(line) {
			name, flag := strings.CutPrefix(strings.Trim(word, "()[]"), "--")
			if flag && filters.Flags().Lookup(name) == nil {
				t.Errorf("unregistered filter --%s", name)
			}
		}
	}
}

func TestRunHelpSkills(t *testing.T) {
	t.Parallel()
	help := runHelp(t)
	root := cli.Command("dev", &bytes.Buffer{}, &bytes.Buffer{}, nil, nil)
	for _, action := range []string{"status", "enable", "disable", "remove", "recall", "remember", "refresh"} {
		cmd, _, findErr := root.Find([]string{"skill", action})
		if findErr != nil {
			t.Fatal(findErr)
		}
		usage := []string{"cairn skill", cmd.Use}
		for _, option := range []string{"write", "apply", "project NAME"} {
			name, _, _ := strings.Cut(option, " ")
			if cmd.Flags().Lookup(name) != nil {
				usage = append(usage, "[--"+option+"]")
			}
		}
		line := strings.Join(usage, " ")
		if !strings.Contains(help, line+"\n") {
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
