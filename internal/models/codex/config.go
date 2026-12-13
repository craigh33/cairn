package codex

// Config contains instruction and skill discovery settings.
type Config struct {
	Servers map[string]Server `toml:"mcp_servers"`
	Skills  struct {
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

// Server records only local enablement without reading tool credentials into the model.
type Server struct {
	Enabled *bool `toml:"enabled"`
}

// ToolRequirements represents tools declared by a skill.
type ToolRequirements struct {
	Dependencies struct {
		Tools []struct {
			Type  string `yaml:"type"`
			Value string `yaml:"value"`
		} `yaml:"tools"`
	} `yaml:"dependencies"`
}
