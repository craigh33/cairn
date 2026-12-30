package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/internal/repository"
	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

const skillRecall = "recall"
const skillRefresh = "refresh"

func skillCommand(open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "skill", Short: "Review and use the optional Cairn command"}
	var write, apply, disable bool
	enable := &cobra.Command{Use: "enable PROVIDER", Args: cobra.ExactArgs(1)}
	enable.Flags().BoolVar(&write, "write", false, "allow saving personal decisions")
	enable.Flags().BoolVar(&apply, "apply", false, "install the reviewed command")
	enable.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		p, err := PrepareCommandSkill(cmd.Context(), prefs, open, args[0], write)
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if apply {
			if err = p.Apply(cmd.Context(), open); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "Enabled. Start a new session and check the command list.")
		} else {
			_, err = fmt.Fprintln(cmd.OutOrStdout(), p.Summary()+"\nPreview only. Add --apply to install.")
		}
		return err
	}
	off := &cobra.Command{Use: "disable PROVIDER", Args: cobra.ExactArgs(1)}
	off.Flags().BoolVar(&disable, "apply", false, "revoke command access")
	off.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if !disable {
			_, err = fmt.Fprintln(
				cmd.OutOrStdout(),
				"Preview only. Add --apply to revoke command access. Files stay in place.",
			)
			return err
		}
		if err = DisableCommandSkill(cmd.Context(), prefs, args[0]); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	group.AddCommand(enable, off, removeSkillCommand())
	addSkillActions(group, open)
	return group
}

func removeSkillCommand() *cobra.Command {
	var remove bool
	uninstall := &cobra.Command{Use: "remove PROVIDER", Args: cobra.ExactArgs(1)}
	uninstall.Flags().BoolVar(&remove, "apply", false, "revoke access and remove verified command files")
	uninstall.RunE = func(cmd *cobra.Command, args []string) error {
		prefs, err := config.ReadSettings("")
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		p, err := PrepareCommandRemoval(prefs, args[0])
		if err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		if !remove {
			_, err = fmt.Fprintln(cmd.OutOrStdout(), p.Summary()+"\nPreview only. Add --apply to revoke and remove.")
			return err
		}
		if err = p.Apply(cmd.Context()); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), "Command removed. Startup delivery stays unchanged.")
		return err
	}
	return uninstall
}

func addSkillActions(group *cobra.Command, open OpenStore) {
	for _, use := range []string{cmdStatus + " PROVIDER", remember + " PROVIDER TEXT", skillRecall + " PROVIDER QUERY", skillRefresh + " PROVIDER"} {
		var project string
		words := strings.Fields(use)
		cmd := &cobra.Command{Use: use, Args: cobra.ExactArgs(len(words) - 1)}
		if len(words) == 3 {
			cmd.Flags().StringVar(&project, "project", "", "use the explicitly approved checkout")
		}
		cmd.RunE = func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("project") && !models.ValidName(project) {
				return errors.New("choose a project name")
			}
			if err := runSkill(
				cmd.Context(),
				open,
				cmd.OutOrStdout(),
				words[0],
				args[0],
				project,
				args[len(args)-1],
			); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		}
		group.AddCommand(cmd)
	}
}

func runSkill(ctx context.Context, open OpenStore, out io.Writer, action, tool, project, text string) error {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return err
	}
	saved, prior, err := savedAccess(prefs)
	if err != nil {
		return err
	}
	a, err := saved.currentAccess(prefs)
	if err != nil {
		return err
	}
	enabled, write := a.commandStatus(tool)
	if action == cmdStatus {
		personal, granted := saved.Skills[tool]
		return writeJSON(out, map[string]bool{
			"enabled": enabled, "personal_write": write,
			"saved_grant": granted, "saved_personal_write": personal,
		})
	}
	if !enabled {
		return errors.New("review the optional command for this agent first")
	}
	if err = verifySkillStore(ctx, prefs, open, a.Store); err != nil {
		return err
	}
	if action == skillRefresh {
		report, syncErr := syncMemories(ctx, prefs, open, nil, true, false)
		if syncErr != nil {
			return syncErr
		}
		return writeJSON(out, report)
	}
	text = strings.TrimSpace(text)
	if text == "" || service.Sensitive(models.File{Data: []byte(text)}) {
		return errors.New("use a short decision without sensitive text")
	}
	if project != "" {
		if err = checkSkillProject(prefs, tool, project); err != nil {
			return err
		}
	}
	if action == skillRecall {
		return a.recall(ctx, prefs, open, tool, project, text, prior, out)
	}
	if project == "" && !write {
		return errors.New("personal saves require separate permission")
	}
	return a.remember(ctx, prefs, open, tool, project, text, out)
}

func checkSkillProject(prefs config.Settings, tool, project string) error {
	w, err := currentProject(prefs, project)
	if err != nil {
		return err
	}
	setup := projectSetup(prefs, w)
	if !setup.Access || !slices.ContainsFunc(setup.Agents, func(agent AgentSetup) bool {
		return agent.Tool == tool && agent.Skill == fileCurrent
	}) {
		return errors.New("enable this agent for the current project before using --project")
	}
	return nil
}

