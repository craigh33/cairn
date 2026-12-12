// Package markdown maps native documents into portable artifacts.
package markdown

import (
	"path"

	"github.com/craigh33/cairn/pkg/models"
)

// Document retains the exact source bytes and logical identity.
func Document(tool, relative string, scope models.Scope, kind models.Kind, data []byte) models.Artifact {
	id := models.StableID(tool, scope, relative)
	return models.Artifact{
		Entry: models.Entry{
			ID:         id,
			Kind:       kind,
			Scope:      scope,
			Path:       path.Join(scope.Prefix(), string(kind)+"s", id+".md"),
			Source:     models.Origin{Tool: tool, Format: "markdown"},
			Extensions: map[string]string{"native.path": relative},
		},
		Files: []models.File{{Path: path.Base(relative), Data: data}},
	}
}
