// Package antigravity describes native customisation files.
package antigravity

// Rule records modular triggers.
type Rule struct {
	Trigger     string `yaml:"trigger"`
	Globs       string `yaml:"globs"`
	Glob        string `yaml:"glob"`
	Description string `yaml:"description"`
}

// Manifest contains additive customisations and exact exclusions.
type Manifest struct {
	Entries  []Location `json:"entries"`
	Inherits []Location `json:"inherits"`
	Exclude  []string   `json:"exclude"`
}

// Location selects a single file, directory or inherited manifest.
type Location struct {
	Path    string   `json:"path"`
	Include []string `json:"include_only"`
	Exclude []string `json:"exclude"`
}

// Config contains repository-specific discovery options.
type Config struct {
	Personal string `json:"personal_customization_dir"`
}
