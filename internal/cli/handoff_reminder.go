package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/muesli/cancelreader"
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
	return w.reminderTokenContext(context.Background(), prefs, tool)
}

func (w Workspace) reminderTokenContext(ctx context.Context, prefs config.Settings, tool string) string {
	if ctx.Err() != nil || tool != claudeTool && tool != codexTool {
		return ""
	}
	raw, ok, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(w.startupFile(tool)+endSuffix, setupFileLimit)
	if err != nil || !ok {
		return ""
	}
	owner, token, found := strings.Cut(string(raw), " ")
	if !found || uuid.Validate(token) != nil || !w.hasStartupContext(ctx, prefs, tool, false) {
		return ""
	}
	grant, err := w.grantContext(ctx, prefs)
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
	w, err := currentProjectContext(ctx, prefs, "")
	if err != nil {
		return false
	}
	for _, tool := range []string{claudeTool, codexTool} {
		token := w.reminderTokenContext(ctx, prefs, tool)
		if token == "" || w.checkGrantContext(ctx, prefs) != nil {
			continue
		}
		key, err := HandoffKey(ctx)
		if err != nil || key == "" {
			return false
		}
		raw, _, err := filesystem.NewPlan(prefs.PrivateDir).ReadLimit(reminderName(key, tool), setupFileLimit)
		owner, event, _ := strings.Cut(string(raw), " ")
		if err == nil && owner == token && uuid.Validate(event) == nil {
			return true
		}
	}
	return false
}

// DismissHandoffReminder clears only the session ends in the reviewed branch snapshot.
func DismissHandoffReminder(ctx context.Context, prefs config.Settings, view BranchHandoff) error {
	key := view.Key()
	if key == "" {
		return errors.New("checkout changed, reopen the handoff")
	}
	if err := view.target.check(ctx, true); err != nil {
		return err
	}
	pending, err := pendingHandoffReminders(prefs, key)
	if err != nil || digestJSON(pending) != view.reminders {
		return errors.New("reminders changed, reopen the handoff")
	}
	return consumeHandoffReminder(prefs, key, pending)
}

func pendingHandoffReminders(prefs config.Settings, key string) (map[string][]byte, error) {
	pending := map[string][]byte{}
	if key == "" {
		return pending, nil
	}
	files := filesystem.NewPlan(prefs.PrivateDir)
	for _, tool := range []string{claudeTool, codexTool} {
		name := reminderName(key, tool)
		raw, found, err := files.ReadLimit(name, setupFileLimit)
		if err != nil {
			return nil, err
		}
		if found && string(raw) != offDefault {
			pending[name] = raw
		}
	}
	return pending, nil
}

func consumeHandoffReminder(prefs config.Settings, key string, pending map[string][]byte) error {
	if len(pending) == 0 {
		return nil
	}
	lock, err := filesystem.TryLock(prefs.PrivateDir, reminderLock)
	if err != nil {
		return err
	}
	defer lock.Close()
	current, err := pendingHandoffReminders(prefs, key)
	if err != nil || !maps.EqualFunc(current, pending, bytes.Equal) {
		return errors.New("reminders changed, reopen the handoff")
	}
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
		input := cmd.InOrStdin()
		// Inherited Unix pipes can reject SetReadDeadline. Interrupt the wait
		// without leaving a goroutine reading from the next session.
		file, isFile := input.(*os.File)
		closer, canClose := input.(io.Closer)
		switch {
		case isFile && runtime.GOOS != "windows":
			info, err := file.Stat()
			if err != nil {
				return
			}
			if info.Mode().IsRegular() {
				break
			}
			reader, err := cancelreader.NewReader(file)
			if err != nil {
				return
			}
			defer reader.Close()
			stop := context.AfterFunc(ctx, func() { reader.Cancel() })
			defer stop()
			input = reader
		case canClose:
			stop := context.AfterFunc(ctx, func() { _ = closer.Close() })
			defer stop()
		}
		recordSessionEnd(ctx, args[0], input)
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
	prefs, w, err := reviewProjectContext(ctx)
	if err != nil {
		return
	}
	token := w.reminderTokenContext(ctx, prefs, tool)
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
	if err != nil || w.reminderTokenContext(ctx, prefs, tool) != token || ctx.Err() != nil {
		return
	}
	marker := []byte(token + " " + uuid.NewString())
	if err = filesystem.ReplacePrivate(prefs.PrivateDir, name, marker, prior); err != nil {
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
	prefs, w, err := reviewProjectContext(cmd.Context())
	if err != nil {
		return err
	}
	w.Tool = tool
	enabled := action == "on"
	if enabled && !w.hasStartupContext(cmd.Context(), prefs, tool, false) {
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
	captureOn := w.hasStartupContext(cmd.Context(), prefs, tool, true)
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
	case w.reminderTokenContext(cmd.Context(), prefs, tool) == "":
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
