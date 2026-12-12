// Package cli handles Cairn's command line and terminal output.
package cli

import (
	"fmt"
	"io"
)

const usage = `Cairn — portable memory for coding agents

Usage: cairn [--help | --version]

  -h, --help     Show this help
  -v, --version  Print the build version
`

// Run executes a command and returns its process exit code.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	var err error
	switch {
	case len(args) == 0 || (len(args) == 1 && (args[0] == "-h" || args[0] == "--help")):
		_, err = fmt.Fprint(stdout, usage)
	case len(args) == 1 && (args[0] == "-v" || args[0] == "--version"):
		_, err = fmt.Fprintln(stdout, "cairn", version)
	default:
		_, _ = fmt.Fprintln(stderr, "Invalid arguments. Run cairn --help for usage.")
		return 2
	}

	if err != nil {
		return 1
	}

	return 0
}
