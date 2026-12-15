package cli

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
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
	scope := models.Scope{Project: w.Project}
	return models.Artifact{Entry: models.Entry{
		ID: models.StableID(w.Tool, scope, dir), Scope: scope, Kind: models.Bundle,
		Path: scope.Prefix() + "/skills/cairn", Source: models.Origin{Tool: w.Tool, Format: "agent-skills"},
		Extensions: map[string]string{"native.path": dir}, Revision: 1, Updated: time.Unix(0, 0).UTC(),
	}, Files: []models.File{{Path: "SKILL.md", Data: []byte(agentSkill)}}}
}

func (w Workspace) accessFile() string {
	return fmt.Sprintf(
		"recall/%s.txt",
		models.StableID(agentName, models.Scope{Project: w.Project}, w.Repo+"\x00"+w.Root),
	)
}

func (w Workspace) accessData() []byte {
	return []byte(w.Project + "\x00" + w.Repo + "\x00" + w.Root)
}

func currentProject(prefs config.Settings, project string) (Workspace, error) {
	w, err := (Workspace{Root: prefs.Config.Root}).AdoptionScope()
	if err != nil || w.Repo == "" {
		return Workspace{}, errors.New("open Cairn inside a Git repository")
	}
	if project != "" {
		if !models.ValidName(project) {
			return Workspace{}, errors.New("choose a valid project name")
		}
		w.Project = project
	} else if prefs.Machine.Repository == w.Repo {
		w.Project = prefs.Machine.Project
	}
	return w, nil
}

func agentCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "agent", Short: "Work only with memories of the approved repository"}
	for _, use := range []string{
		"search QUERY", "remember TEXT", "correct ID REVISION TEXT", "disconnect",
		handoff, "wrap-up REVISION TEXT", "clear-handoff REVISION", "session-start PROVIDER",
	} {
		words := strings.Fields(use)
		sub := &cobra.Command{Use: use, Args: cobra.ExactArgs(len(words) - 1)}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			ctx := cmd.Context()
			if words[0] == sessionStart {
				const timeout = 2 * time.Second
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}
			if err := runAgent(ctx, words[0], args, out, open); err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	return group
}

func runAgent(ctx context.Context, action string, args []string, out io.Writer, open OpenStore) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	w, err := currentProject(prefs, "")
	if err != nil {
		return err
	}
	if err = checkPrivateState(prefs.PrivateDir); err != nil {
		return err
	}
	grants := filesystem.NewPlan(prefs.PrivateDir)
	raw, found, err := grants.Read(w.accessFile())
	if err != nil || !found || string(raw) != string(w.accessData()) || prefs.Machine.Repository != w.Repo ||
		prefs.Machine.Project != w.Project {
		if action == sessionStart {
			return nil
		}
		return errors.New("project memory access is off here, review Switch agent in Cairn")
	}
	if action == "disconnect" {
		if err = w.disableStartup(grants); err != nil {
			return err
		}
		if err = grants.Add(models.File{Path: w.accessFile(), Data: []byte("off")}, raw); err != nil {
			return err
		}
		return applyPlan(grants)
	}
	if !slices.Contains(prefs.Portable.Providers, claudeTool) && !slices.Contains(prefs.Portable.Providers, codexTool) {
		return errors.New("connect Claude or Codex first")
	}
	if open == nil {
		return errors.New("private storage unavailable")
	}
	if action == sessionStart {
		return w.startSession(ctx, prefs, grants, args[0], open, out)
	}
	prefs.Config.ReadOnly = action == cmdSearch || action == handoff
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	switch action {
	case handoff, wrapUp, clearHandoff:
		return w.projectHandoff(ctx, db, action, args, out)
	default:
		return projectMemory(ctx, db, prefs, w, action, args, out)
	}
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
