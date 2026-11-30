package command

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/config"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const executableName = "zsvirt"

type options struct {
	format      string
	errorFormat string
	context     string
	store       config.Store
}

func Execute(ctx context.Context, args []string, in io.Reader, stdout, stderr io.Writer, version, commit string) int {
	opts := &options{}
	root := &cobra.Command{
		Use:           executableName,
		Short:         "Manage ZSVirt resources",
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          cobra.NoArgs,
		RunE:          func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	root.SetIn(in)
	root.SetOut(stdout)
	root.SetErr(stderr)
	root.SetArgs(args)
	flags := root.PersistentFlags()
	flags.StringVarP(&opts.format, "output", "o", "table", "Output format (table|json|yaml|text)")
	flags.StringVar(&opts.errorFormat, "error-format", "text", "Error diagnostics on stderr (text|json)")
	flags.StringVar(&opts.context, "context", "", "Use a saved context for this command")
	var showVersion bool
	flags.BoolVar(&showVersion, "version", false, "Show "+executableName+" version")
	printVersion := func(cmd *cobra.Command, _ []string) error {
		data := map[string]string{"version": version, "commit": commit}
		return opts.print(cmd, data, func(w io.Writer) error {
			_, err := fmt.Fprintf(w, "%s version: %s, commit: %s\n", executableName, version, commit)
			return err
		})
	}
	root.PersistentPreRunE = func(cmd *cobra.Command, _ []string) error {
		if opts.errorFormat != "text" && opts.errorFormat != "json" {
			return output.Failure(output.Usage, "Expected --error-format text or json.")
		}
		switch opts.format {
		case "table", "text", "json", "yaml":
		case "wide", "name":
			if cmd.Name() != "start" || cmd.Parent().Name() != "instance" {
				return output.Failure(output.Usage, "Expected --output table, text, json or yaml.")
			}
		default:
			return output.Failure(output.Usage, "Expected --output table, text, json or yaml.")
		}
		if showVersion {
			cmd.RunE = printVersion
			cmd.Run = nil
			return nil
		}
		switch cmd.Name() {
		case "version", "help", "completion", "bash", "zsh", "fish", "powershell", executableName:
			return nil
		}
		store, err := config.DefaultStore()
		if err != nil {
			return err
		}
		opts.store = store
		return nil
	}
	root.AddCommand(
		&cobra.Command{Use: "version", Short: "Show " + executableName + " version", Args: cobra.NoArgs, RunE: printVersion},
		opts.configCommand(), opts.loginCommand(), opts.logoutCommand(), opts.doctorCommand(),
		opts.getCommand(), opts.describeCommand(), opts.instanceCommand(), opts.waitCommand(),
	)
	root.InitDefaultHelpCmd()
	root.InitDefaultCompletionCmd()
	prepareErrors(root)
	_, _, findErr := root.Find(args)
	err := root.ExecuteContext(ctx)
	if err == nil {
		return 0
	}
	if findErr != nil {
		err = output.Failure(output.Usage, "Unknown command. See "+executableName+" --help.")
	}
	return output.Diagnose(err, stderr, opts.errorFormat)
}

func prepareErrors(cmd *cobra.Command) {
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, _ error) error {
		return output.Failure(output.Usage, "Invalid command flags. See the command's --help.")
	})
	if validate := cmd.Args; validate != nil {
		cmd.Args = func(c *cobra.Command, args []string) error {
			if err := validate(c, args); err != nil {
				return output.Failure(output.Usage, "Invalid command arguments. See the command's --help.")
			}
			return nil
		}
	}
	for _, child := range cmd.Commands() {
		prepareErrors(child)
	}
}

func (o *options) print(cmd *cobra.Command, data any, human func(io.Writer) error) error {
	return output.Print(cmd.OutOrStdout(), o.format, data, human)
}

func (o *options) selected() (string, config.Context, error) {
	cfg, err := o.store.Load()
	if err != nil {
		return "", config.Context{}, err
	}
	return cfg.Select(o.context)
}
