package cli_test

import (
	"context"
	"strings"
	"testing"

	"github.com/craigh33/cairn/internal/cli"
	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

func discoverRules(t *testing.T) []cli.FoundPreference {
	t.Helper()
	open := func(ctx context.Context, cfg config.Config) (*repository.Notes, error) {
		if !cfg.ReadOnly {
			t.Fatal("discovery requested write access")
		}
		return switchStore(ctx, cfg)
	}
	r, err := cli.ProjectPreferences(t.Context(), open)
	if err != nil {
		t.Fatal(err)
	}
	found, partial, err := r.DiscoverPreferences(t.Context(), open)
	if err != nil || partial {
		t.Fatal("incomplete discovery", err)
	}
	return found
}

func TestPreferenceDiscovery(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply", "--project", "garden")
	const wording = "Always run unit tests"
	runProject(t, 0, "agent", "remember", wording)
	runProject(t, 0, "agent", "remember", "In this project "+strings.ToLower(wording))
	groups := discoverRules(t)
	if len(groups) != 1 || len(groups[0].Sources) != 2 || suggestions(t).Revision != 0 {
		t.Fatal("expected a single unsaved group")
	}
	first, second := groups[0].Sources[0], groups[0].Sources[1]
	if first.Proposal().Memory.ID == second.Proposal().Memory.ID {
		t.Fatal("lost source identities")
	}
	if err := second.Save(t.Context(), switchStore); err != nil {
		t.Fatal(err)
	}
	r := suggestions(t)
	if len(r.Items) != 1 || *r.Items[0].Memory != *second.Proposal().Memory || len(r.Items[0].Targets) > 0 ||
		len(discoverRules(t)) != 0 || first.Hide(t.Context(), switchStore) == nil {
		t.Fatal("incorrect private suggestion or stale hide")
	}
	session := func() string { return runProject(t, 0, "agent", "session-start", "codex") }
	if strings.Contains(session(), r.Items[0].Text) {
		t.Fatal("delivered without approval")
	}
	runProject(t, 0, "preferences", "approve", r.Items[0].ID, "1", "codex")
	if !strings.Contains(session(), r.Items[0].Text) {
		t.Fatal("did not deliver after approval")
	}
	runProject(t, 0, "preferences", "remove", r.Items[0].ID, "2")
	if len(discoverRules(t)) != 0 || strings.Contains(session(), r.Items[0].Text) {
		t.Fatal("revived removed preference")
	}
}

func TestPreferenceDiscoveryHide(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply", "--project", "garden")
	runProject(t, 0, "agent", "remember", "Always run tests")
	old := discoverRules(t)[0].Sources[0]
	runProject(t, 0, "agent", "correct", old.Proposal().Memory.ID, "1", "Always format Go")
	if old.Hide(t.Context(), switchStore) == nil || old.Save(t.Context(), switchStore) == nil {
		t.Fatal("accepted changed source")
	}
	plan := discoverRules(t)[0].Sources[0]
	if err := plan.Hide(t.Context(), switchStore); err != nil {
		t.Fatal(err)
	}
	if plan.Save(t.Context(), switchStore) == nil || len(discoverRules(t)) != 0 || suggestions(t).Revision != 0 {
		t.Fatal("stale preview or hidden rule was saved")
	}
	explicit, _ := previewSuggestion(t)
	if err := explicit.Save(t.Context(), switchStore); err != nil {
		t.Fatal("an explicit request in Memories should still work", err)
	}
}

func TestPreferenceDiscoveryDisplacedWording(t *testing.T) {
	for _, action := range []string{"edit", "replace", "remove"} {
		t.Run(action, func(t *testing.T) {
			_, repo := switchHome(t)
			runProject(t, 0, "switch", "codex", "--capture", "--apply", "--project", "garden")
			runProject(t, 0, "agent", "remember", "Always report checks")
			submitPrompt(t, "codex", repo, "For this project always report checks")
			r := suggestions(t)
			if len(r.Items) != 1 || len(discoverRules(t)) != 0 {
				t.Fatal("failed to deduplicate against a captured preference")
			}
			id := r.Items[0].ID
			runProject(t, 0, "preferences", "approve", id, "1", "codex")
			switch action {
			case "edit":
				runProject(t, 0, "preferences", action, id, "2", "Prefer reporting only failures")
			case "replace":
				submitPrompt(t, "codex", repo, "In this repo prefer reporting only failures")
				runProject(t, 0, "preferences", action, id, "3", suggestions(t).Items[1].ID)
			case "remove":
				runProject(t, 0, "preferences", action, id, "2")
			}
			if len(discoverRules(t)) != 0 {
				t.Fatal("rediscovered superseded wording")
			}
		})
	}
}

func TestPreferenceDiscoveryScope(t *testing.T) {
	switchHome(t)
	runProject(t, 0, "switch", "codex", "--on-start", "--apply", "--project", "garden")
	prefs, err := config.ReadSettings("")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	db, err := switchStore(ctx, prefs.Config)
	if err != nil {
		t.Fatal(err)
	}
	defer db.DB.Close()
	memories := service.NewMemories(db)
	project := models.Scope{Project: "garden"}
	for _, scope := range []models.Scope{{}, {Project: "elsewhere"}, {Project: "garden", Directory: "web"}} {
		if _, err = memories.Add(ctx, scope, "Never publish this"); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{"Never print a token", "Prefer this one today", "A normal note"} {
		if _, err = memories.Add(ctx, project, text); err != nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{"claude", "cursor", "codex"} {
		n, addErr := memories.Add(ctx, project, "Always follow style guidelines")
		if addErr != nil {
			t.Fatal(addErr)
		}
		n.Source.Tool = source
		switch source {
		case "claude":
			n.Source.Format = "auto-memory"
			n.Content = "---\ntype: feedback\ndescription: password=synthetic\n---\n" + n.Content
		case "codex":
			n.Targets = []string{"codex"}
		}
		n.Revision++
		if err = db.Save(ctx, []service.Change{{Memory: n, Expected: n.Revision - 1}}); err != nil {
			t.Fatal(err)
		}
	}
	if len(discoverRules(t)) != 0 {
		t.Fatal("included an ineligible memory")
	}
}
