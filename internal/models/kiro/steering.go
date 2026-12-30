// Package kiro contains the Kiro steering wire format.
package kiro

import "go.yaml.in/yaml/v3"

// Steering describes Kiro inclusion modes.
type Steering struct {
	// Preserve omitted controls separately from explicit empty or null values.
	Inclusion   yaml.Node `yaml:"inclusion"`
	Pattern     yaml.Node `yaml:"fileMatchPattern"`
	Name        string    `yaml:"name"`
	Description string    `yaml:"description"`
}
