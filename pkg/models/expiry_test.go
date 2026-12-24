package models_test

import (
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
)

func TestExpiry(t *testing.T) {
	t.Parallel()
	e := models.Expiry{At: "2035-04-03T23:45:00-03:30"}
	now := time.Date(2035, time.April, 4, 3, 15, 0, 0, time.UTC)
	if !e.Valid("") || e.Due(now.Add(-time.Nanosecond)) || !e.Due(now) {
		t.Fatal("incorrect date boundary")
	}
	for name, event := range map[string]models.Expiry{
		"no zone":      {At: "2035-01-01T00:00:00"},
		"invalid zone": {At: "2035-01-01T00:00:00+24:00"},
		"two events":   {At: e.At, Release: "v2"},
		"invalid tag":  {Release: "HEAD^{commit}"},
		"target only":  {Target: "main"},
		"same branch":  {Branch: "main", Target: "main"},
		"ambiguous":    {Branch: "refs/heads/feature", Target: "main"},
	} {
		if event.Valid("garden") {
			t.Errorf("%s accepted", name)
		}
	}
	for _, event := range []models.Expiry{{Release: "v2"}, {Branch: "feature/one", Target: "main"}} {
		if !event.Valid("garden") || event.Valid("") || event.Due(now) {
			t.Fatal("incorrect Git scope", event)
		}
	}
}
