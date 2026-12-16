package cli_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func TestInspectPortableRequiresExplicitReview(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	w := cli.Workspace{Root: filepath.Join(t.TempDir(), "library")}
	rule := func(name, dest, text string) models.Artifact {
		return models.Artifact{
			Entry: models.Entry{
				ID: name, Path: "personal/instructions/" + dest + ".md", Kind: models.Guidance,
				Source: models.Origin{Tool: "kiro", Format: "markdown"},
			},
			Files: []models.File{{Path: name + ".md", Data: []byte(text)}},
		}
	}
	items := []models.Artifact{
		rule("one", "shared", "First"),
		rule("two", "shared", "Second"),
		rule("secret", "safe", "password=synthetic-value"),
		rule("good", "safe", "Allowed"),
		rule("bad", "bad", "Repeated ID"),
		rule("bad", "other", "Repeated ID"),
	}
	states, err := w.InspectPortable(ctx, items)
	if err != nil {
		t.Fatal(err)
	}
	for id, action := range map[string]string{
		"one": service.PortableConflict, "two": service.PortableConflict,
		"secret": cli.PortableBlocked, "good": service.PortableNew, "bad": cli.PortableBlocked,
	} {
		if d := states[id]; d.Action != action || d.Reason == "" {
			t.Fatalf("wrong estimate for %s: %v", id, d.Action)
		}
	}
	review, err := w.Prepare(ctx, items[:2], []string{"two"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer review.Release()
	decisions := review.PortableDecisions()
	if len(decisions) != 1 || decisions[0].Action != service.PortableNew || decisions[0].ID != "two" {
		t.Fatal("scan conflict should clear when only one source is selected")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err = w.InspectPortable(cancelled, items); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancelled scan")
	}
	if _, err = os.Stat(w.Root); !os.IsNotExist(err) {
		t.Fatal("read-only scan or review created the library")
	}
}
