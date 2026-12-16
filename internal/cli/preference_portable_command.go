package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/pkg/service"
)

const portableList = "portable"

func addPreferenceTransfers(group *cobra.Command, out, diagnostics io.Writer, open OpenStore) {
	for _, op := range []struct{ use, help string }{
		{portableList, "List inactive copies and keys for this project"},
		{"export ID REVISION", "Preview saving one inactive preference in the library"},
		{"restore KEY", "Preview restoring a private suggestion without recipients"},
		{"revoke KEY", "Preview removing one portable copy without changing local rules"},
	} {
		words := strings.Fields(op.use)
		action := words[0]
		sub := &cobra.Command{Use: op.use, Short: op.help, Args: cobra.ExactArgs(len(words) - 1)}
		var approval string
		if action != portableList {
			sub.Flags().StringVar(&approval, "approve", "", "apply only the preview matching this code")
		}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			if err := transferPreference(cmd.Context(), open, out, action, args, approval); err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
}

func transferPreference(
	ctx context.Context,
	open OpenStore,
	out io.Writer,
	action string,
	args []string,
	approval string,
) error {
	r, err := ProjectPreferences(ctx, open)
	if err != nil {
		return err
	}
	p, err := r.Portable(ctx)
	if err != nil {
		return err
	}
	if action == portableList {
		type item struct {
			service.PortablePreference

			Key string `json:"key"`
		}
		rows := make([]item, 0, len(p.file.Rules))
		for _, rule := range p.file.Rules {
			rows = append(rows, item{PortablePreference: rule, Key: rule.Key(r.Project)})
		}
		return writeJSON(out, struct {
			Project string `json:"project"`
			Items   []item `json:"items"`
		}{r.Project, rows})
	}
	t, err := p.transfer(action, args)
	if err != nil {
		return err
	}
	if approval == "" {
		_, err = fmt.Fprintln(out, t.Details()+"\nPreview only. Repeat with --approve "+t.approval())
		return err
	}
	if approval != t.approval() {
		return errors.New(reviewPreferences)
	}
	if err = t.Apply(ctx, open); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, t.Outcome())
	return err
}

// Outcome describes the effect of a completed transfer.
func (t PreferenceTransfer) Outcome() string {
	switch t.action {
	case cmdRestore:
		return "Saved for review · No recipients"
	case revokeRule:
		return "Portable copy removed · Local preferences unchanged"
	default:
		return "Inactive copy saved · Local preferences unchanged"
	}
}
