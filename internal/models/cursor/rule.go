// Package cursor describes native Cursor metadata.
package cursor

// Rule records the documented MDC activation fields.
type Rule struct {
	Always      *bool  `yaml:"alwaysApply"`
	Globs       any    `yaml:"globs"`
	Description string `yaml:"description"`
}

// Skill carries the native invocation flag.
type Skill struct {
	Manual bool `yaml:"disable-model-invocation"`
}
