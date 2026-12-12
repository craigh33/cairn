package claude

// Index summarises provenance without retaining private index prose.
type Index struct {
	Links map[string]bool
	Prose bool
}
