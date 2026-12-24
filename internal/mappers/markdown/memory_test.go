package markdown_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/mappers/markdown"
	"github.com/craigh33/cairn/pkg/models"
)

func TestWithMemory(t *testing.T) {
	t.Parallel()
	const original = "Local introduction.\r\n"
	first := models.Memory{Entry: models.Entry{ID: "key"}, Content: "Keep my final newline.\n"}
	second := models.Memory{Entry: models.Entry{ID: "key-two"}, Content: "Another note."}
	put := func(input []byte, note models.Memory) []byte {
		t.Helper()
		result, err := markdown.WithMemory(input, note)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	before := put(put([]byte(original), first), second)
	if !bytes.Equal(put(before, first), before) {
		t.Fatal("repeated share wasn't idempotent")
	}
	first.Content = "New note."
	after := string(put(before, first))
	if !strings.HasPrefix(after, original) || !strings.Contains(after, first.Content) ||
		strings.Contains(after, "final newline") ||
		!strings.Contains(after, second.Content) {
		t.Fatal("incorrect replacement")
	}
	for _, bad := range []string{
		string(before) + string(before),
		strings.Replace(string(before), "<!-- /cairn:key -->", "", 1),
		strings.Replace(string(before), "final newline", "native edit", 1),
		"\x00", "\xff",
	} {
		if _, err := markdown.WithMemory([]byte(bad), first); err == nil {
			t.Fatal("accepted invalid guidance")
		}
	}
	first.Content = string(before)
	if _, err := markdown.WithMemory(nil, first); err == nil {
		t.Fatal("accepted injected markers")
	}
}

func TestMemoryBlock(t *testing.T) {
	t.Parallel()
	n := models.Memory{Entry: models.Entry{ID: "item"}, Content: "One\n"}
	file, err := markdown.WithMemory([]byte("Before\r\n"), n)
	if err != nil {
		t.Fatal(err)
	}
	file = append(file, []byte("After\r\n")...)
	block, err := markdown.MemoryBlock(file, n.ID)
	if err != nil || !bytes.Contains(block, []byte("One\n\n")) || bytes.Contains(block, []byte("\r")) {
		t.Fatal("included unrelated bytes", err)
	}
	if missing, e := markdown.MemoryBlock(file, "other"); e != nil || missing != nil {
		t.Fatal("wrong block selected", e)
	}
	edited := bytes.Replace(file, []byte("One"), []byte("Two"), 1)
	if changed, e := markdown.MemoryBlock(edited, n.ID); e == nil || !bytes.Contains(changed, []byte("Two")) {
		t.Fatal("missing edited comparison")
	}
}
