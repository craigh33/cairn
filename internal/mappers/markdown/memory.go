package markdown

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
)

const (
	beginMemory = "<!-- cairn:"
	endMemory   = "<!-- /cairn:"
)

// MemoryBlock returns the exact selected block, or nil if absent. On a digest
// mismatch the returned bytes are for review only and must not be replaced.
func MemoryBlock(original []byte, id string) ([]byte, error) {
	if !models.ValidName(id) || !utf8.Valid(original) || bytes.IndexByte(original, 0) >= 0 {
		return nil, errors.New("expected a valid memory ID and UTF-8 guidance")
	}
	text := string(original)
	start, finish := beginMemory+id+" ", endMemory+id+" -->"
	if !strings.Contains(text, start) && !strings.Contains(text, finish) {
		return nil, nil
	}
	if strings.Count(text, start) != 1 || strings.Count(text, finish) != 1 {
		return nil, errors.New("incomplete or duplicate Cairn block, review the provider file")
	}
	before, rest, _ := strings.Cut(text, start)
	digest, rest, header := strings.Cut(rest, " -->\n")
	previous, after, closed := strings.Cut(rest, "\n"+finish)
	if !header || !closed || strings.ContainsAny(digest, "\r\n<>") ||
		strings.Contains(previous, beginMemory) || strings.Contains(previous, endMemory) {
		return nil, errors.New("review malformed or nested Cairn blocks in the provider file")
	}
	block := original[len(before) : len(original)-len(after)]
	if fmt.Sprintf("%x", sha256.Sum256([]byte(previous))) != digest {
		return block, errors.New("review the Cairn block edited in the provider file")
	}
	return block, nil
}

// WithMemory inserts or refreshes a single reviewed guidance block. The digest
// covers the original note bytes, including any final newline. Unrelated text
// remains byte-for-byte intact. No marker is taken from a provider's metadata.
func WithMemory(original []byte, note models.Memory) ([]byte, error) {
	if strings.Contains(note.Content, beginMemory) || strings.Contains(note.Content, endMemory) {
		return nil, errors.New("invalid or nested Cairn memory marker")
	}
	old, err := MemoryBlock(original, note.ID)
	if err != nil {
		return nil, err
	}
	block := fmt.Sprintf("%s%s %x -->\n%s\n%s%s -->", beginMemory, note.ID,
		sha256.Sum256([]byte(note.Content)), note.Content, endMemory, note.ID)
	if len(old) != 0 {
		return bytes.Replace(original, old, []byte(block), 1), nil
	}
	text := string(original)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if text != "" && !strings.HasSuffix(text, "\n\n") {
		text += "\n"
	}
	return []byte(text + block + "\n"), nil
}
