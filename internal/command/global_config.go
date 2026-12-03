package command

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type globalConfigResult struct {
	Category string `json:"category" yaml:"category"`
	Name     string `json:"name" yaml:"name"`
	Status   string `json:"status" yaml:"status"`
	Outcome  string `json:"outcome,omitempty" yaml:"outcome,omitempty"`
}

func (o *options) globalConfigCommand() *cobra.Command {
	root := &cobra.Command{Use: "global-config", Short: "Change an exact global configuration key"}
	addActionPreviewFlags(root)
	cmd := &cobra.Command{Use: "set <category.name>", Short: "Set an exact key and verify its value privately", Args: cobra.ExactArgs(1),
		Annotations: map[string]string{"name-output": "true"}}
	flags := cmd.Flags()
	value := flags.String("value", "", "New configuration value")
	stdin := flags.Bool("value-stdin", false, "Read the exact UTF-8 value from stdin")
	preview := flags.Bool("dry-run", false, "Preview the key without writing or printing its value")
	yes := flags.BoolP("yes", "y", false, "Confirm the configuration update")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	flags.StringSlice("fields", nil, "Select configuration key or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, []string{"category", "name"})
		if err != nil {
			return err
		}
		category, name, _ := strings.Cut(args[0], ".")
		if !management.IsGlobalConfigKey(category, name) || *timeout <= 0 || flags.Changed("value") == *stdin {
			return output.Failure(output.Usage, "Provide a category.name key, a positive timeout and exactly one value source.")
		}
		if *stdin && !*preview && !*yes {
			return output.Failure(output.Usage, "--value-stdin requires --yes for a write because stdin carries the value.")
		}
		if err := o.requireConfirmation(cmd, "global configuration update", *preview, *yes); err != nil {
			return err
		}
		proposed := *value
		if *stdin && !*preview {
			proposed, err = readSecret(cmd.InOrStdin())
			if err != nil {
				return output.Failure(output.Usage, "Expected a nonempty UTF-8 configuration value up to 65536 bytes on stdin.")
			}
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		old, err := client.ReadGlobalConfig(ctx, category, name)
		if err != nil {
			return err
		}
		result := globalConfigResult{Category: category, Name: name, Status: "skipped"}
		print := func() error {
			return o.print(cmd, result, func(w io.Writer) error {
				if columns != nil {
					return printActionTable(w, columns, nil, management.Inventory{
						"category": result.Category, "name": result.Name, "operation": "set",
						"operationStatus": result.Status, "outcome": result.Outcome,
					})
				}
				if o.format == "name" {
					_, err := fmt.Fprintf(w, "%s.%s\n", category, name)
					return err
				}
				return output.YAML(w, result)
			})
		}
		current, present := old["value"].(string)
		if *preview || present && current == proposed {
			return print()
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Set global configuration", contextName, args[0], *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return print()
		}
		fresh, err := client.ReadGlobalConfig(ctx, category, name)
		if err != nil {
			return err
		}
		freshValue, hasValue := fresh["value"].(string)
		if present != hasValue || current != freshValue || fresh["id"] != old["id"] {
			return output.Failure(output.Conflict, "The global configuration changed before submission.")
		}
		outcome, err := client.SetGlobalConfig(ctx, category, name, proposed)
		if err != nil {
			if outcome.Unknown && (o.format == "json" || o.format == "yaml") {
				result.Status, result.Outcome = "failed", "unknown"
				if writeErr := print(); writeErr != nil {
					return writeErr
				}
			}
			return err
		}
		result.Status = "succeeded"
		return print()
	}
	root.AddCommand(cmd)
	return root
}
