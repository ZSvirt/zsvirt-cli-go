package command

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/command/sandbox"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/config"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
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
		case "name":
			if cmd.Annotations["name-output"] != "" || cmd.Annotations["vm-action"] != "" {
				break
			}
			return output.Failure(output.Usage, "Expected --output table, text, json or yaml.")
		case "wide":
			if cmd.Annotations["vm-action"] == "" {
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
		case "version", "sandbox", "help", "completion", "bash", "zsh", "fish", "powershell", executableName:
			return nil
		}
		if cmd.Parent() != nil && (cmd.Parent().Name() == "skill" || cmd.Parent().Name() == "sandbox") {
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
		opts.getCommand(), opts.describeCommand(), opts.instanceCommand(), opts.waitCommand(), opts.updateCommand(), opts.createCommand(),
		opts.instanceActionGroup("delete", "Delete resources according to server policy", "Delete", "Stopped", "Destroyed"),
		opts.instanceActionGroup("expunge", "Permanently remove deleted resources", "Expunge", "Destroyed", ""),
		opts.volumeCommand(), opts.monitorCommand(), opts.snapshotCommand(), opts.longJobCommand(), opts.zqlCommand(),
		opts.portGroupCommand("port-group"), opts.portGroupCommand("l3-network"),
		opts.serviceBindingCommand("eip", management.EIPs, "eips"), opts.serviceBindingCommand("port-forwarding", management.PortForwardingRules, "pf"),
		opts.securityGroupCommand(), opts.loadBalancerCommand(), opts.vSwitchCommand("vswitch"), opts.vSwitchCommand("l2-network"),
		opts.skillCommand(), sandbox.New(), opts.globalConfigCommand(),
		opts.roleCommand(),
		opts.imageCommand(),
		opts.storageCommand(primaryStorage), opts.storageCommand(backupStorage),
		opts.hostCommand(),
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

// Register flags used to locate the subcommand when options precede it.
// The leaf still owns the flags it supports, including the write preview.
func addActionPreviewFlags(group *cobra.Command) {
	group.Flags().Bool("dry-run", false, "Preview the action without writing")
	group.Flags().StringSlice("fields", nil, "Select columns in table output")
}

func addResourceMutationFlags(group *cobra.Command) {
	group.Flags().Bool("dry-run", false, "Preview the action without writing")
	// The pinned reference accepts this option without changing its output.
	group.PersistentFlags().BoolP("verbose", "v", false, "Accept the reference CLI verbose flag for script compatibility")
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
