package command

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"golang.org/x/term"
)

type startItem struct {
	UUID      string               `json:"uuid" yaml:"uuid"`
	Status    string               `json:"status" yaml:"status"`
	Inventory management.Inventory `json:"inventory,omitempty" yaml:"inventory,omitempty"`
	Error     *output.Diagnostic   `json:"error,omitempty" yaml:"error,omitempty"`
	Outcome   string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
}

func (o *options) instanceCommand() *cobra.Command {
	root := &cobra.Command{Use: "instance", Short: "Manage virtual machine instances"}
	cmd := &cobra.Command{Use: "start <name-or-uuid>", Short: "Start one VM and report its API operation result", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for target lookup, submission and API job polling")
	exact := flags.Bool("uuid-only", false, "Require an exact UUID")
	dryRun := flags.Bool("dry-run", false, "Preview a start without sending a write request")
	yes := flags.BoolP("yes", "y", false, "Confirm starting the selected VM")
	fields := flags.StringSlice("fields", nil, "Select VM columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Request timeout must be positive.")
		}
		if (o.format == "json" || o.format == "yaml") && len(*fields) > 0 {
			return output.Failure(output.Usage, "Structured start output uses a fixed schema.")
		}
		columns, err := selectColumns(*fields, vmColumns)
		if err != nil {
			return err
		}
		if !*dryRun && !*yes {
			in, ok := cmd.InOrStdin().(*os.File)
			if !ok || !term.IsTerminal(int(in.Fd())) || o.errorFormat == "json" {
				return output.Failure(output.Usage, "Non-interactive VM start requires --yes or --dry-run.")
			}
		}
		name, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		vm, err := client.Resolve(ctx, management.Instances, args[0], *exact)
		if err != nil {
			return err
		}
		id, state := vm.Text("uuid"), vm.Text("state")
		if state == "" {
			return output.Failure(output.API, "The VM response omitted its state.")
		}
		item := startItem{UUID: id, Status: "skipped"}
		summary := fmt.Sprintf("VM %s in context %q is %q. Start skipped.", id, name, state)
		switch {
		case *dryRun:
			summary = fmt.Sprintf("Dry run for VM %s in context %q. Current state %q.", id, name, state)
		case strings.EqualFold(state, "Stopped"):
			if !*yes {
				confirmed, err := confirmStart(ctx, cmd, name, id)
				if err != nil {
					return err
				}
				if !confirmed {
					return o.printStart(cmd, item, "Start canceled.", columns)
				}
			}
			if err := contextFailure(ctx); err != nil {
				return err
			}
			outcome, err := client.Start(ctx, id)
			if err != nil {
				item.Status = "failed"
				diagnostic := output.Describe(err)
				item.Error = &diagnostic
				if outcome.Unknown {
					item.Outcome = "unknown"
				}
				if o.format == "json" || o.format == "yaml" {
					if printErr := o.printStart(cmd, item, "", columns); printErr != nil {
						return printErr
					}
				}
				return err
			}
			item.Status, item.Inventory = "succeeded", outcome.Inventory
			summary = fmt.Sprintf("Start operation succeeded for VM %s in context %q. Use wait instance to verify its state.", id, name)
		}
		return o.printStart(cmd, item, summary, columns)
	}
	root.AddCommand(cmd)
	return root
}

func confirmStart(ctx context.Context, cmd *cobra.Command, contextName, id string) (bool, error) {
	if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Start VM %s in context %q? [y/N]: ", id, contextName); err != nil {
		return false, output.Failure(output.Write, "Unable to write the confirmation prompt.")
	}
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		answer <- strings.ToLower(strings.TrimSpace(line))
	}()
	select {
	case <-ctx.Done():
		return false, contextFailure(ctx)
	case choice := <-answer:
		return choice == "yes" || choice == "y", nil
	}
}

func (o *options) printStart(cmd *cobra.Command, item startItem, summary string, fields []string) error {
	data := map[string]any{"operation": "start", "items": []startItem{item}}
	return o.print(cmd, data, func(w io.Writer) error {
		if o.format == "name" {
			_, err := fmt.Fprintln(w, item.UUID)
			return err
		}
		if _, err := fmt.Fprintln(w, summary); err != nil {
			return err
		}
		if item.Inventory == nil {
			return nil
		}
		row, err := listRow(item.Inventory, management.Instances)
		if err != nil {
			return err
		}
		return printRows(w, fields, []management.Inventory{row})
	})
}

type observation struct {
	ResourceType string `json:"resourceType" yaml:"resourceType"`
	UUID         string `json:"uuid" yaml:"uuid"`
	Name         string `json:"name,omitempty" yaml:"name,omitempty"`
	State        string `json:"state,omitempty" yaml:"state,omitempty"`
	Status       string `json:"status,omitempty" yaml:"status,omitempty"`
}

func (o *options) waitCommand() *cobra.Command {
	root := &cobra.Command{Use: "wait", Short: "Wait for a resource state"}
	cmd := &cobra.Command{Use: "instance <name-or-uuid>", Short: "Wait for a VM state", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	target := flags.String("for", "", "Required VM state")
	timeout := flags.Duration("timeout", 10*time.Minute, "Maximum time for lookup and polling")
	interval := flags.Duration("interval", 5*time.Second, "Polling interval")
	exact := flags.Bool("uuid-only", false, "Require an exact UUID")
	progress := flags.Bool("progress", false, "Print state changes to stderr")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		state := strings.TrimSpace(*target)
		if state == "" || *timeout <= 0 || *interval <= 0 {
			return output.Failure(output.Usage, "Wait requires --for and positive timeout and interval values.")
		}
		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		vm, err := client.Resolve(ctx, management.Instances, args[0], *exact)
		if err != nil {
			return waitError(err)
		}
		id := vm.Text("uuid")
		previous := ""
		for {
			actual := vm.Text("state")
			if actual == "" {
				return output.Failure(output.API, "The VM response omitted its state.")
			}
			if *progress && actual != previous {
				if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "instance/%s: state=%q\n", id, actual); err != nil {
					return output.Failure(output.Write, "Unable to write wait progress.")
				}
			}
			if strings.EqualFold(actual, state) {
				value := observation{"instance", id, vm.Text("name"), actual, vm.Text("status")}
				return o.print(cmd, value, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "instance/%s reached %q.\n", id, actual)
					return err
				})
			}
			if strings.EqualFold(actual, "Destroyed") {
				return output.Failure(output.Conflict, "The VM reached Destroyed before the requested state.")
			}
			previous = actual
			timer := time.NewTimer(*interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return waitError(contextFailure(ctx))
			case <-timer.C:
			}
			vm, err = client.Get(ctx, management.Instances, id)
			if err != nil {
				return waitError(err)
			}
		}
	}
	root.AddCommand(cmd)
	return root
}

func contextFailure(ctx context.Context) error {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return output.Failure(output.Timeout, "The request exceeded its deadline.")
	case context.Canceled:
		return output.Failure(output.Canceled, "The request was canceled.")
	}
	return nil
}

func waitError(err error) error {
	value := output.Describe(err)
	if value.Code == output.Timeout {
		value.Message = "Timed out waiting for the VM to reach the requested state."
	}
	return &output.Error{Code: value.Code, Message: value.Message, Phase: "resource"}
}
