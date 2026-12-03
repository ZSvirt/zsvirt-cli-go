package command

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const primaryStorageFields = "name uuid zoneUuid type state status totalCapacity availableCapacity totalPhysicalCapacity availablePhysicalCapacity systemUsedCapacity description attachedClusterUuids"
const backupStorageFields = "name uuid type state status totalCapacity availableCapacity description attachedZoneUuids"

type storageTarget struct {
	kind, resource, parent, parentResource, attachment, fields string
	aliases                                                    []string
}

var primaryStorage = storageTarget{
	kind: "primary-storage", resource: management.PrimaryStorages, parent: "cluster", parentResource: management.Clusters,
	attachment: "attachedClusterUuids", fields: primaryStorageFields, aliases: []string{"ps"},
}
var backupStorage = storageTarget{
	kind: "backup-storage", resource: management.BackupStorages, parent: "zone", parentResource: management.Zones,
	attachment: "attachedZoneUuids", fields: backupStorageFields, aliases: []string{"bs", "image-storage"},
}

func (target storageTarget) primary() bool { return target.resource == management.PrimaryStorages }

func (target storageTarget) project(row management.Inventory) management.Inventory {
	return simpleListRow(row, target.resource, strings.Fields(target.fields))
}

func (o *options) storageCommand(target storageTarget) *cobra.Command {
	cmd := &cobra.Command{Use: target.kind, Short: "Manage " + target.kind, Aliases: target.aliases}
	addActionPreviewFlags(cmd)
	if target.primary() {
		cmd.AddCommand(o.addStorageCommand(target, "add-local", "LocalStorage"), o.addStorageCommand(target, "add-nfs", "NFS"))
	} else {
		cmd.AddCommand(o.addStorageCommand(target, "add-image-store", "ImageStoreBackupStorage"))
	}
	cmd.AddCommand(o.changeStorageCommand(target, "attach"), o.changeStorageCommand(target, "detach"))
	return cmd
}

