package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/models"
)

const (
	endSuffix    = ".end"
	reminderLock = "handoff-reminder.lock"
	endTimeout   = 700 * time.Millisecond
)

func (w Workspace) reminderToken(prefs config.Settings, tool string) string {
	if tool != claudeTool && tool != codexTool {
		return ""
	}
	raw, ok, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.startupFile(tool)+endSuffix, setupFileLimit)
	if err != nil || !ok {
		return ""
	}
	owner, token, found := strings.Cut(string(raw), " ")
	if !found || uuid.Validate(token) != nil || !w.hasStartup(prefs, tool, false) {
		return ""
	}
	grant, err := w.grant(prefs)
	if err != nil || owner != digestJSON([]any{grant.access, tool}) {
		return ""
	}
	return token
}

func reminderName(key, tool string) string {
	return "handoff-" + digestJSON([2]string{key, tool}) + ".pending"
}

// HandoffReminder reports a consented session end in the active checkout and branch.
func HandoffReminder(ctx context.Context, prefs config.Settings) bool {
	w, err := currentProject(prefs, "")
	if err != nil {
		return false
	}
	for _, tool := range []string{claudeTool, codexTool} {
		token := w.reminderToken(prefs, tool)
		if token == "" || w.checkGrant(prefs) != nil {
			continue
		}
		key, err := HandoffKey(ctx)
		if err != nil || key == "" {
			return false
		}
		raw, _, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(reminderName(key, tool), setupFileLimit)
		if err == nil && string(raw) == token {
			return true
		}
	}
	return false
}

// DismissHandoffReminder ignores the reminder for the branch the user reviewed.
func DismissHandoffReminder(ctx context.Context, prefs config.Settings, key string) error {
	current, err := HandoffKey(ctx)
	if err != nil || key == "" || key != current {
		return errors.New("checkout changed, reopen the handoff")
	}
	return consumeHandoffReminder(prefs, key)
}

func consumeHandoffReminder(prefs config.Settings, key string) error {
	if key == "" {
		return nil
	}
	files := filesystem.NewPlan(prefs.PrivateDir)
	pending := map[string][]byte{}
	for _, tool := range []string{claudeTool, codexTool} {
		name := reminderName(key, tool)
		raw, found, err := files.ReadLimit(name, setupFileLimit)
		if err != nil {
			return err
		}
		if found && string(raw) != offDefault {
			pending[name] = raw
		}
	}
	if len(pending) == 0 {
		return nil
	}
	lock, err := filesystem.TryLock(prefs.PrivateDir, reminderLock)
	if err != nil {
		return err
	}
	defer lock.Close()
	for name, raw := range pending {
		if err = filesystem.ReplacePrivate(prefs.PrivateDir, name, []byte(offDefault), raw); err != nil {
			return err
		}
	}
	return nil
}

func sessionEndCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "session-end PROVIDER",
		Short: "Record an approved branch reminder",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Run = func(cmd *cobra.Command, args []string) {
		ctx, cancel := context.WithTimeout(cmd.Context(), endTimeout)
		defer cancel()
		recordSessionEnd(ctx, args[0], cmd.InOrStdin())
	}
	return cmd
}

func recordSessionEnd(ctx context.Context, tool string, input io.Reader) {
	var event struct {
		Name string `json:"hook_event_name"`
		CWD  string `json:"cwd"`
	}
	if !readHook(input, &event) || event.Name != "SessionEnd" || !sameDirectory(".", event.CWD) {
		return
	}
	prefs, w, err := reviewProject()
	if err != nil {
		return
	}
	token := w.reminderToken(prefs, tool)
	if token == "" {
		return
	}
	key, err := HandoffKey(ctx)
	if err != nil || key == "" {
		return
	}
	lock, err := filesystem.TryLock(prefs.PrivateDir, reminderLock)
	if err != nil {
		return
	}
	defer lock.Close()
	name := reminderName(key, tool)
	prior, _, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(name, setupFileLimit)
	if err != nil || string(prior) == token || ctx.Err() != nil || w.reminderToken(prefs, tool) != token {
		return
	}
	if err = filesystem.ReplacePrivate(prefs.PrivateDir, name, []byte(token), prior); err != nil {
		return
	}
}

func handoffCommand() *cobra.Command {
	group := &cobra.Command{Use: "handoff", Short: "Review a branch handoff"}
	var approval string
	cmd := &cobra.Command{
		Use:   "reminders PROVIDER on|off",
		Short: "Review the project session end hook",
		Args:  cobra.ExactArgs(2),
	}
	cmd.Flags().StringVar(&approval, "approve", "", "apply this review")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if err := configureReminder(cmd, args[0], args[1], approval); err != nil {
			return exitError(report(cmd.ErrOrStderr(), err))
		}
		return nil
	}
	group.AddCommand(cmd)
	return group
}

func configureReminder(cmd *cobra.Command, tool, action, approval string) error {
	if !slices.Contains([]string{claudeTool, codexTool}, tool) || !slices.Contains([]string{"on", offDefault}, action) {
		return errors.New("choose claude or codex and on or off")
	}
	prefs, w, err := reviewProject()
	if err != nil {
		return err
	}
	w.Tool = tool
	enabled := action == "on"
	if enabled && !w.hasStartup(prefs, tool, false) {
		return errors.New("approve project startup for this agent first")
	}
	grant, err := w.grantContext(cmd.Context(), prefs)
	if err != nil {
		return err
	}
	p, err := w.startUpdates()
	if err != nil {
		return err
	}
	if err = p.plan.BindRoot(); err != nil {
		return err
	}
	defer p.plan.Release()
	captureOn := w.hasStartup(prefs, tool, true)
	hook := hookFile(tool, captureOn, enabled)
	old, _, err := p.plan.ReadLimit(hook.Path, setupFileLimit)
	managed := err == nil && (bytes.Equal(old, hook.Data) || bytes.Equal(old, hookFile(tool, captureOn, !enabled).Data))
	switch {
	case managed:
		if err = p.plan.Add(hook, old); err != nil {
			return err
		}
	case enabled:
		return errors.New("restore the approved startup hook first, custom files stay untouched")
	}
	name := w.startupFile(tool) + endSuffix
	prior, _, err := p.receipts.ReadLimit(name, setupFileLimit)
	if err != nil {
		return err
	}
	code := digestJSON([]any{grant.access, tool, action, old, hook.Data, prior, managed})[:16]
	data, detail := prior, "Offer a private reminder after this agent exits. No transcript is read and no handoff is saved."
	switch {
	case !enabled:
		data, detail = []byte(offDefault), "Revoke reminders. Leave edited project files untouched."
	case w.reminderToken(prefs, tool) == "":
		data = []byte(digestJSON([]any{grant.access, tool}) + " " + uuid.NewString())
	}
	if approval == "" {
		_, err = fmt.Fprintf(
			cmd.OutOrStdout(),
			"%s · %s · reminders %s\n%s\n%s · SessionEnd · cairn agent session-end %s\nRepeat with --approve %s\n",
			w.Project,
			tool,
			action,
			detail,
			hook.Path,
			tool,
			code,
		)
		return err
	}
	if approval != code {
		return errors.New("reminder settings changed, review again")
	}
	if err = p.receipts.Add(models.File{Path: name, Data: data}, prior); err != nil {
		return err
	}
	if err = p.plan.ApplyWithReceipts(filepath.Join(p.prefs.PrivateDir, "backups"), p.receipts); err != nil {
		return err
	}
	_, err = fmt.Fprintln(cmd.OutOrStdout(), "Session end reminders", action)
	return err
}
