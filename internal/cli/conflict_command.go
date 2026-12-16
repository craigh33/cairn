package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
)

const changedReview = "memory or source changed, review again"

type conflictOptions struct {
	file                ReviewedInput
	choice, merge, code string
	json                bool
}

func conflictsCommand(out, diagnostics io.Writer, open OpenStore) *cobra.Command {
	var o conflictOptions
	cmd := &cobra.Command{
		Use: "conflicts [KEY]", Short: "Review conflicting memories without changing source files",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := o.run(cmd.Context(), open, out, args); err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&o.file.Path, "file", "", "compare a previously imported Markdown file")
	f.StringVar(&o.file.Tool, "from", "", "original provider of the reviewed file")
	f.StringVar(&o.file.Project, "project", "", "original project of the reviewed file")
	f.StringVar(&o.choice, "keep", "", "mine, incoming or defer")
	f.StringVar(&o.merge, "merge", "", "read a private merged result from a Markdown file")
	f.StringVar(&o.code, "approve", "", "confirm only the exact preview")
	f.BoolVar(&o.json, "json", false, "list redacted conflict summaries")
	cmd.MarkFlagsMutuallyExclusive("keep", "merge")
	return cmd
}

func (o conflictOptions) run(ctx context.Context, open OpenStore, out io.Writer, args []string) error {
	if o.file.Path == "" && (o.file.Tool != "" || o.file.Project != "") {
		return errors.New("use --from and --project with --file")
	}
	list, err := Conflicts(ctx, open, o.file)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		if o.choice != "" || o.merge != "" || o.code != "" {
			return errors.New("select a conflict key first")
		}
		if o.json {
			return writeJSON(out, list)
		}
		_, err = fmt.Fprintln(out, conflictSummary(list))
		return err
	}
	if o.json {
		return errors.New("use --json for the redacted list only")
	}
	for _, m := range list {
		if m.Key == args[0] {
			msg, e := o.review(ctx, open, m)
			if e != nil {
				return e
			}
			_, err = fmt.Fprintln(out, msg)
			return err
		}
	}
	return errors.New("choose a current key from cairn conflicts")
}

func conflictSummary(list []MemoryConflict) string {
	if len(list) == 0 {
		return "No pending memory conflicts"
	}
	var b strings.Builder
	for _, m := range list {
		fmt.Fprintf(&b, "%s · %s · %s · %s\n", m.Key, m.Source, m.ID, m.Reason)
	}
	return b.String() + "Review one with cairn conflicts KEY using the same source flags."
}

func (o conflictOptions) review(ctx context.Context, open OpenStore, m MemoryConflict) (string, error) {
	var merged string
	if o.merge != "" {
		items, err := (Workspace{}).ReviewedFile(o.merge)
		if err != nil {
			return "", err
		}
		merged = string(items[0].Files[0].Data)
		o.choice = mergeChoice
	}
	if o.choice == "" && o.code == "" {
		return m.Details(), nil
	}
	if o.choice == "defer" && o.code == "" {
		return "Deferred. Both versions remain unchanged.", nil
	}
	d, err := m.Decide(o.choice, merged)
	if err != nil {
		return "", err
	}
	if o.code == "" {
		return d.Details() + "\nPreview only. Repeat with --approve " + d.code, nil
	}
	if d.code != o.code {
		return "", errors.New(changedReview)
	}
	return "Reviewed privately · " + m.ID, d.Apply(ctx, open)
}
