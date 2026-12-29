package cli

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/gittransport"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

//go:embed skills/cairn/SKILL.md
var agentSkill string

const (
	agentName   = "cairn"
	statusSaved = "saved"
	remember    = "remember"
	correct     = "correct"
)

// The skill contains no paths or credentials. Only a local approval can enable recall.
func (w Workspace) recallSkill() models.Artifact {
	dir := ".agents/skills/cairn"
	if w.Tool == claudeTool {
		dir = ".claude/skills/cairn"
	}
	ext := map[string]string{"native.path": dir}
	if w.Tool == antigravityTool {
		ext["antigravity.client"] = "cli"
	}
	scope := models.Scope{Project: w.Project}
	return models.Artifact{Entry: models.Entry{
		ID: models.StableID(w.Tool, scope, dir), Scope: scope, Kind: models.Bundle,
		Path: scope.Prefix() + "/skills/cairn", Source: models.Origin{Tool: w.Tool, Format: "agent-skills"},
		Extensions: ext, Revision: 1, Updated: time.Unix(0, 0).UTC(),
	}, Files: []models.File{{Path: "SKILL.md", Data: []byte(agentSkill)}}}
}

// This key also identifies stored preferences. Keep it stable
// across a fresh approval for the same project, library and repository path.
func (w Workspace) accessFile() string {
	return fmt.Sprintf(
		"recall/%s.txt",
		models.StableID(agentName, models.Scope{Project: w.Project}, w.Repo+"\x00"+w.Root),
	)
}

type projectGrant struct {
	checkout   string
	storage    string
	binding    []byte
	generation []byte
	access     []byte
}

func (w Workspace) grant(prefs config.Settings) (projectGrant, error) {
	return w.grantContext(context.Background(), prefs)
}

// Only machine-local receipts depend on the directory identity and storage.
// The library can still be absent when the user first connects a project.
func (w Workspace) grantContext(ctx context.Context, prefs config.Settings) (projectGrant, error) {
	identity, err := gittransport.Checkout(ctx, w.Repo)
	if ctx.Err() != nil {
		return projectGrant{}, ctx.Err()
	}
	if err != nil {
		return projectGrant{}, err
	}
	storage, err := prefs.GrantStorageID()
	if err != nil {
		return projectGrant{}, err
	}
	checkout := digestJSON(identity)
	generation, found, err := filesystem.NewPlan(prefs.PrivateDir).
		ReadLimit("checkouts/"+checkout+".generation", setupFileLimit)
	if err != nil || found && uuid.Validate(string(generation)) != nil {
		return projectGrant{}, errors.New("cannot verify checkout approvals")
	}
	// Stored handoffs and team decisions survive disconnect. All project labels
	// for this checkout share one generation of access and hook approvals.
	key := w.accessFile() + "\x00" + checkout + "\x00" + storage
	binding := digest([]byte(key))
	access := binding
	if found {
		access = digest([]byte(key + "\x00" + string(generation)))
	}
	return projectGrant{
		checkout:   checkout,
		storage:    storage,
		binding:    binding,
		generation: generation,
		access:     access,
	}, nil
}

func (g projectGrant) hook(tool string, capture bool) []byte {
	mode := "startup"
	if capture {
		mode = "capture"
	}
	return []byte(string(g.access) + "\x00" + tool + "\x00" + mode)
}

func currentProject(prefs config.Settings, project string) (Workspace, error) {
	return currentProjectContext(context.Background(), prefs, project)
}

func currentProjectContext(ctx context.Context, prefs config.Settings, project string) (Workspace, error) {
	if err := ctx.Err(); err != nil {
		return Workspace{}, err
	}
	w, err := (Workspace{Root: prefs.Config.Root}).AdoptionScope()
	if err != nil || w.Repo == "" {
		return Workspace{}, errors.New("open Cairn inside a Git repository")
	}
	if project != "" {
		if !models.ValidName(project) {
			return Workspace{}, errors.New("choose a valid project name")
		}
		w.Project = project
		return w, nil
	}
	choice, err := w.localProject(ctx, prefs)
	if err != nil {
		return Workspace{}, err
	}
	if choice != "" {
		w.Project, w.bound = choice, true
	} else if prefs.Machine.Repository == w.Repo {
		w.Project = prefs.Machine.Project
	} else if hint := w.checkoutHint(prefs); hint.Project != "" {
		// A saved label can suggest a project. Only the active profile and
		// the matching grant can authorise access.
		prior := w
		prior.Project = hint.Project
		grant, grantErr := prior.grantContext(ctx, prefs)
		raw, _, readErr := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(prior.accessFile(), setupFileLimit)
		if grantErr == nil && readErr == nil && bytes.Equal(raw, grant.access) {
			w.Project = prior.Project
		}
	}
	return w, nil
}

func agentCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "agent", Short: "Access approved project or portable memories"}
	group.AddCommand(agentStatusCommand(out, diagnostics))
	group.AddCommand(sessionEndCommand())
	group.AddCommand(agentRepairCommand(out, diagnostics))
	group.AddCommand(agentCompareCommand(out, diagnostics, open))
	group.AddCommand(agentContextCommand(out, diagnostics, open))
	for _, use := range []string{
		"search QUERY", "remember TEXT", "correct ID REVISION TEXT", "disconnect",
		"capture PROVIDER", handoff, "wrap-up REVIEW TEXT", "clear-handoff REVIEW", "session-start PROVIDER", "portable PROVIDER",
	} {
		words := strings.Fields(use)
		sub := &cobra.Command{Use: use, Args: cobra.ExactArgs(len(words) - 1)}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if words[0] == sessionStart || words[0] == capture || words[0] == "portable" {
				const timeout = 2 * time.Second
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}
			if err := runAgent(ctx, words[0], args, cmd.InOrStdin(), out, diagnostics, open); err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	return group
}

func runAgent(
	ctx context.Context,
	action string,
	args []string,
	input io.Reader,
	out, diagnostics io.Writer,
	open OpenStore,
) error {
	if action == "portable" {
		return portableSession(ctx, args[0], input, out, open)
	}
	hook := action == sessionStart || action == capture
	if hook && args[0] == antigravityTool {
		return antigravityHook(ctx, action, input, out, diagnostics, open)
	}
	prefs, w, err := reviewProjectContext(ctx)
	if action == "disconnect" && w.Repo != "" {
		return w.disconnect(ctx, prefs)
	}
	if err != nil {
		if hook {
			return nil
		}
		return err
	}
	if action == capture {
		return w.capturePrompt(ctx, prefs, args[0], input, out, open)
	}
	if open == nil {
		return errors.New("private storage unavailable")
	}
	if action == sessionStart {
		if !w.hasStartupContext(ctx, prefs, args[0], false) {
			return nil
		}
		return w.startSession(ctx, prefs, args[0], open, out, diagnostics)
	}
	if !slices.ContainsFunc(
		service.ProjectAgents(),
		func(tool string) bool { return slices.Contains(prefs.Portable.Providers, tool) },
	) {
		return errors.New("connect Claude, Codex or Antigravity first")
	}
	switch action {
	case handoff, wrapUp, clearHandoff:
		return w.projectHandoff(ctx, prefs, open, action, args, out)
	}
	cfg := prefs.Config
	cfg.ReadOnly = action == cmdSearch
	db, err := open(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	if action == cmdSearch {
		return projectMemory(ctx, db, prefs, w, action, args, out)
	}
	var saved bytes.Buffer
	if err = projectMemory(ctx, db, prefs, w, action, args, &saved); err != nil {
		return err
	}
	if err = SyncAfterSave(ctx, prefs.Config, db); err != nil {
		return fmt.Errorf("saved locally, retry cairn sync: %w", err)
	}
	_, err = saved.WriteTo(out)
	return err
}

func (w Workspace) disconnect(ctx context.Context, prefs config.Settings) error {
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return err
	}
	grant, err := w.grantContext(ctx, prefs)
	if err != nil {
		return err
	}
	grants := filesystem.NewPlan(prefs.PrivateDir)
	generation := models.File{Path: "checkouts/" + grant.checkout + ".generation", Data: []byte(uuid.NewString())}
	if err = grants.Add(generation, grant.generation); err != nil {
		return err
	}
	raw, _, err := grants.ReadLimit(w.accessFile(), setupFileLimit)
	if err != nil {
		return err
	}
	if bytes.Equal(raw, grant.access) {
		if err = w.disableStartup(grants); err != nil {
			return err
		}
		if err = grants.Add(models.File{Path: w.accessFile(), Data: []byte("off")}, grant.access); err != nil {
			return err
		}
	} else if w.checkoutHint(prefs).Checkout != grant.checkout {
		return errors.New("no project access to disconnect for this checkout")
	}
	// A paused label or a different library needs only the checkout-wide
	// generation change. Leave receipts for other storage untouched.
	name := w.checkoutHintPath()
	if prior, exists, readErr := grants.ReadLimit(name, setupFileLimit); readErr == nil && exists {
		if err = grants.Add(models.File{Path: name, Data: []byte("off")}, prior); err != nil {
			return err
		}
	}
	return applyPlan(grants)
}

