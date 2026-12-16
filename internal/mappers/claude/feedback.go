package claude

import (
	"errors"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// FeedbackBody keeps plain topics intact. For a feedback topic, only its body
// can be proposed as a rule. Unknown metadata could limit where it applies.
func FeedbackBody(text string) (string, error) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	meta, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return text, nil
	}
	const maxHeader = 4096
	head, body, closed := strings.Cut(meta, "\n---\n")
	if !closed || len(head) > maxHeader || strings.Contains(head, "\n...") {
		return "", errors.New("check the memory header before suggesting a rule")
	}
	var fields struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
		Kind        string `yaml:"type"`
	}
	decoder := yaml.NewDecoder(strings.NewReader(head))
	decoder.KnownFields(true)
	var extra yaml.Node
	if decoder.Decode(&fields) != nil || fields.Kind != "feedback" || !errors.Is(decoder.Decode(&extra), io.EOF) {
		return "", errors.New("choose a feedback topic with one project rule")
	}
	return strings.Trim(body, "\n"), nil
}
