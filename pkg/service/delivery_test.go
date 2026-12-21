package service_test

import (
	"testing"

	"github.com/craigh33/cairn/pkg/service"
)

func TestDeliveryFilter(t *testing.T) {
	t.Parallel()
	f := service.DeliveryFilter{
		OnlySources:  []string{"claude", "team/go"},
		OnlyProjects: []string{"garden", service.PersonalProject},
		Entries:      []string{"team/go/one"},
	}
	if f.Validate() != nil || !f.Allows("claude", "", "one") || !f.Allows("team/go", "garden", "team/go/two") ||
		f.Allows(
			"claude",
			"other",
			"one",
		) || f.Allows("codex", "", "one") || f.Allows("team/go", "garden", "team/go/one") {
		t.Fatal("filter did not preserve project, source or exact ID")
	}
	limited := f
	limited.OnlySources = []string{"team/go"}
	if !limited.Narrows(f) || f.Narrows(limited) || (service.DeliveryFilter{}).Narrows(f) {
		t.Fatal("filter widening was misclassified")
	}
	for _, invalid := range []service.DeliveryFilter{
		{Sources: []string{"../go"}}, {Projects: []string{""}}, {Entries: []string{"a/b"}},
	} {
		if invalid.Validate() == nil {
			t.Fatal("accepted invalid selector")
		}
	}
}