type agentNote struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
	Source   string `json:"source"`
	Text     string `json:"text,omitempty"`
}

type agentResult struct {
	Project string      `json:"project"`
	Status  string      `json:"status"`
	Notes   []agentNote `json:"notes"`
}

func eligibleMemory(n models.Memory, scope models.Scope) bool {
	return n.Scope == scope && len(n.Targets) == 0 &&
		!service.Sensitive(models.File{Path: n.Path, Data: []byte(n.Content)})
}

func projectMemory(
	ctx context.Context,
	db *repository.Notes,
	prefs config.Settings,
	w Workspace,
	action string,
	args []string,
	out io.Writer,
) error {
	text := strings.TrimSpace(args[len(args)-1])
	if text == "" || service.Sensitive(models.File{Data: []byte(text)}) {
		return errors.New("use nonempty text without sensitive information")
	}
	project := w.Project
	scope := models.Scope{Project: project}
	svc := service.NewMemories(db)
	current, err := db.List(ctx, scope)
	if err != nil {
		return err
	}
	current = activeMemories(ctx, prefs, current)
	current = append(current, projectModules(ctx, prefs, db, scope, action)...)
	result := agentResult{Project: project, Status: "matches", Notes: []agentNote{}}
	vault := approvedVault(prefs, w, action)
	for _, n := range current {
		candidate, ok := vault.candidate(ctx, n, scope, text)
		if !ok {
			continue
		}
		n = candidate
		hit := agentNote{ID: n.ID, Revision: n.Revision, Source: n.Source.Tool}
		switch action {
		case cmdSearch:
			if !strings.Contains(strings.ToLower(n.Content), strings.ToLower(text)) {
				continue
			}
			if len(result.Notes) == 5 {
				result.Status = "more matches, refine query"
				return writeJSON(out, result)
			}
			hit.Text = n.Content
			result.Notes = append(result.Notes, hit)
		case remember:
			if strings.EqualFold(strings.TrimSpace(n.Content), text) {
				return writeJSON(out, agentResult{project, "unchanged", []agentNote{hit}})
			}
		case correct:
			if n.ID == args[0] {
				return correctMemory(ctx, svc, n, args[1], text, out)
			}
		}
	}
	return finishAgent(ctx, svc, result, action, text, out)
}

func finishAgent(
	ctx context.Context,
	svc service.Memories,
	result agentResult,
	action, text string,
	out io.Writer,
) error {
	if action == correct {
		return errors.New("no matching project memory")
	}
	if action == remember {
		note, saveErr := svc.Add(ctx, models.Scope{Project: result.Project}, text)
		if saveErr != nil {
			return saveErr
		}
		result.Status = statusSaved
		result.Notes = append(result.Notes, agentNote{ID: note.ID, Revision: note.Revision, Source: note.Source.Tool})
	}
	return writeJSON(out, result)
}

func correctMemory(ctx context.Context, svc service.Memories, n models.Memory, rev, text string, out io.Writer) error {
	revision, err := strconv.ParseInt(rev, 10, 64)
	if err != nil || revision != n.Revision {
		return errors.New("revision conflict, review both versions")
	}
	saved, err := svc.Update(ctx, n.ID, revision, text)
	if err != nil {
		return err
	}
	return writeJSON(
		out,
		agentResult{
			n.Scope.Project,
			"updated",
			[]agentNote{{ID: saved.ID, Revision: saved.Revision, Source: saved.Source.Tool}},
		},
	)
}
