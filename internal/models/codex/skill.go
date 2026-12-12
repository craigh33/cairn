// Package codex contains Codex-specific metadata.
package codex

// Options records invocation and dependency metadata.
type Options struct {
	Policy struct {
		Implicit *bool `yaml:"allow_implicit_invocation"`
	} `yaml:"policy"`
	Dependencies map[string]any `yaml:"dependencies"`
}
