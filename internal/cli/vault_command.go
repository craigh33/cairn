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
	notes               []string
	project             string
	here, agents, apply bool
}

func vaultCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "vault", Short: "Optionally connect a read-only Obsidian folder"}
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
	disconnect = &cobra.Command{Use: "disconnect [--apply]", Short: DisconnectVault, Args: cobra.NoArgs, RunE: run}
	for _, cmd := range []*cobra.Command{connect, disconnect} {
		cmd.Flags().BoolVar(&o.apply, "apply", false, "confirm the change")
	}
	status = &cobra.Command{Use: "status", Short: "Check selection and access", Args: cobra.NoArgs, RunE: run}
	group.AddCommand(connect, disconnect, status)
	return group
}

const vaultPreview = "\nPreview only. Repeat with --apply to confirm."

func (o vaultOptions) connect(ctx context.Context, dir string, p VaultPlan, open OpenStore) (string, error) {
	p, err := p.Browse(ctx, dir)
	if err != nil {
		return "", err
	}
	if !o.apply && len(p.Files) == 0 {
		return p.Details() + vaultPreview, nil
	}
	p, err = p.Select(o.notes, o.project, o.here, o.agents)
	if err != nil {
		return "", err
	}
	if !o.apply {
		msg := p.Details() + "\nRefresh these paths on launch and sync."
		if p.Connected() {
			msg += "\nReplaces the current connection. Previous private copies remain."
		}
		return msg + vaultPreview, nil
	}
	report, err := p.Apply(ctx, open)
	return "Obsidian connected · " + report.Summary(), err
}