func (o *options) changeStorageCommand(target storageTarget, action string) *cobra.Command {
	leaf := target.kind
	operation := action
	aliases := target.aliases
	binding := action == "attach" || action == "detach"
	if binding {
		leaf, aliases = action+"-"+target.parent, nil
		operation = leaf
	} else if action == "delete" {
		aliases = append(slices.Clone(aliases), target.kind+"s")
		if !target.primary() {
			aliases = append(aliases, "image-storages")
		}
	}
	cmd := &cobra.Command{Use: leaf + " <name-or-uuid>", Short: action + " " + target.kind + " and verify the result", Args: cobra.ExactArgs(1), Aliases: aliases}
	flags := cmd.Flags()
	var related, name, description, address string
	if binding {
		flags.StringVar(&related, target.parent, "", "Target "+target.parent+" name or UUID")
	}
	if action == "update" {
		flags.StringVar(&name, "name", "", "New storage name")
		flags.StringVarP(&description, "description", "d", "", "New storage description")
		if target.primary() {
			flags.StringVar(&address, "url", "", "New primary storage path or export")
		}
	}
	if action != "delete" {
		flags.StringSlice("fields", nil, "Select storage or operation columns in table output")
	}
	exact := flags.Bool("uuid-only", false, "Require exact UUIDs")
	yes := flags.BoolP("yes", "y", false, "Confirm the storage operation")
	preview := flags.Bool("dry-run", false, "Verify resource identities without writing")
	timeout := flags.Duration("request-timeout", 15*time.Minute, "Deadline for lookup, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		schema := strings.Fields(target.fields)
		if binding {
			schema = append(schema, target.parent+"Uuid")
		}
		columns, err := o.actionColumns(cmd, schema)
		if err != nil {
			return err
		}
		if *timeout <= 0 || binding && strings.TrimSpace(related) == "" {
			return output.Failure(output.Usage, "Specify the required resource selectors and a positive timeout.")
		}
		if action == "update" && !flags.Changed("name") && !flags.Changed("description") && !flags.Changed("url") {
			return output.Failure(output.Usage, "Specify at least one storage property to update.")
		}
		if flags.Changed("name") && strings.TrimSpace(name) == "" {
			return output.Failure(output.Usage, "--name must be nonempty.")
		}
		if err := o.requireConfirmation(cmd, leaf, *preview, *yes); err != nil {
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
		row, err := cli.Resolve(ctx, target.resource, args[0], *exact)
		if err != nil {
			return err
		}
		id := row.Text("uuid")
		if !management.IsUUID(args[0]) {
			row, err = cli.Get(ctx, target.resource, id)
			if err != nil {
				return err
			}
		}
		if row.Text("type") == "" || target.primary() && !management.IsUUID(row.Text("zoneUuid")) {
			return output.Failure(output.API, "Storage inventory omitted the type or required Zone.")
		}
		attached, err := storageAttachments(row, target)
		if err != nil {
			return err
		}
		expected := management.Inventory{"type": row.Text("type"), "name": row.Text("name"), "description": row.Text("description")}
		if target.primary() {
			expected["zoneUuid"] = row.Text("zoneUuid")
		}
		scope := management.Inventory{"type": row.Text("type"), target.attachment: attached}
		var update param.UpdatePrimaryStorageParamDetail
		if flags.Changed("name") {
			update.Name, scope["name"], expected["name"] = name, name, name
		}
		if flags.Changed("description") {
			update.Description, scope["description"], expected["description"] = &description, description, description
		}
		if flags.Changed("url") {
			if !validStorageAddress(row.Text("type"), address) {
				return output.Failure(output.Usage, "Specify a valid --url for the storage type.")
			}
			update.Url, scope["updateUrl"], expected["url"] = &address, true, address
		}
		result := serviceActionResult{Operation: operation, Kind: target.kind, UUID: id, Status: "skipped", Target: scope}
		label := target.kind + " " + id
		var parentID string
		if binding {
			parent, err := cli.Resolve(ctx, target.parentResource, related, *exact)
			if err != nil {
				return err
			}
			if target.primary() && !strings.EqualFold(parent.Text("zoneUuid"), row.Text("zoneUuid")) {
				return output.Failure(output.Conflict, "The cluster and primary storage must belong to the same Zone.")
			}
			parentID = strings.ToLower(parent.Text("uuid"))
			label += " and " + target.parent + " " + parentID
			scope[target.parent+"Uuid"] = parentID
			if (action == "attach") == slices.Contains(attached, parentID) {
				result.Resource = target.project(row)
				return o.printServiceActionColumns(cmd, result, columns)
			}
			if action == "attach" {
				attached = append(slices.Clone(attached), parentID)
				slices.Sort(attached)
			} else {
				attached = slices.DeleteFunc(slices.Clone(attached), func(id string) bool { return id == parentID })
			}
		}
		if action == "delete" {
			if err := checkStorageDeletion(ctx, cli, target, id, attached); err != nil {
				return err
			}
		}
		if *preview {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, label, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		outcome, err := cli.ChangeStorage(ctx, target.resource, action, id, parentID, update)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := readStorageChange(ctx, cli, target, id, action, attached, expected)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if parentID != "" {
			parent, err := cli.Get(ctx, target.parentResource, parentID)
			if err == nil && target.primary() && !strings.EqualFold(parent.Text("zoneUuid"), row.Text("zoneUuid")) {
				err = output.Failure(output.Conflict, "The related cluster changed its Zone.")
			}
			if err != nil {
				return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
			}
		}
		result.Status, result.Resource = "succeeded", observed
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func storageAttachments(row management.Inventory, target storageTarget) ([]string, error) {
	list, ok := row[target.attachment].([]any)
	if !ok {
		return nil, output.Failure(output.API, "Storage inventory omitted its attachment list.")
	}
	ids := make([]string, 0, len(list))
	for _, entry := range list {
		id, _ := entry.(string)
		if !management.IsUUID(id) {
			return nil, output.Failure(output.API, "A storage attachment omitted its exact UUID.")
		}
		ids = append(ids, strings.ToLower(id))
	}
	slices.Sort(ids)
	if len(slices.Compact(slices.Clone(ids))) != len(ids) {
		return nil, output.Failure(output.API, "The storage attachment list contains duplicate UUIDs.")
	}
	return ids, nil
}

func checkStorageDeletion(ctx context.Context, cli *management.InventoryClient, target storageTarget, id string, attached []string) error {
	if len(attached) != 0 {
		return output.Failure(output.Conflict, "Detach the storage from each "+target.parent+" before deleting it.")
	}
	if target.primary() {
		for _, resource := range []string{management.Volumes, management.Snapshots} {
			if err := requireNoServiceReferences(ctx, cli, resource, "primaryStorageUuid="+id); err != nil {
				return err
			}
		}
	} else {
		for _, resource := range []string{management.Images, management.VolumeBackups} {
			if err := requireNoServiceReferences(ctx, cli, resource, "backupStorage.uuid="+id); err != nil {
				return err
			}
		}
	}
	return nil
}

func readStorageChange(ctx context.Context, cli *management.InventoryClient, target storageTarget, id, action string, expected []string, properties management.Inventory) (management.Inventory, error) {
	row, err := cli.Get(ctx, target.resource, id)
	if action == "delete" && output.Describe(err).Code == output.NotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if action == "delete" {
		return nil, output.Failure(output.Conflict, "The storage remains visible after deletion.")
	}
	attached, err := storageAttachments(row, target)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(attached, expected) || !offeringMatches(row, properties) {
		return nil, output.Failure(output.Conflict, "The storage settings or attachments differ from the requested state.")
	}
	return target.project(row), nil
}
