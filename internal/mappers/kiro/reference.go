package kiro

import (
	"bytes"
	"path"
	"strconv"
	"strings"

	"github.com/craigh33/cairn/pkg/models"
)

// ReferenceWarning describes the resolution base without disclosing target names.
func ReferenceWarning(item models.Artifact, engine string) string {
	if len(item.Files) != 1 {
		return ""
	}
	data := item.Files[0].Data
	found, advanced := false, false
	for {
		_, after, ok := bytes.Cut(data, []byte("#[["))
		if !ok {
			break
		}
		directive, rest, closed := bytes.Cut(after, []byte("]]"))
		extended, valid := reference(string(directive))
		if !closed || !valid {
			return "Malformed or unsafe Kiro reference. Review the relative path and line range."
		}
		found = true
		advanced = advanced || extended
		data = rest
	}
	if !found {
		return ""
	}
	if advanced && (engine == "v1" || engine == "v2") {
		return "Kiro line and folder references require CLI v3."
	}
	base := "the workspace root"
	switch {
	case item.Scope.Project == "":
		base = "~/.kiro/steering/"
	case path.Base(item.Extensions["native.path"]) == "AGENTS.md":
		base = "the directory containing AGENTS.md"
	}
	return "Kiro references use " + base + ". Targets were not read. Check them before relocation."
}

func reference(raw string) (bool, bool) {
	kind, value, _ := strings.Cut(raw, ":")
	name, lines, partial := strings.Cut(value, ":")
	if !models.ValidPath(name) || strings.ContainsAny(name, "[]\r\n\t") || strings.HasPrefix(name, "~") ||
		strings.TrimSpace(name) != name {
		return false, false
	}
	switch kind {
	case "folder":
		return true, !partial
	case "file":
		return partial, !partial || validRange(lines)
	default:
		return false, false
	}
}

func validRange(lines string) bool {
	start, end, ranged := strings.Cut(lines, "-")
	first, err := strconv.ParseUint(start, 10, 64)
	if err != nil || first == 0 {
		return false
	}
	if !ranged {
		return true
	}
	last, err := strconv.ParseUint(end, 10, 64)
	return err == nil && last >= first
}
