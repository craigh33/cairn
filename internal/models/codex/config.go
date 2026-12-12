package codex

// Config contains only instruction discovery settings.
type Config struct {
	Fallback []string `toml:"project_doc_fallback_filenames"`
	Budget   *int     `toml:"project_doc_max_bytes"`
	Markers  []string `toml:"project_root_markers"`
}
