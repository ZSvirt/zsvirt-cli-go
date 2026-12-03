package command

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const longJobColumns = "name uuid state jobName targetResourceUuid parentUuid executeTime description"

type longJobActionResult struct {
	Operation string               `json:"operation" yaml:"operation"`
	UUID      string               `json:"uuid,omitempty" yaml:"uuid,omitempty"`
	Selector  string               `json:"selector,omitempty" yaml:"selector,omitempty"`
	Status    string               `json:"status" yaml:"status"`
	Outcome   string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	State     string               `json:"state,omitempty" yaml:"state,omitempty"`
	Job       management.Inventory `json:"job,omitempty" yaml:"job,omitempty"`
}

func (o *options) longJobCommand() *cobra.Command {
	root := &cobra.Command{Use: "job", Short: "Manage background jobs"}
	root.Flags().Bool("dry-run", false, "Preview without contacting the server")
	root.AddCommand(o.longJobAction("resume", "Resume a Suspended background job", "Suspended"),
		o.longJobAction("clean", "Clean a Canceling background job", "Canceling"))
	return root
}

func (o *options) longJobAction(operation, short, before string) *cobra.Command {
	cmd := &cobra.Command{Use: operation + " <name-or-uuid>", Short: short, Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	dryRun := flags.Bool("dry-run", false, "Preview without contacting the server")
	yes := flags.BoolP("yes", "y", false, "Confirm the long job action")
	exact := flags.Bool("uuid-only", false, "Require exact UUID without name fallback")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, API job and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		selector := args[0]
		isID := management.IsUUID(selector)
		if *timeout <= 0 || strings.TrimSpace(selector) == "" || *exact && !isID {
			return output.Failure(output.Usage, "Expected a valid long job target and a positive deadline.")
		}
		result := longJobActionResult{Operation: operation, Status: "skipped"}
		if isID {
			result.UUID = selector
		} else {
			result.Selector = selector
		}
		if *dryRun {
			return o.printLongJobAction(cmd, result)
		}
		if err := o.requireConfirmation(cmd, "long job "+operation, false, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, false)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		row, err := client.Resolve(ctx, management.LongJobs, selector, *exact)
		if err != nil {
			return err
		}
		result.UUID, result.State = row.Text("uuid"), row.Text("state")
		if result.State != before {
			return output.Failure(output.Conflict, "Long job "+operation+" requires the "+before+" state.")
		}
		if !*yes {
			confirmed, err := confirmResourceAction(ctx, cmd, operation+" long job", contextName, result.UUID)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printLongJobAction(cmd, result)
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := client.ChangeLongJob(ctx, operation, result.UUID)
		if err != nil {
			result.Status = "failed"
			if outcome.Unknown {
				result.Outcome = "unknown"
			}
			if o.format == "json" || o.format == "yaml" {
				if printErr := o.printLongJobAction(cmd, result); printErr != nil {
					return printErr
				}
			}
			return err
		}
		result.State, result.Status = outcome.Inventory.Text("state"), "succeeded"
		result.Job = simpleListRow(outcome.Inventory, management.LongJobs, strings.Fields(longJobColumns))
		return o.printLongJobAction(cmd, result)
	}
	return cmd
}

func (o *options) printLongJobAction(cmd *cobra.Command, result longJobActionResult) error {
	return o.print(cmd, result, func(w io.Writer) error { return output.YAML(w, result) })
}
