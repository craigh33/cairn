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

func TestDeliveryFilterLegacySkills(t *testing.T) {
	t.Parallel()
	for _, f := range []service.DeliveryFilter{
		{OnlyProjects: []string{"garden"}},
		{Projects: []string{service.PersonalProject}},
		{OnlyEntries: []string{"team/go/check"}, Sources: []string{"team/rules"}},
		{OnlySources: []string{"team/go"}, Entries: []string{"team/go/check"}},
	} {
		for _, module := range []string{"team/go", "team/rules"} {
			for _, name := range []string{"check", "format"} {
				id := module + "/" + name
				if f.LegacySkills().Allows(module, id) != f.Allows(module, "", id) {
					t.Fatal(f, id)
				}
			}
		}
	}
}

func TestDeliveryFilterPause(t *testing.T) {
	t.Parallel()
	f := service.DeliveryFilter{OnlyProjects: []string{"garden"}}
	p := f
	p.Paused = true
	if !p.Narrows(f) || f.Narrows(p) || p.Allows("claude", "garden", "one") ||
		!p.Skills.Allows("team/go", "team/go/check") {
		t.Fatal("pause changed more than memory delivery")
	}
	p.Skills.Entries = []string{"team/go/check"}
	if !p.Narrows(f) || p.Skills.Allows("team/go", "team/go/check") {
		t.Fatal("skill exclusion was not applied")
	}
	p.Paused = false
	if f.Narrows(p) || !p.Allows("claude", "garden", "one") {
		t.Fatal("skill selection changed memory access")
	}
}
