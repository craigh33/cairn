package service_test

import (
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestExchangeRestrictions(t *testing.T) {
	t.Parallel()
	local := syncNote()
	local.Revision, local.Updated = 1, time.Now().UTC()
	local.Targets = []string{"claude"}
	baseline := fingerprint(t, local)
	prior := service.Agreement{Base: local, Accepted: baseline}
	for name, change := range map[string]func(*models.Memory){
		"remove restriction": func(n *models.Memory) { n.Targets = nil },
		"switch provider":    func(n *models.Memory) { n.Targets = []string{"codex"} },
		"native path":        func(n *models.Memory) { n.Extensions = map[string]string{"native.path": "memory/b.md"} },
		"rename":             func(n *models.Memory) { n.Path = "personal/notes/b.md" },
		"scope": func(n *models.Memory) {
			n.Scope.Project = "demo"
			n.Path = "projects/demo/notes/alpha.md"
		},
	} {
		source := local
		source.Revision++
		change(&source)
		if _, err := service.CompareNote(source, local, baseline); err == nil {
			t.Errorf("push accepted %s", name)
		}
		if _, err := service.ComparePull(source, []models.Memory{local}, prior, baseline); err == nil {
			t.Errorf("pull accepted %s", name)
		}
	}
}

func TestComparePull(t *testing.T) {
	t.Parallel()
	local := syncNote()
	local.Revision, local.Updated = 1, time.Now().UTC()
	local.Path = "personal/notes/Café.md"
	incoming := local
	incoming.ID, incoming.Path = "other", "personal/notes/cafe\u0301.md"
	if _, err := service.ComparePull(incoming, []models.Memory{local}, service.Agreement{}, ""); err == nil {
		t.Fatal("accepted an alias of another note")
	}
}
