package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/craigh33/cairn/internal/config"
)

// Command builds the command tree, preserving existing flag and output contracts.
func Command(
	version string,
	out, diagnostics io.Writer,
	open OpenStore,
	interactive func(context.Context) int,
) *cobra.Command {
	open = GuardDelivery(open)
	root := &cobra.Command{
		Use:           "cairn",
		Short:         "Portable memory for coding agents",
		Version:       version,
		SilenceErrors: true,
		SilenceUsage:  true,
	}
	root.SetVersionTemplate("cairn {{.Version}}\n")
	root.SetOut(out)
	root.SetErr(diagnostics)
	root.SetHelpFunc(func(cmd *cobra.Command, _ []string) {
		if cmd == root {
			_, _ = fmt.Fprint(out, rootHelp(out))
			return
		}
		_ = cmd.Usage()
	})
	root.Args = cobra.NoArgs
	root.RunE = func(cmd *cobra.Command, _ []string) error {
		if interactive != nil {
			return exitError(interactive(cmd.Context()))
		}
		return exitError(Run(nil, version, out, diagnostics))
	}
	for _, name := range []string{"init", cmdMemory, "scan", "import", "inventory", cmdDiff, "apply"} {
		sub := &cobra.Command{Use: name, DisableFlagParsing: true, Short: "Run cairn " + name}
		sub.RunE = func(cmd *cobra.Command, args []string) error {
			return exitError(Execute(cmd.Context(), append([]string{name}, args...), version, out, diagnostics, open))
		}
		if name == cmdMemory {
			sub.ValidArgs = []string{
				"history",
				"add",
				cmdList,
				"health",
				"search",
				"show",
				cmdExpiry,
				cmdArchive,
				"update",
				"delete",
				cmdRetire,
				"backup",
				"restore",
				"pull",
				"push",
			}
		}
		root.AddCommand(sub)
	}
	root.AddCommand(
		sourceCommand(
			open,
		),
		scheduleCommand(open),
		filtersCommand(open),
		configCommand(open),
		repoCommand(open),
		projectCommand(),
		moduleCommand(open),
		teamCommand(open),
		threadCommand(open),
		skillCommand(open),
		settingsCommand(out, diagnostics),
		installCommand(out, diagnostics),
		syncCommand(out, diagnostics, open),
		conflictsCommand(out, diagnostics, open),
		vaultCommand(out, diagnostics, open),
		agentCommand(out, diagnostics, open),
		handoffCommand(),
		preferenceCommand(out, diagnostics, open),
		switchCommand(out, diagnostics, open),
		setupCommand(out, diagnostics, open),
		detectCommand(out, diagnostics),
	)
	return root
}

type statusError int

func (e statusError) Error() string { return "command failed" }
func exitError(code int) error {
	if code == 0 {
		return nil
	}
	return statusError(code)
}

// ExitCode converts Cobra syntax failures and existing command results to process status.
func ExitCode(err error, diagnostics io.Writer) int {
	if err == nil {
		return 0
	}
	if status, ok := errors.AsType[statusError](err); ok {
		return int(status)
	}
	_, _ = fmt.Fprintln(diagnostics, "Invalid arguments. Run cairn --help for usage.")
	return 2
}

func settingsCommand(out, diagnostics io.Writer) *cobra.Command {
	var root string
	var jsonOut bool
	group := &cobra.Command{
		Use:     "settings",
		Short:   "Inspect and save preferences",
		Example: "  cairn settings set theme heather\n  cairn settings set providers codex,claude",
	}
	descriptions := map[string]string{
		"get":   "Show one effective value and its source",
		cmdList: "List keys, values and their sources",
		"set":   "Save a portable or local preference",
		"reset": "Restore the default for one key",
	}
	group.PersistentFlags().StringVar(&root, "root", "", "portable checkout")
	group.PersistentFlags().BoolVar(&jsonOut, "json", false, "output JSON")
	for _, usage := range []string{cmdList, "get KEY", "set KEY VALUE", "reset KEY"} {
		parts := strings.Fields(usage)
		sub := &cobra.Command{Use: usage, Short: descriptions[parts[0]], Args: cobra.ExactArgs(len(parts) - 1)}
		sub.RunE = func(_ *cobra.Command, args []string) error {
			if err := settingsAction(root, parts[0], args, out, jsonOut); err != nil {
				return exitError(report(diagnostics, err))
			}
			return nil
		}
		group.AddCommand(sub)
	}
	return group
}

func settingsAction(root, action string, args []string, out io.Writer, jsonOut bool) error {
	settings, err := config.ReadSettings(root)
	if err != nil {
		return err
	}
	if action == "set" || action == "reset" {
		value := ""
		if len(args) > 1 {
			value = args[1]
		}
		if err = settings.Change(args[0], value); err != nil {
			return err
		}
		if err = settings.Save(args[0]); err != nil {
			return err
		}
		settings, err = config.ReadSettings(root)
		if err != nil {
			return err
		}
	}
	fields := settings.Fields()
	if root != "" {
		for i := range fields {
			if fields[i].Key == config.RootKey {
				fields[i].Source = "--root"
			}
		}
	}
	return printSettings(fields, args, out, jsonOut)
}

func printSettings(fields []config.Field, args []string, out io.Writer, jsonOut bool) error {
	if len(args) == 0 && jsonOut {
		return writeJSON(out, fields)
	}
	for _, f := range fields {
		if len(args) > 0 && f.Key != args[0] {
			continue
		}
		if jsonOut {
			return writeJSON(out, f)
		}
		if _, err := fmt.Fprintf(out, "%-14s %-10s %-15s %s\n", f.Key, f.Scope, f.Source, f.Value); err != nil {
			return errors.New("cannot write settings")
		}
		if len(args) > 0 {
			return nil
		}
	}
	if len(args) > 0 {
		return errors.New("unknown setting")
	}
	return nil
}
