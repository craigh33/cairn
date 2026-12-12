// Command discovery reads a project through Cairn's public Go packages.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/provider/claude"
)

func main() {
	if len(os.Args) != 2 {
		_, _ = fmt.Fprintln(os.Stderr, "usage: discovery PROJECT_DIRECTORY")
		os.Exit(2)
	}
	items, err := claude.New(os.Args[1]).Instructions(context.Background(), models.Scope{Project: "demo"})
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := json.NewEncoder(os.Stdout).Encode(items); err != nil {
		os.Exit(1)
	}
}
