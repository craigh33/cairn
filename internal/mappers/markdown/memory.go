package markdown

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
)

// WithMemory inserts or refreshes a single reviewed guidance block. The digest
// covers the original note bytes, including any final newline. Unrelated text
// remains byte-for-byte intact. No marker is taken from a provider's metadata.
func WithMemory(original []byte, note models.Memory) ([]byte, error) {
	const begin = "<!-- cairn:"
	const end = "<!-- /cairn:"
	if !models.ValidName(note.ID) || strings.Contains(note.Content, begin) || strings.Contains(note.Content, end) {
		return nil, errors.New("invalid or nested Cairn memory marker")
	}
	text := string(original)
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, errors.New("expected existing guidance to be UTF-8 text")
	}
	start := begin + note.ID + " "
	finish := end + note.ID + " -->"
	body := note.Content
	block := fmt.Sprintf("%s%x -->\n%s\n%s", start, sha256.Sum256([]byte(body)), body, finish)
	if !strings.Contains(text, start) && !strings.Contains(text, finish) {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		if text != "" && !strings.HasSuffix(text, "\n\n") {
			text += "\n"
		}
		return []byte(text + block + "\n"), nil
	}
	if strings.Count(text, start) != 1 || strings.Count(text, finish) != 1 {
		return nil, errors.New("incomplete or duplicate Cairn block, review the provider file")
	}
	before, rest, _ := strings.Cut(text, start)
	digest, rest, header := strings.Cut(rest, " -->\n")
	previous, after, closed := strings.Cut(rest, "\n"+finish)
	if !header || !closed || fmt.Sprintf("%x", sha256.Sum256([]byte(previous))) != digest {
		return nil, errors.New("review the Cairn block edited in the provider file")
	}
	return []byte(before + block + after), nil
}
