package cli_test

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/brand"
	"github.com/craigh33/cairn/internal/cli"
)

func TestRedirectedHelpStaysPlain(t *testing.T) {
	t.Parallel()
	var baseline bytes.Buffer
	if cli.Run(nil, "test", &baseline, io.Discard) != 0 {
		t.Fatal("help failed")
	}
	for _, arg := range []string{"help", "--help", "-h"} {
		var output bytes.Buffer
		cmd := cli.Command("test", &output, io.Discard, nil, nil)
		cmd.SetArgs([]string{arg})
		if err := cmd.ExecuteContext(t.Context()); err != nil {
			t.Fatal(err)
		}
		if output.String() != baseline.String() || strings.Contains(output.String(), brand.Stones) {
			t.Fatal("unexpected decoration", arg)
		}
	}
}
