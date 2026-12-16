package cli

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// DisconnectVault explains the effect of disconnecting, including retained data.
const DisconnectVault = "Stop refreshing Obsidian and revoke vault search. Keep private copies in Memories."

type vaultOptions struct {
	notes                            []string
	project                          string
	here, agents, apply, publishOnly bool
}

func vaultCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "vault", Short: "Connect an optional Obsidian folder or publish a reviewed memory"}
	var o vaultOptions
	var disconnect, status *cobra.Command
	run := func(cmd *cobra.Command, args []string) error {
		p, err := OpenVault()
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		var msg string
		switch cmd {
		case status:
			msg = p.Status(cmd.Context())
			err = cmd.Context().Err()
		case disconnect:
			msg = DisconnectVault + vaultPreview
			if o.apply {
				msg = "Obsidian disconnected. Private copies retained."
				err = p.Disconnect()
			}
		default:
			msg, err = o.connect(cmd.Context(), args[0], p, open)
		}
		if err == nil {
			_, err = fmt.Fprintln(out, msg)
		}
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	connect := &cobra.Command{
		Use:   "connect FOLDER",
		Short: "Review or replace a selection of Obsidian notes",
		Args:  cobra.ExactArgs(1),
		RunE:  run,
	}
	connect.Flags().StringArrayVar(&o.notes, "note", nil, "relative Markdown path (repeat to select several)")
	connect.Flags().StringVar(&o.project, "project", "", "import into a named project")
	connect.Flags().BoolVar(&o.here, "here", false, "use the current Git project")
	connect.Flags().BoolVar(&o.agents, "agents", false, "allow approved agents here to search note bodies")
	connect.MarkFlagsMutuallyExclusive("project", "here")
	connect.Flags().BoolVar(&o.publishOnly, "publish-only", false, "set a destination without scanning or importing")
	connect.MarkFlagsMutuallyExclusive("publish-only", "note")
	connect.MarkFlagsMutuallyExclusive("publish-only", "agents")
	disconnect = &cobra.Command{Use: "disconnect [--apply]", Short: DisconnectVault, Args: cobra.NoArgs, RunE: run}
	for _, cmd := range []*cobra.Command{connect, disconnect} {
		cmd.Flags().BoolVar(&o.apply, "apply", false, "confirm the change")
	}
	status = &cobra.Command{Use: cmdStatus, Short: "Check selection and access", Args: cobra.NoArgs, RunE: run}
	group.AddCommand(
		connect,
		disconnect,
		status,
		publishCommand(out, diagnostics, open),
		reviewCommand(out, diagnostics, open),
	)
	return group
}

const vaultPreview = "\nPreview only. Repeat with --apply to confirm."

func (o vaultOptions) connect(ctx context.Context, dir string, p VaultPlan, open OpenStore) (string, error) {
	var err error
	if o.publishOnly {
		p, err = p.Destination(dir)
		o.notes = []string{}
	} else {
		p, err = p.Browse(ctx, dir)
	}
	if err != nil {
		return "", err
	}
	if !o.publishOnly && !o.apply && len(p.Files) == 0 {
		return p.Details() + vaultPreview, nil
	}
	p, err = p.Select(o.notes, o.project, o.here, o.agents)
	if err != nil {
		return "", err
	}
	if !o.apply {
		msg := p.Details()
		if !o.publishOnly {
			msg += "\nRefresh these paths on launch and sync."
		}
		if p.Connected() {
			msg += "\nReplaces the current connection. Previous private copies remain."
		}
		return msg + vaultPreview, nil
	}
	report, err := p.Apply(ctx, open)
	if o.publishOnly {
		return p.Details(), err
	}
	return "Obsidian connected · " + report.Summary(), err
}

func publishCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var apply bool
	cmd := &cobra.Command{
		Use:   "publish ID",
		Short: "Review one Markdown note for the connected folder",
		Args:  cobra.ExactArgs(1),
	}
	cmd.Flags().BoolVar(&apply, "apply", false, "write this memory to the connected folder")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		p, err := OpenVault()
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		pub, err := p.PreparePublication(cmd.Context(), open, args[0], nil)
		if err != nil {
			return exitError(report(diagnostics, err))
		}
		msg := pub.Details()
		if pub.Changed() {
			if apply {
				if err = pub.Apply(cmd.Context(), open); err != nil {
					return exitError(report(diagnostics, err))
				}
				msg = "Published · " + pub.file.Path
			} else {
				msg += vaultPreview
			}
		}
		if _, err = fmt.Fprintln(out, msg); err != nil {
			return exitError(report(diagnostics, err))
		}
		return nil
	}
	return cmd
}
