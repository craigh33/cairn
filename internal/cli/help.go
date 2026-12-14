package cli

import (
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/craigh33/cairn/internal/brand"
)

func rootHelp(out io.Writer) string {
	file, ok := out.(*os.File)
	if !ok || os.Getenv("TERM") == "dumb" {
		return usage
	}
	width, height, err := term.GetSize(int(file.Fd()))
	const minWidth, minHeight = 58, 18
	if err != nil || width < minWidth || height < minHeight {
		return usage
	}
	heading, commands, _ := strings.Cut(usage, "\n")
	lines := strings.Split(brand.Stones, "\n")
	lines[len(lines)/2] += "     " + heading
	return strings.Join(lines, "\n") + "\n" + commands
}
