// Package claude contains Claude-specific metadata.
package claude

// Policy retains independent invocation settings.
type Policy struct {
	DisableModel  bool  `yaml:"disable-model-invocation"`
	UserInvocable *bool `yaml:"user-invocable"`
}
