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

func TestExpirySameDeadline(t *testing.T) {
	t.Parallel()
	a := &models.Expiry{At: "2035-04-04T03:15:00Z", Generation: "original"}
	b := &models.Expiry{At: "2035-04-04T04:15:00.000+01:00", Generation: "published"}
	if !a.SameDeadline(b) || a.Allows(b) {
		t.Fatal("equivalent instant must still require review")
	}
	for _, other := range []*models.Expiry{nil, {At: "2035-04-04T03:15:00.000000001Z"}, {Release: "release"}, {At: "invalid"}} {
		if a.SameDeadline(other) || other.SameDeadline(a) {
			t.Fatal("matched different conditions")
		}
	}
}

func TestExpiryAllows(t *testing.T) {
	t.Parallel()
	deadline := &models.Expiry{At: "2035-04-04T03:15:00Z", Generation: "initial"}
	earlier := &models.Expiry{At: "2035-04-04T04:14:59.999999999+01:00", Generation: "shortened"}
	event := &models.Expiry{Release: "v1", Generation: "release"}
	if !deadline.Allows(earlier) || !event.Allows(event) {
		t.Fatal("rejected an unchanged or stricter condition")
	}
	sameInstant := &models.Expiry{At: "2035-04-04T04:15:00+01:00", Generation: "replacement"}
	if earlier.Allows(deadline) || deadline.Allows(sameInstant) || deadline.Allows(nil) ||
		event.Allows(earlier) || deadline.Allows(event) {
		t.Fatal("accepted a changed generation without a strictly earlier deadline")
	}
}
