package command

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) describeAccountGroup() *cobra.Command {
	cmd := &cobra.Command{
		Use: "account-group <name-or-uuid>", Short: "Describe account group membership and role grants", Args: cobra.ExactArgs(1),
	}
	exact := cmd.Flags().Bool("uuid-only", false, "Require an exact account group UUID")
	inherited := cmd.Flags().Bool("include-inherited-roles", false, "Read role grants inherited from parent groups")
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for the group and its related queries")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Expected a positive request timeout.")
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
		group, err := client.Resolve(ctx, management.AccountGroups, args[0], *exact)
		if err != nil {
			return err
		}
		detail, err := client.ReadAccountGroupDetail(ctx, group, *inherited)
		if err != nil {
			return err
		}
		return o.print(cmd, detail, func(w io.Writer) error { return output.YAML(w, detail) })
	}
	return cmd
}

func (o *options) accountGroupAction(action string) *cobra.Command {
	use := "account-group <name-or-uuid>"
	if action == "create" {
		use = "account-group <name>"
	}
	cmd := &cobra.Command{Use: use, Short: action + " a native account group and read it back", Args: cobra.ExactArgs(1)}
	if action == "delete" {
		cmd.Short = "Delete an account group after checking that it is empty"
	}
	flags := cmd.Flags()
	var exact bool
	var id, parent, name, description string
	if action == "create" {
		flags.StringVar(&id, "resource-uuid", "", "New UUID (generated when omitted)")
		flags.StringVar(&parent, "parent", "", "Exact parent group UUID (omit to create a root group)")
	} else {
		flags.BoolVar(&exact, "uuid-only", false, "Require an exact group UUID")
	}
	if action != "delete" {
		flags.StringVarP(&description, "description", "d", "", "Group description (an empty string clears it)")
	}
	if action == "update" {
		flags.StringVar(&name, "name", "", "New group name")
		flags.StringSlice("fields", nil, "Select resource or operation columns in table output")
	}
	preview := flags.Bool("dry-run", false, "Verify the group scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the account group operation")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookups, tasks and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := strings.Fields(management.AccountGroupFields)
		columns, err := o.actionColumns(cmd, fields)
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" || flags.Changed("name") && strings.TrimSpace(name) == "" {
			return output.Failure(output.Usage, "Expected a nonempty group selector or name and a positive timeout.")
		}
		if action == "update" && !flags.Changed("name") && !flags.Changed("description") {
			return output.Failure(output.Usage, "Specify a new group name or description.")
		}
		if flags.Changed("resource-uuid") && !management.IsUUID(id) || flags.Changed("parent") && !management.IsUUID(parent) {
			return output.Failure(output.Usage, "Expected exact new group and parent UUIDs.")
		}
		if err := o.requireConfirmation(cmd, action+" account group", *preview, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		resourceID := id
		var create *param.CreateAccountGroupParam
		var update *param.UpdateAccountGroupParam
		var current management.Inventory
		var requestedDescription *string
		if flags.Changed("description") {
			requestedDescription = &description
		}
		target := management.Inventory{}
		if action == "create" {
			if resourceID == "" {
				resourceID, err = newResourceUUID()
				if err != nil {
					return err
				}
			}
			if err := requireUnusedResource(ctx, cli, management.AccountGroups, resourceID); err != nil {
				return err
			}
			root := resourceID
			if parent != "" {
				ancestor, err := cli.Get(ctx, management.AccountGroups, parent)
				if err != nil {
					return err
				}
				root = ancestor.Text("rootGroupUuid")
				if !management.IsUUID(root) {
					return output.Failure(output.API, "The parent group does not identify its root.")
				}
			}
			target = management.Inventory{"name": args[0], "description": description, "parentUuid": parent, "rootGroupUuid": root}
			create = &param.CreateAccountGroupParam{Params: param.CreateAccountGroupParamDetail{
				Name: args[0], Description: requestedDescription, ParentUuid: pointerIfSet(parent), ResourceUuid: &resourceID,
			}}
		} else {
			current, err = cli.Resolve(ctx, management.AccountGroups, args[0], exact)
			if err != nil {
				return err
			}
			resourceID = current.Text("uuid")
			if root, parent := current.Text("rootGroupUuid"), current.Text("parentUuid"); !management.IsUUID(root) || parent != "" && !management.IsUUID(parent) {
				return output.Failure(output.API, "The selected account group does not identify its hierarchy.")
			}
			for _, field := range []string{"name", "description", "parentUuid", "rootGroupUuid"} {
				target[field] = current.Text(field)
			}
			if action == "update" {
				if flags.Changed("name") {
					target["name"] = name
				}
				if requestedDescription != nil {
					target["description"] = description
				}
				update = &param.UpdateAccountGroupParam{Params: param.UpdateAccountGroupParamDetail{Name: name, Description: requestedDescription}}
			} else if err := checkAccountGroupDeletion(ctx, cli, current); err != nil {
				return err
			}
		}
		result := serviceActionResult{Operation: action, Kind: "account-group", UUID: resourceID, Status: "skipped", Target: target}
		if columns != nil {
			result.Resource = projectMetadataPreview(management.AccountGroups, current, target, fields)
		}
		if *preview || action == "update" && accountGroupMatches(current, target) {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, "account group "+resourceID, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if !*yes && action == "delete" {
			if err := checkAccountGroupDeletion(ctx, cli, current); err != nil {
				return err
			}
		}
		outcome, err := cli.ChangeAccountGroup(ctx, resourceID, create, update)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, management.AccountGroups, resourceID)
		if action == "delete" {
			if err == nil {
				err = output.Failure(output.Conflict, "The deleted account group is still visible.")
			} else if output.Describe(err).Code == output.NotFound {
				err = nil
			}
		} else if err == nil && !accountGroupMatches(observed, target) {
			err = output.Failure(output.Conflict, "The account group metadata or hierarchy differs from the request.")
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status = "succeeded"
		if observed != nil {
			result.Resource = simpleListRow(observed, management.AccountGroups, fields)
		}
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func accountGroupMatches(row, target management.Inventory) bool {
	return identityMetadataMatches(row, target) && strings.EqualFold(row.Text("parentUuid"), target.Text("parentUuid")) &&
		strings.EqualFold(row.Text("rootGroupUuid"), target.Text("rootGroupUuid"))
}

func checkAccountGroupDeletion(ctx context.Context, cli *management.InventoryClient, group management.Inventory) error {
	if err := requireNoServiceReferences(ctx, cli, management.AccountGroups, "parentUuid="+group.Text("uuid")); err != nil {
		return err
	}
	return cli.RequireNoAccountGroupAccess(ctx, group)
}
