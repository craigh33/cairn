// Package cursor describes native Cursor metadata.
package cursor

// Rule preserves YAML scalar types so ambiguous selectors can be rejected.
type Rule struct {
	Always      any `yaml:"alwaysApply"`
	Globs       any `yaml:"globs"`
	Description any `yaml:"description"`
}

// Skill carries the native invocation flag.
type Skill struct {
	Manual any `yaml:"disable-model-invocation"`
}
