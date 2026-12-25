package models_test

import (
	"strings"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
)

func TestProjectIdentity(t *testing.T) {
	t.Parallel()
	id := models.ProjectIdentity{Project: "garden", Remote: strings.Repeat("a", 64)}
	m := models.Manifest{Version: 1, Entries: []models.Entry{}, Projects: []models.ProjectIdentity{id}}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []models.ProjectIdentity{
		id,
		{Project: "bad/name", Remote: id.Remote},
		{Project: id.Project, Remote: "https://example.invalid/owner/repo"},
		{Project: id.Project, Remote: strings.ToUpper(id.Remote)},
		{Project: id.Project, Remote: strings.Repeat("g", 64)},
	} {
		bad := m
		bad.Projects = append(bad.Projects, invalid)
		if bad.Validate() == nil {
			t.Fatal(invalid)
		}
	}
}
