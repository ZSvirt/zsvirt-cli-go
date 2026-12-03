package command

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) describeCommand() *cobra.Command {
	root := &cobra.Command{Use: "describe", Short: "Describe a resource and its relationships"}
	root.AddCommand(o.describeComputeResource("instance", management.Instances), o.describeComputeResource("volume", management.Volumes),
		o.describeLongJob(), o.describeNICCommand(), o.describePortGroupCommand(), o.describeAccountGroup(), o.describeAccount())
	root.AddCommand(o.describeVirtualRouter(), o.describeVSwitch())
	return root
}

func (o *options) describeComputeResource(kind, path string) *cobra.Command {
	cmd := &cobra.Command{Use: kind + " <name-or-uuid>", Short: "Describe " + kind + " and related resources", Args: cobra.ExactArgs(1)}
	exact := cmd.Flags().Bool("uuid-only", false, "Require an exact UUID")
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for detail and related resource queries")
	fields := cmd.Flags().StringSlice("fields", nil, "Use the corresponding get command for field projection")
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
		resource, err := client.Resolve(ctx, path, args[0], *exact)
		if err != nil {
			return err
		}
		if !management.IsUUID(args[0]) {
			resource, err = client.Get(ctx, path, resource.Text("uuid"))
			if err != nil {
				return err
			}
		}
		related := map[string]any{}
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
		type relation struct{ kind, path, field string }
		var relationships []relation
		if path == management.Instances {
			if memory, ok := resource["memorySize"].(int64); resource["memorySize"] != nil && (!ok || memory < 0) {
				return output.Failure(output.API, "The VM detail contains an invalid memory size.")
			}
			resource["memorySizeBytes"] = resource["memorySize"]
			networks := map[string]any{}
			if nics, ok := resource["vmNics"].([]any); ok {
				for _, item := range nics {
					nic, _ := item.(map[string]any)
					id, _ := nic["l3NetworkUuid"].(string)
					if _, found := networks[id]; id != "" && !found {
						networks[id] = readRelated("l3-network", management.L3Networks, id)
					}
				}
			}
			related["l3Networks"] = networks
			relationships = []relation{
				{"host", management.Hosts, "hostUuid"},
				{"image", management.Images, "imageUuid"},
				{"instanceOffering", management.InstanceOfferings, "instanceOfferingUuid"},
			}
		} else {
			for _, field := range []string{"size", "actualSize"} {
				if value := resource[field]; value != nil {
					bytes, valid := value.(int64)
					if !valid || bytes < 0 {
						return output.Failure(output.API, "The volume detail contains an invalid capacity.")
					}
					resource[field+"Bytes"] = bytes
				}
			}
			relationships = []relation{
				{"instance", management.Instances, "vmInstanceUuid"},
				{"primaryStorage", management.PrimaryStorages, "primaryStorageUuid"},
				{"diskOffering", management.DiskOfferings, "diskOfferingUuid"},
			}
		}
		for _, relation := range relationships {
			if id := resource.Text(relation.field); id != "" {
				related[relation.kind] = readRelated(relation.kind, relation.path, id)
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		result := map[string]any{"kind": kind, "resource": resource, "related": related}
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
	return cmd
}

func (o *options) describeLongJob() *cobra.Command {
	cmd := &cobra.Command{Use: "long-job <uuid>", Aliases: []string{"job", "longjob"},
		Short: "Describe the selected long job's metadata", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	fields := flags.StringSlice("fields", nil, "Return comma-separated job metadata fields")
	timeout := flags.Duration("request-timeout", authTimeout, "Deadline for the exact job lookup")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || !management.IsUUID(args[0]) {
			return output.Failure(output.Usage, "Specify an exact job UUID and a positive timeout.")
		}
		columns, err := selectColumns(*fields, strings.Fields(longJobColumns))
		if err != nil {
			return err
		}
		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		job, err := cli.Get(ctx, management.LongJobs, args[0])
		if err != nil {
			return err
		}
		row := simpleListRow(job, management.LongJobs, columns)
		return o.print(cmd, row, func(w io.Writer) error { return output.YAML(w, row) })
	}
	return cmd
}
