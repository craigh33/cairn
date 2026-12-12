package codex

// Config contains instruction and skill discovery settings.
type Config struct {
	Skills struct {
		Config []SkillSetting `toml:"config"`
	} `toml:"skills"`
	Fallback []string `toml:"project_doc_fallback_filenames"`
	Budget   *int     `toml:"project_doc_max_bytes"`
	Markers  []string `toml:"project_root_markers"`
}

// SkillSetting selects a skill by name or by local path.
type SkillSetting struct {
	Name    string `toml:"name"`
	Path    string `toml:"path"`
	Enabled *bool  `toml:"enabled"`
}
