package service_test

import (
	"context"
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

type rejectingStore struct{ service.Store }

func (rejectingStore) Save(context.Context, []service.Change) error {
	panic("invalid data reached persistence")
}

func TestAddRejectsInvalidScopeAndEmptyContent(t *testing.T) {
	t.Parallel()
	svc := service.NewMemories(rejectingStore{})
	if _, err := svc.Add(t.Context(), models.Scope{Project: "../other"}, "note"); err == nil {
		t.Fatal("unsafe scope")
	}
	if _, err := svc.Add(t.Context(), models.Scope{}, " \t"); err == nil {
		t.Fatal("blank note")
	}
}
