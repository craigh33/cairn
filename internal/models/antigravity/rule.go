// Package antigravity describes native customisation files.
package antigravity

// Rule records modular triggers.
type Rule struct {
	Trigger     string `yaml:"trigger"`
	Globs       string `yaml:"globs"`
	Glob        string `yaml:"glob"`
	Description string `yaml:"description"`
}

// Manifest lists additive discovery locations.
type Manifest struct {
	Entries []struct {
		Path    string   `json:"path"`
		Include []string `json:"include_only"`
		Exclude []string `json:"exclude"`
	} `json:"entries"`
	Inherits []string `json:"inherits"`
}
