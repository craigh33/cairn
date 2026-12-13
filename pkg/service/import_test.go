package service_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestNestedEnvironmentFile(t *testing.T) {
	t.Parallel()
	if !service.Sensitive(models.File{Path: "examples/.env.local"}) {
		t.Fatal("accepted nested environment file")
	}
}
