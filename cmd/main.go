// Command cairn manages portable context for coding agents.
package main

import (
	"os"

	"github.com/craigh33/cairn/internal/cli"
)

// GoReleaser sets version to the release tag at build time.
var version = "dev"

func main() {
	os.Exit(cli.Run(os.Args[1:], version, os.Stdout, os.Stderr))
}
