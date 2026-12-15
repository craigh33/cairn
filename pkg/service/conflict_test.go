package service_test

import (
	"testing"
	"time"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestThreeWayMemory(t *testing.T) {
	t.Parallel()
	source := syncNote()
	first, err := service.CompareMemory(source, models.Memory{}, service.Agreement{}, "")
	if err != nil || first.Change == nil {
		t.Fatal(err)
	}
	local := first.Change.Memory
	local.Revision++
	local.Content = "local edit"
	if c, e := service.CompareMemory(source, local, first.Next, ""); e != nil || c.Change != nil || c.Reason != "" {
		t.Fatal("private edit prompted", e)
	}
	source.Content = local.Content
	same, err := service.CompareMemory(source, local, first.Next, "")
	if err != nil || same.Next.Accepted == first.Next.Accepted || same.Change != nil {
		t.Fatal("convergence not recorded", err)
	}
	source.Content = "newer"
	c, err := service.CompareMemory(source, local, same.Next, "")
	if err != nil || c.Change == nil || c.Change.Memory.Revision != 3 {
		t.Fatal("clean copy failed to refresh", err)
	}
	source.Targets = []string{"other"}
	blocked, err := service.CompareMemory(source, local, same.Next, "")
	if err != nil || !blocked.Blocked {
		t.Fatal("changed target restriction accepted", err)
	}
	if _, err = blocked.ResolveMemory(&source.Content); err == nil {
		t.Fatal("review bypassed restriction")
	}
}

func TestLegacyMemoryAgreement(t *testing.T) {
	t.Parallel()
	source := syncNote()
	local := source
	local.Revision, local.Updated = 1, time.Now().UTC()
	old := fingerprint(t, local)
	source.Content = "new version"
	clean, err := service.CompareMemory(source, local, service.Agreement{}, old)
	if err != nil || clean.Change == nil || clean.Next.Base.Content != source.Content {
		t.Fatal("legacy upgrade failed", err)
	}
	local.Revision++
	local.Content = "private"
	changed, err := service.CompareMemory(source, local, service.Agreement{}, old)
	if err != nil || changed.Reason == "" || changed.Change != nil {
		t.Fatal("unsafe legacy import", err)
	}
}
