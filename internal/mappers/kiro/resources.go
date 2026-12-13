package kiro

import (
	"path"
	"slices"
	"strings"

	native "github.com/craigh33/cairn/internal/models/kiro"
	"github.com/craigh33/cairn/pkg/models"
)

// Resource identifies the original resource URI without opening its target.
func Resource(item models.Artifact) string {
	name := item.Extensions["native.path"]
	scheme := "file://"
	if item.Kind == models.Bundle {
		scheme = "skill://"
		name = path.Join(name, "SKILL.md")
	}
	if item.Scope.Project == "" {
		name = "~/" + name
	}
	return scheme + name
}

// Declares matches local resource globs with ** as zero or more directories.
func Declares(agent native.Agent, uri string) bool {
	scheme, name, ok := strings.Cut(uri, "://")
	if !ok {
		return false
	}
	for _, resource := range agent.Resources {
		pattern, valid := strings.CutPrefix(resource, scheme+"://")
		if !valid || strings.HasPrefix(pattern, "~/") != strings.HasPrefix(name, "~/") {
			continue
		}
		if glob(strings.TrimPrefix(pattern, "./"), name) {
			return true
		}
	}
	return false
}

func glob(pattern, name string) bool {
	parts := strings.Split(name, "/")
	matches := make([]bool, len(parts)+1)
	matches[0] = true
	for part := range strings.SplitSeq(pattern, "/") {
		if part == "**" {
			for i := range parts {
				matches[i+1] = matches[i+1] || matches[i]
			}
			continue
		}
		for i := range slices.Backward(parts) {
			ok, err := path.Match(part, parts[i])
			matches[i+1] = err == nil && ok && matches[i]
		}
		matches[0] = false
	}
	return matches[len(parts)]
}
