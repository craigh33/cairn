package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/pkg/models"
	"github.com/craigh33/cairn/pkg/service"
)

type threadOptions struct {
	action, positions, output, approval string
	json                                bool
}

func threadCommand(open OpenStore) *cobra.Command {
	group := &cobra.Command{Use: "thread", Short: "Review private project discussions"}
	group.AddCommand(threadImportCommand(open), threadResumeCommand(open), threadReplyCommand(open))
	for _, item := range []struct{ action, help string }{
		{cmdList, "List private discussions for this project"},
		{cmdSearch, "Find a title or message using a phrase on standard input"},
		{cmdShow, "Read all or selected turns with speaker and source"},
		{threadRename, "Review a new title from standard input"},
		{threadOpen, "Mark selected turns as open questions"},
		{threadResolve, "Resolve selected open questions"},
		{threadExport, "Review a private JSON copy of all or selected turns"},
		{threadRedact, "Remove the text of selected turns"},
		{threadPromote, "Review one decision as a separate project memory"},
		{cmdDelete, "Review deletion of the whole discussion"},
	} {
		action := item.action
		o := threadOptions{action: action}
		c := &cobra.Command{Use: action + " ID", Short: item.help, Args: cobra.ExactArgs(1)}
		f := c.Flags()
		f.BoolVar(&o.json, "json", false, "write JSON")
		if action == cmdSearch || action == cmdList {
			c.Use = action
			c.Args = cobra.NoArgs
		}
		if action == threadExport {
			f.StringVar(&o.output, "output", "", "new private .json file outside the repository")
		}
		if action != cmdList && action != cmdSearch && action != cmdShow {
			f.StringVar(&o.approval, "approve", "", "approval from this exact review")
		}
		switch action {
		case cmdShow, threadOpen, threadResolve, threadRedact, threadExport, threadPromote:
			f.StringVar(&o.positions, "turns", "", "turn numbers in order, e.g. 1,3-5")
		}
		c.RunE = func(cmd *cobra.Command, args []string) error {
			if err := o.run(cmd, open, args); err != nil {
				return exitError(report(cmd.ErrOrStderr(), err))
			}
			return nil
		}
		group.AddCommand(c)
	}
	return group
}

func (o threadOptions) run(cmd *cobra.Command, open OpenStore, args []string) error {
	if cmd.Flags().Changed("turns") && o.positions == "" || cmd.Flags().Changed("approve") && o.approval == "" {
		return errors.New("supply a value for every discussion option")
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	value := o.output
	if o.action == cmdSearch || o.action == threadRename {
		const limit = 4096
		raw, err := io.ReadAll(io.LimitReader(cmd.InOrStdin(), limit+1))
		value = strings.TrimSpace(string(raw))
		if err != nil || len(raw) > limit || !utf8.Valid(raw) || value == "" {
			return errors.New("supply up to 4096 bytes of text on standard input")
		}
	}
	if len(args) == 0 {
		return o.list(ctx, open, out, value)
	}
	thread, err := ReadThread(ctx, open, args[0])
	if err != nil {
		return err
	}
	var positions []int
	if o.positions != "" {
		positions, err = service.TurnPositions(o.positions, len(thread.Turns))
		if err != nil {
			return err
		}
	}
	if o.action == cmdShow {
		return o.show(out, thread, positions)
	}
	a := ThreadAction{
		Project: thread.Project, ID: thread.ID, Revision: thread.Revision,
		Action: o.action, Turns: positions, Value: value,
	}
	plan, err := a.Review(ctx, open)
	if err != nil {
		return err
	}
	return o.confirm(ctx, open, out, plan)
}

func (o threadOptions) list(ctx context.Context, open OpenStore, out io.Writer, query string) error {
	_, items, err := ProjectThreads(ctx, open, query)
	if err != nil {
		return err
	}
	if o.json {
		return writeJSON(out, items)
	}
	var b strings.Builder
	for _, item := range items {
		fmt.Fprintf(&b, "%s  %s · %d turns · revision %d\n", item.ID, item.Title, item.Count, item.Revision)
	}
	if len(items) == 0 {
		b.WriteString("No matching discussions in this project.\n")
	}
	_, err = io.WriteString(out, reviewText(b.String()))
	return err
}

func (o threadOptions) show(out io.Writer, t models.Thread, positions []int) error {
	parents := make(map[string]int, len(t.Turns))
	for _, turn := range t.Turns {
		parents[turn.ID] = turn.Position
	}
	if len(positions) > 0 {
		selected := make([]models.Turn, 0, len(positions))
		for _, i := range positions {
			selected = append(selected, t.Turns[i-1])
		}
		t.Turns = selected
	}
	if o.json {
		return writeJSON(out, t)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s · %s · revision %d\n", t.Project, t.Title, t.Revision)
	for _, turn := range t.Turns {
		fmt.Fprintf(&b, "\n%d · %s via %s", turn.Position, turn.Speaker, turn.Origin)
		if turn.SourceID != "" {
			fmt.Fprintf(&b, " · %s", turn.SourceID)
		}
		if turn.SourcePosition > 0 {
			fmt.Fprintf(&b, " · source turn %d", turn.SourcePosition)
		}
		if turn.ParentID != "" {
			fmt.Fprintf(&b, " · reply to %d", parents[turn.ParentID])
		}
		if turn.Open {
			b.WriteString(" · Open question")
		}
		fmt.Fprintf(&b, "\n%s\n", strings.ReplaceAll(turn.Text, "\r\n", "\n"))
	}
	_, err := io.WriteString(out, reviewText(b.String()))
	return err
}

func (o threadOptions) confirm(ctx context.Context, open OpenStore, out io.Writer, p ThreadPlan) error {
	if o.approval == "" {
		if o.json {
			return writeJSON(out, map[string]string{"approval": p.Approval, "summary": p.Summary()})
		}
		_, err := fmt.Fprintf(out, "%s\nRepeat with --approve %s\n", p.Summary(), p.Approval)
		return err
	}
	if p.Approval != o.approval {
		return errors.New("discussion or selection changed, review again")
	}
	if err := p.Apply(ctx, open); err != nil {
		return err
	}
	if o.json {
		return writeJSON(out, map[string]string{"status": "applied", "id": p.request.ID, "action": o.action})
	}
	_, err := fmt.Fprintln(out, "Applied", o.action)
	return err
}
