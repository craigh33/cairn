package repository_test

import (
	"maps"
	"testing"

	"github.com/google/uuid"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestSourceCounts(t *testing.T) {
	t.Parallel()
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			t.Parallel()
			checkSourceCounts(t, driver)
		})
	}
}

func checkSourceCounts(t *testing.T, driver string) {
	t.Helper()
	ctx := t.Context()
	db := open(t, driver)
	scope := models.Scope{Project: uuid.NewString()}
	n, err := service.NewMemories(db).Add(ctx, scope, "Decision about claude")
	if err != nil {
		t.Fatal(err)
	}
	for i, tool := range []string{"claude", "codex", "claude", "codex", "claude"} {
		n.ID = uuid.NewString()
		n.Source.Tool = tool
		if i == 3 {
			n.Scope.Directory = "docs"
		}
		if i == 4 {
			n.Scope = models.Scope{Project: uuid.NewString()}
		}
		if err := db.Save(ctx, []service.Change{{Memory: n}}); err != nil {
			t.Fatal(err)
		}
	}
	list, err := db.ListBySource(ctx, scope, "claude")
	if err != nil || len(list) != 2 || list[0].ID >= list[1].ID {
		t.Fatalf("expected two ordered notes, got %d, %v", len(list), err)
	}
	got, err := db.SourceCounts(ctx, scope)
	if err != nil || !maps.Equal(got, map[string]int{"cairn": 1, "claude": 2, "codex": 1}) {
		t.Fatalf("counts %v, %v", got, err)
	}
}
