package cli_test

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
)

func TestConcurrentFirstDefaultsSave(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "sync")
	ctx := t.Context()
	review, err := cli.PersonalDefaults(ctx, switchStore)
	if err != nil {
		t.Fatal(err)
	}
	const writers = 12
	var ready sync.WaitGroup
	ready.Add(writers)
	type outcome struct {
		text string
		err  error
	}
	results := make(chan outcome, writers)
	for i := range writers {
		text := fmt.Sprintf("Include check %d in each report.", i)
		plan, planErr := review.Plan("add", "", text, nil)
		if planErr != nil {
			t.Fatal(planErr)
		}
		go func() {
			// Let every writer finish rechecking the same empty profile.
			arrive := sync.OnceFunc(ready.Done)
			defer arrive()
			open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
				db, openErr := switchStore(ctx, cfg)
				if !cfg.ReadOnly {
					arrive()
					ready.Wait()
				}
				return db, openErr
			}
			results <- outcome{text: text, err: plan.Apply(ctx, open)}
		}()
	}

	var saved []string
	for range writers {
		if result := <-results; result.err == nil {
			saved = append(saved, result.text)
		}
	}
	current := listDefaults(t)
	if len(saved) != 1 || len(current.Items) != 1 || current.Revision != 1 || current.Items[0].Text != saved[0] {
		t.Fatalf(
			"%d saves reported success, %d remain visible at revision %d",
			len(saved),
			len(current.Items),
			current.Revision,
		)
	}
}
