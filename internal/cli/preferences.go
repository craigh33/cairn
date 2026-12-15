package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
	"github.com/craigh33/cairn/internal/filesystem"
	"github.com/craigh33/cairn/pkg/service"
)

const capture = "capture"

func (w Workspace) hasStartup(prefs config.Settings, tool string, requireCapture bool) bool {
	if !slices.Contains(service.ProjectAgents(), tool) || !slices.Contains(prefs.Portable.Providers, tool) {
		return false
	}
	raw, ok, err := filesystem.NewPlan(prefs.PrivateDir).Read(w.startupFile(tool))
	return err == nil && ok &&
		(bytes.Equal(raw, w.captureData()) || (!requireCapture && bytes.Equal(raw, w.accessData())))
}

func readHook(input io.Reader, event any) bool {
	const maxEvent = 64 * 1024
	data, err := io.ReadAll(io.LimitReader(input, maxEvent+1))
	return err == nil && len(data) <= maxEvent && utf8.Valid(data) && json.Unmarshal(data, event) == nil
}

func submittedPreference(input io.Reader) string {
	var event struct {
		Event  string `json:"hook_event_name"`
		CWD    string `json:"cwd"`
		Prompt string `json:"prompt"`
	}
	if !readHook(input, &event) || event.Event != "UserPromptSubmit" || !sameDirectory(".", event.CWD) {
		return ""
	}
	return service.SuggestedPreference(event.Prompt)
}

func (w Workspace) capturePrompt(
	ctx context.Context,
	prefs config.Settings,
	tool string,
	input io.Reader,
	out io.Writer,
	open OpenStore,
) error {
	if !w.hasStartup(prefs, tool, true) || open == nil {
		return nil
	}
	text := submittedPreference(input)
	if text == "" {
		return nil
	}
	changed, err := w.saveSuggestion(ctx, prefs, tool, text, open)
	if err != nil || !changed {
		return err
	}
	return writeJSON(
		out,
		map[string]string{"systemMessage": "Cairn saved a private suggestion. Press v in Cairn to review it."},
	)
}

func (w Workspace) saveSuggestion(
	ctx context.Context,
	prefs config.Settings,
	tool, text string,
	open OpenStore,
) (bool, error) {
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return false, errors.New("cannot open private preference storage")
	}
	defer db.DB.Close()
	key := w.accessFile()
	rules, err := db.Preferences(ctx, key)
	if err != nil {
		return false, err
	}
	changed, err := rules.Suggest(tool, text)
	if err != nil || !changed {
		return false, err
	}
	return true, db.SavePreferences(ctx, key, rules)
}

// PreferenceReview identifies the exact project and revision displayed for review.
type PreferenceReview struct {
	service.Preferences

	Project   string   `json:"project"`
	Available []string `json:"available"`

	binding string
}

func reviewProject() (config.Settings, Workspace, error) {
	prefs, err := config.ReadSettings("")
	if err != nil {
		return prefs, Workspace{}, err
	}
	w, err := currentProject(prefs, "")
	if err != nil {
		return prefs, w, err
	}
	return prefs, w, w.checkGrant(prefs)
}

func (w Workspace) checkGrant(prefs config.Settings) error {
	if err := checkPrivateState(prefs.PrivateDir); err != nil {
		return err
	}
	raw, found, err := filesystem.NewPlan(prefs.PrivateDir).Read(w.accessFile())
	if err != nil || !found || !bytes.Equal(raw, w.accessData()) || prefs.Machine.Repository != w.Repo ||
		prefs.Machine.Project != w.Project {
		return errors.New("enable project access in Switch agent first")
	}
	return nil
}

// ProjectPreferences returns the current checkout's suggestions and active rules.
func ProjectPreferences(ctx context.Context, open OpenStore) (PreferenceReview, error) {
	prefs, w, err := reviewProject()
	if err != nil {
		return PreferenceReview{}, err
	}
	if open == nil {
		return PreferenceReview{}, errors.New("private storage unavailable")
	}
	prefs.Config.ReadOnly = true
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return PreferenceReview{}, err
	}
	defer db.DB.Close()
	p, err := db.Preferences(ctx, w.accessFile())
	r := PreferenceReview{Project: w.Project, Preferences: p, binding: w.accessFile(), Available: []string{}}
	for _, tool := range service.ProjectAgents() {
		if w.hasStartup(prefs, tool, false) {
			r.Available = append(r.Available, tool)
		}
	}
	return r, err
}

// Decide rechecks the binding and revision before applying one user decision.
func (r PreferenceReview) Decide(ctx context.Context, open OpenStore, id, action, value string) error {
	prefs, w, err := reviewProject()
	if err != nil {
		return err
	}
	if open == nil {
		return errors.New("private storage unavailable")
	}
	if w.accessFile() != r.binding {
		return errors.New("checkout changed, reopen preferences")
	}
	if action == "approve" {
		for tool := range strings.SplitSeq(value, ",") {
			if !w.hasStartup(prefs, tool, false) {
				return errors.New("enable startup for each receiving agent first")
			}
		}
	}
	db, err := open(ctx, prefs.Config)
	if err != nil {
		return err
	}
	defer db.DB.Close()
	rules, err := db.Preferences(ctx, r.binding)
	if err != nil {
		return err
	}
	if rules.Revision != r.Revision {
		return errors.New("preferences changed, review the latest list")
	}
	if err = rules.Review(id, action, value); err != nil {
		return err
	}
	return db.SavePreferences(ctx, r.binding, rules)
}

func preferenceCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{
		Use:   "preferences",
		Short: "Review suggested project preferences and choose receiving agents",
	}
	for _, use := range []string{"list", "approve ID REVISION TARGETS", "edit ID REVISION TEXT", "remove ID REVISION"} {
		words := strings.Fields(use)
		sub := &cobra.Command{Use: use, Args: cobra.ExactArgs(len(words) - 1)}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			err := decidePreference(cmd.Context(), open, words[0], args, out)
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	return group
}

func decidePreference(ctx context.Context, open OpenStore, action string, args []string, out io.Writer) error {
	r, err := ProjectPreferences(ctx, open)
	if err != nil {
		return err
	}
	if action == cmdList {
		return writeJSON(out, r)
	}
	rev, err := strconv.ParseInt(args[1], 10, 64)
	if err != nil || rev != r.Revision {
		return errors.New("review the revision from cairn preferences list")
	}
	var value string
	if len(args) > 2 {
		value = args[2]
	}
	return r.Decide(ctx, open, args[0], action, value)
}
