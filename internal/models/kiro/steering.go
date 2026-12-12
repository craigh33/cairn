// Package kiro contains the Kiro steering wire format.
package kiro

// Steering describes Kiro inclusion modes.
type Steering struct {
	Inclusion   string `yaml:"inclusion"`
	Pattern     any    `yaml:"fileMatchPattern"`
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}
