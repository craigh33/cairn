package claude

import (
	"regexp"
	"strings"

	"github.com/craigh33/cairn/internal/mappers/markdown"
	native "github.com/craigh33/cairn/internal/models/claude"
	"github.com/craigh33/cairn/pkg/models"
)

// ParseIndex recognises local Markdown links without following references.
func ParseIndex(data []byte) native.Index {
	re := regexp.MustCompile(`\[[^\]]*\]\((?:\./)?([^/()]+\.md)\)`)
	idx := native.Index{Links: map[string]bool{}}
	for _, match := range re.FindAllStringSubmatch(string(data), -1) {
		idx.Links[match[1]] = true
	}
	idx.Prose = strings.Trim(re.ReplaceAllString(string(data), ""), " \t\n\r-*") != ""
	return idx
}

// Topic keeps an individual project note inactive.
func Topic(name string, scope models.Scope, data []byte, linked bool) models.Artifact {
	item := markdown.Document("claude", "memory/"+name, scope, models.Note, data)
	item.Source.Format = "auto-memory"
	if linked {
		item.Extensions["claude.index"] = "linked"
	} else {
		item.Warnings = append(item.Warnings, "Topic has no index link.")
	}
	return item
}
