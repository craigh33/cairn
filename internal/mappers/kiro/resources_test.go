package kiro_test

import (
	"testing"

	mapper "github.com/craigh33/cairn/internal/mappers/kiro"
	native "github.com/craigh33/cairn/internal/models/kiro"
)

func TestResourcePatterns(t *testing.T) {
	t.Parallel()
	agent := native.Agent{
		Resources: []string{
			"skill://.kiro/skills/*/SKILL.md",
			"file://.kiro/steering/**/*.md",
			"skill://~/.kiro/skills/review/SKILL.md",
			"file://[",
			"file://**/extra.md",
		},
	}
	for _, tc := range []struct {
		uri  string
		want bool
	}{
		{"skill://.kiro/skills/test/SKILL.md", true},
		{"file://.kiro/steering/style.md", true},
		{"file://.kiro/steering/api/go.md", true},
		{"file://.kiro/steering/.txt", false},
		{"skill://~/.kiro/skills/review/SKILL.md", true},
		{"skill://~/.kiro/skills/test/SKILL.md", false},
		{"skill://.agents/skills/test/SKILL.md", false},
		{"file://.kiro/skills/test/SKILL.md", false},
		{"file://~/.kiro/steering/extra.md", false},
	} {
		if mapper.Declares(agent, tc.uri) != tc.want {
			t.Error(tc.uri)
		}
	}
}
