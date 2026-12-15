package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

type reviewOptions struct{ choice, approval, movedTo string }

func reviewCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var o reviewOptions
	cmd := &cobra.Command{
		Use:   "review [ID]",
		Short: "Compare selected Obsidian notes and resolve one change",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			msg, err := o.run(cmd.Context(), open, args)
			if err == nil {
				_, err = fmt.Fprintln(out, msg)
			}
			if err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&o.choice, "keep", "", "local, vault, both, unselect or defer")
	cmd.Flags().StringVar(&o.approval, "approve", "", "apply only the exact preview with this approval code")
	cmd.Flags().StringVar(&o.movedTo, "moved-to", "", "review an exact replacement path for a missing note")
	cmd.MarkFlagsMutuallyExclusive("keep", "moved-to")
	return cmd
}

func (o reviewOptions) run(ctx context.Context, open OpenStore, args []string) (string, error) {
	p, err := OpenVault()
	if err != nil {
		return "", err
	}
	list, err := p.Changes(ctx, open)
	if err != nil {
		return "", err
	}
	if len(args) == 0 {
		if o.choice != "" || o.approval != "" || o.movedTo != "" {
			return "", errors.New("choose a memory ID first")
		}
		return reviewSummary(list), nil
	}
	for _, c := range list {
		if c.ID == args[0] {
			return o.review(ctx, open, c)
		}
	}
	return "", errors.New("choose a selected Obsidian memory ID")
}

func reviewSummary(list []VaultChange) string {
	var lines []string
	for _, c := range list {
		if c.State != upToDate {
			lines = append(lines, c.ID+" · "+c.Path+" · "+c.State)
		}
	}
	if len(lines) == 0 {
		return "No pending Obsidian changes"
	}
	return strings.Join(lines, "\n") + "\nPreview with cairn vault review ID --keep local|vault|both|unselect|defer"
}

func (o reviewOptions) review(ctx context.Context, open OpenStore, c VaultChange) (string, error) {
	if o.choice == "" && o.approval == "" && o.movedTo == "" {
		return c.Path + " · " + c.State + "\n" + c.Diff(), nil
	}
	var r VaultResolution
	var err error
	if o.movedTo != "" {
		r, err = c.Relink(ctx, o.movedTo)
	} else {
		r, err = c.Resolve(ctx, open, o.choice)
	}
	if err != nil {
		return "", err
	}
	if o.choice == DeferVault {
		return r.Details(), nil
	}
	if o.approval == "" {
		return r.Details() + "\nPreview only. Repeat with --approve " + r.token, nil
	}
	if o.approval != r.token {
		return "", errors.New(reviewAgain)
	}
	return "Reviewed · " + c.Path, r.Apply(ctx, open)
}
