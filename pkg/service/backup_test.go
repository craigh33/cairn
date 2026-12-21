package service_test

import (
	"slices"
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestCompareBackup(t *testing.T) {
	t.Parallel()
	old := map[string]string{"a": "1", "b": "2", "c": "3", "mine": "ignored"}
	next := map[string]string{"a": "1", "b": "4", "new": "5"}
	owned := map[string]bool{"a": true, "b": true, "c": true}
	d, err := service.CompareBackup(old, next, owned)
	if err != nil || !slices.Equal(d.Added, []string{"new"}) || !slices.Equal(d.Changed, []string{"b"}) ||
		!slices.Equal(d.Removed, []string{"c"}) {
		t.Fatal(d, err)
	}
	if d.CheckApproval("now", "prior", true) == nil || d.CheckApproval("now", "now", false) == nil ||
		d.CheckApproval("now", "now", true) != nil {
		t.Fatal("unsafe approval")
	}
	next["mine"] = "ignored"
	if _, err = service.CompareBackup(old, next, owned); err == nil {
		t.Fatal("adopted an unrelated file")
	}
}
