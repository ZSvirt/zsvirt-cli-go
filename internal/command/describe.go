package command

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) describeCommand() *cobra.Command {
	root := &cobra.Command{Use: "describe", Short: "Describe a resource and its relationships"}
	cmd := &cobra.Command{Use: "instance <name-or-uuid>", Short: "Describe a VM instance and related resources", Args: cobra.ExactArgs(1)}
	exact := cmd.Flags().Bool("uuid-only", false, "Require an exact UUID")
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for detail and related resource queries")
	fields := cmd.Flags().StringSlice("fields", nil, "Use get instances --fields for field projection")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || len(*fields) > 0 {
			return output.Failure(output.Usage, "Describe requires a positive request timeout and returns the full detail.")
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
			return err
		}
		if !management.IsUUID(args[0]) {
			vm, err = client.Get(ctx, management.Instances, vm.Text("uuid"))
			if err != nil {
				return err
			}
		}
		if memory, ok := vm["memorySize"].(int64); vm["memorySize"] != nil && (!ok || memory < 0) {
			return output.Failure(output.API, "The VM detail contains an invalid memory size.")
		}
		vm["memorySizeBytes"] = vm["memorySize"]
		related := map[string]any{}
		networks := map[string]any{}
		warnings := []string{}
		readRelated := func(kind, path, id string) any {
			row, err := client.Get(ctx, path, id)
			if err != nil {
				code := output.Describe(err).Code
				warnings = append(warnings, fmt.Sprintf("%s unavailable: %s", kind, code))
				return nil
			}
			return row
		}
		if nics, ok := vm["vmNics"].([]any); ok {
			for _, item := range nics {
				nic, _ := item.(map[string]any)
				id, _ := nic["l3NetworkUuid"].(string)
				if _, found := networks[id]; id != "" && !found {
					networks[id] = readRelated("l3-network", management.L3Networks, id)
				}
			}
		}
		related["l3Networks"] = networks
		for _, relation := range []struct{ kind, path, field string }{
			{"host", management.Hosts, "hostUuid"},
			{"image", "v1/images", "imageUuid"},
			{"instanceOffering", "v1/instance-offerings", "instanceOfferingUuid"},
		} {
			if id := vm.Text(relation.field); id != "" {
				related[relation.kind] = readRelated(relation.kind, relation.path, id)
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		result := map[string]any{"kind": "instance", "resource": vm, "related": related}
		if len(warnings) > 0 {
			result["warnings"] = warnings
			if o.errorFormat != "json" {
				for _, warning := range warnings {
					if _, err := fmt.Fprintln(cmd.ErrOrStderr(), "Warning:", warning); err != nil {
						return output.Failure(output.Write, "Unable to write detail warnings.")
					}
				}
			}
		}
		return o.print(cmd, result, func(w io.Writer) error { return output.YAML(w, result) })
	}
	root.AddCommand(cmd, o.describeNICCommand())
	return root
}
