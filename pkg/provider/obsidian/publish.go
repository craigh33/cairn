package obsidian

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

// Publication renders one inactive memory. Existing vault imports keep the
// original property block byte for byte. Other origins export only the body.
func Publication(note models.Memory, original []byte) (models.File, error) {
	if _, err := service.Fingerprint(note); err != nil {
		return models.File{}, err
	}
	if note.Scope.Directory != "" || !allowedOrigin(note) {
		return models.File{}, errors.New("cannot preserve the scope, origin or target restrictions of this memory")
	}
	body, ok := Body(note.Content)
	if !ok || strings.TrimSpace(body) == "" {
		return models.File{}, errors.New("review the Markdown body and properties")
	}
	name := filename(body, note)
	if note.Source.Tool == Tool {
		name = note.Extensions["native.path"]
		var err error
		body, err = restoreLayout(string(original), note.Content, body)
		if err != nil {
			return models.File{}, err
		}
	}
	file := models.File{Path: name, Data: []byte(body)}
	if !models.ValidPath(name) || !strings.EqualFold(path.Ext(name), ".md") ||
		strings.IndexFunc(name, unicode.IsControl) >= 0 ||
		len(body) > maxNote || !utf8.ValidString(body) ||
		strings.IndexFunc(body, unsafeControl) >= 0 ||
		service.Sensitive(file) ||
		privateText(body) {
		return models.File{}, errors.New(
			"review the note for private paths, credentials, prompts, configuration or unsupported content",
		)
	}
	return file, nil
}

func allowedOrigin(note models.Memory) bool {
	if note.Source.Tool == Tool {
		return note.Source.Format == markdownFormat && slices.Equal(note.Targets, []string{Tool})
	}
	return len(note.Targets) == 0 &&
		(note.Source.Format == markdownFormat || note.Source.Tool == "claude" && note.Source.Format == "auto-memory")
}

func privateText(body string) bool {
	pattern := regexp.MustCompile(
		`(?im)(?:file://|(?:^|[\s("'=])(?:~/|/(?:tmp|private|var|root|mnt|Volumes|opt|workspace|etc)/|[a-z]:[\\/])|sk-(?:ant-|proj-)?[a-z0-9_-]{16,}|AKIA[A-Z0-9]{16}|bearer\s+\S+|^\s*["']?(?:user|assistant|system|prompt|raw_prompt|messages|mcpServers|hooks|(?:\w+_)?api[_-]?key|token|secret|password)["']?\s*[:=]|\{\s*"role"\s*:)`,
	)
	return pattern.MatchString(body)
}

func filename(body string, note models.Memory) string {
	const maxTitle = 56
	const suffix = 10
	first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	words := strings.FieldsFunc(first, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	title := []rune(strings.Join(words, " "))
	if len(title) == 0 {
		title = []rune("Memory")
	}
	key := models.StableID(Tool, note.Scope, note.ID)
	return fmt.Sprintf("%s - %s.md", strings.TrimSpace(string(title[:min(len(title), maxTitle)])), key[:suffix])
}

func restoreLayout(original, edited, body string) (string, error) {
	oldBody, ok := Body(original)
	if !ok || original == "" {
		return "", errors.New("original vault note unavailable")
	}
	header := strings.TrimSuffix(original, oldBody)
	editedHeader := strings.TrimSuffix(edited, body)
	normalize := func(s string) string { return strings.ReplaceAll(s, "\r\n", "\n") }
	if editedHeader != "" && normalize(editedHeader) != normalize(header) {
		return "", errors.New("properties changed, edit them in Obsidian and review both copies")
	}
	if oldBody == body {
		return header + body, nil
	}
	if strings.Contains(original, "\r\n") {
		if strings.Contains(strings.ReplaceAll(original, "\r\n", ""), "\n") {
			return "", errors.New("review mixed line endings in Obsidian")
		}
		body = strings.ReplaceAll(normalize(body), "\n", "\r\n")
	} else {
		body = normalize(body)
	}
	if strings.HasSuffix(oldBody, "\n") && !strings.HasSuffix(body, "\n") {
		if strings.HasSuffix(oldBody, "\r\n") {
			body += "\r"
		}
		body += "\n"
	}
	return header + body, nil
}