func (a *providerAccess) recall(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tool, project, query string,
	prior []byte,
	out io.Writer,
) error {
	records, err := a.online(ctx, prefs, open)
	if err != nil {
		return err
	}
	lock, err := filesystem.Lock(ctx, prefs.PrivateDir, deliveryLock)
	if err != nil {
		return err
	}
	defer lock.Close()
	current, raw, err := readAccess(prefs)
	if err != nil || !bytes.Equal(prior, raw) || a.Storage != current.Storage {
		return errors.New("command access changed, retry")
	}
	if a.prune(records) {
		if err = a.save(prefs, raw); err != nil {
			return err
		}
	}
	var local []models.Memory
	for _, n := range records {
		if n.Module == "" {
			local = append(local, n.Note)
		}
	}
	copies := (Workspace{Root: prefs.Config.Root}).PortableCopies(ctx, activeMemories(ctx, prefs, local))
	type result struct {
		agentNote

		Project string `json:"project"`
	}
	matches := []result{}
	for _, n := range records {
		if project != "" && n.Note.Scope.Project != project || n.Module == "" && copies[n.key()] != CopyCurrent ||
			!a.approved(tool, n) {
			continue
		}
		if strings.Contains(strings.ToLower(n.Note.Content), strings.ToLower(query)) {
			matches = append(
				matches,
				result{
					agentNote{ID: n.key(), Revision: n.Note.Revision, Source: n.Note.Source.Tool, Text: n.Note.Content},
					n.Note.Scope.Project,
				},
			)
		}
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return writeJSON(out, matches)
}

func (a *providerAccess) remember(
	ctx context.Context,
	prefs config.Settings,
	open OpenStore,
	tool, project, text string,
	out io.Writer,
) error {
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	store, err := db.StoreID(ctx)
	if err != nil || a.Store != store {
		return errors.New("store changed before saving")
	}
	// Check the grant under the same reservation that guards the transaction.
	guard := db.BeforeWrite
	db.BeforeWrite = func(ctx context.Context, ids ...string) (repository.WriteGuard, error) {
		reservation, blockErr := guard(ctx, ids...)
		if blockErr != nil {
			return repository.WriteGuard{}, blockErr
		}
		enabled, write := CommandSkillStatus(prefs, tool)
		if !enabled || project == "" && !write || project != "" && checkSkillProject(prefs, tool, project) != nil {
			if reservation.Release != nil {
				reservation.Release()
			}
			return repository.WriteGuard{}, errors.New("command access changed before saving")
		}
		return reservation, nil
	}
	result, err := rememberDecision(ctx, db, prefs.Config.Root, tool, models.Scope{Project: project}, text)
	if err != nil {
		return err
	}
	if err = SyncAfterSave(ctx, prefs.Config, db); err != nil {
		return fmt.Errorf("decision recorded locally, retry cairn sync: %w", err)
	}
	return writeJSON(out, result)
}

// A private source agreement and the note share a transaction. Its ID
// survives an edit or deletion and is common to all authorized providers.
func rememberDecision(
	ctx context.Context,
	db *repository.Notes,
	root, tool string,
	scope models.Scope,
	text string,
) (agentResult, error) {
	key := strings.ToLower(strings.Join(strings.Fields(text), " "))
	id := models.StableID("command", scope, key)
	result := agentResult{Project: scope.Project, Status: "already recorded", Notes: []agentNote{}}
	markers, err := KnownRetirements(ctx, db, root)
	if err != nil {
		return result, err
	}
	previous, err := db.SourceHistories(ctx, repository.CommandSource, id)
	if err != nil {
		return result, err
	}
	// On a receiving machine only the portable source knows about a local deletion.
	deleted, err := db.PortableDeletions(ctx, id)
	if err != nil {
		return result, err
	}
	if _, retired := markers[id]; retired || deleted[id].Revision > 0 {
		result.Status = "previously deleted"
		return result, nil
	}
	if len(previous) > 0 {
		return result, nil
	}
	notes, err := db.List(ctx, scope)
	if err != nil {
		return result, err
	}
	for _, n := range notes {
		if n.ID == id || strings.EqualFold(strings.Join(strings.Fields(n.Content), " "), key) {
			return result, nil
		}
	}
	note := models.Memory{Entry: models.Entry{
		ID: id, Scope: scope, Kind: models.Note, Path: scope.Prefix() + "/notes/" + id + ".md",
		Source: models.Origin{Tool: tool, Format: "cairn-command"}, Revision: 1, Updated: time.Now().UTC(),
	}, Content: text}
	if !portableCandidate(note) {
		return result, errors.New("this decision is not eligible for memory sync")
	}
	hash, err := service.Fingerprint(note)
	if err != nil {
		return result, err
	}
	h := repository.History{ID: id, Channel: repository.CommandSource, Root: "command"}
	comparison := service.Comparison{Change: &service.Change{Memory: note}, Next: service.Agreement{Accepted: hash}}
	if err = db.CommitComparison(ctx, h, comparison); err != nil {
		if current, readErr := db.SourceHistories(
			ctx,
			repository.CommandSource,
			id,
		); readErr == nil &&
			len(current) > 0 {
			return result, nil
		}
		return result, err
	}
	result.Status = statusSaved
	result.Notes = append(result.Notes, agentNote{ID: id, Revision: 1, Source: tool})
	return result, nil
}
