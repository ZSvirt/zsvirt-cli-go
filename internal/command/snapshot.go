package command

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type snapshotResult struct {
	Operation  string                      `json:"operation" yaml:"operation"`
	UUID       string                      `json:"uuid" yaml:"uuid"`
	VolumeUUID string                      `json:"volumeUuid,omitempty" yaml:"volumeUuid,omitempty"`
	VMUUID     string                      `json:"vmUuid,omitempty" yaml:"vmUuid,omitempty"`
	Status     string                      `json:"status" yaml:"status"`
	Outcome    string                      `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Snapshot   management.Inventory        `json:"snapshot,omitempty" yaml:"snapshot,omitempty"`
	Members    []management.SnapshotMember `json:"members,omitempty" yaml:"members,omitempty"`
}

const snapshotColumns = "name uuid volumeUuid treeUuid parentUuid primaryStorageUuid groupUuid type state status latest size description"
const snapshotGroupColumns = "name uuid vmInstanceUuid snapshotCount description"

func (o *options) snapshotCommand() *cobra.Command {
	root := &cobra.Command{Use: "snapshot", Short: "Manage volume snapshots and VM snapshot groups"}
	addActionPreviewFlags(root)
	root.AddCommand(o.snapshotAction("create"), o.snapshotAction("revert"), o.snapshotAction("create-group"), o.snapshotAction("revert-group"))
	return root
}

func (o *options) snapshotAction(operation string) *cobra.Command {
	cmd := &cobra.Command{Args: cobra.ExactArgs(1), Annotations: map[string]string{"name-output": "true"}}
	var change management.SnapshotChange
	var expectVolume, description string
	var exact bool
	flags := cmd.Flags()
	creates := operation == "create" || operation == "create-group"
	group := operation == "create-group" || operation == "revert-group" || operation == "delete-group"
	exactGroup := group && !creates
	deadline := 2 * time.Minute
	switch operation {
	case "create":
		cmd.Use, cmd.Short = "create <volume-name-or-uuid>", "Create a snapshot of one volume"
	case "create-group":
		cmd.Use, cmd.Short = "create-group <instance-name-or-uuid>", "Create a VM snapshot group"
		flags.BoolVar(&change.WithMemory, "with-memory", false, "Include VM memory")
	case "revert":
		cmd.Use, cmd.Short = "revert <snapshot-name-or-uuid>", "Revert a stopped or unattached volume to one snapshot"
	case "revert-group":
		cmd.Use, cmd.Short = "revert-group <group-uuid>", "Restore a stopped VM from a snapshot group"
		flags.StringVar(&change.VMUUID, "instance", "", "Expected VM UUID")
	case "delete":
		cmd.Use, cmd.Short = "snapshot <snapshot-name-or-uuid>", "Delete one snapshot without deleting its chain"
		cmd.Aliases = []string{"snapshots"}
	case "delete-group":
		cmd.Use, cmd.Short = "snapshot-group <group-uuid>", "Delete the snapshots in a group"
		flags.StringVar(&change.VMUUID, "instance", "", "Expected VM UUID")
	}
	if group {
		deadline = 30 * time.Minute
	}
	if creates {
		flags.StringVar(&change.Name, "name", "", "Name of the new snapshot or group")
		flags.StringVar(&change.UUID, "resource-uuid", "", "Optional UUID for the new snapshot or group")
		flags.StringVarP(&description, "description", "d", "", "Snapshot description")
		flags.StringSliceVar(&change.Tags.SystemTags, "system-tag", nil, "System tags")
		flags.StringSliceVar(&change.Tags.UserTags, "user-tag", nil, "User tags")
		flags.StringSliceVar(&change.TagUUIDs, "tag", nil, "Tag UUIDs")
	} else if !group {
		flags.StringVar(&expectVolume, "volume", "", "Expected parent volume UUID")
	}
	if !exactGroup {
		flags.BoolVar(&exact, "uuid-only", false, "Require an exact target UUID")
	}
	dryRun := flags.Bool("dry-run", false, "Verify target identities without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the snapshot operation")
	timeout := flags.Duration("request-timeout", deadline, "Deadline for lookup, API job and readback")
	if operation != "delete" && operation != "delete-group" {
		flags.StringSlice("fields", nil, "Select snapshot or operation columns in table output")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		schema := snapshotColumns
		if group {
			schema = snapshotGroupColumns
		}
		columns, err := o.actionColumns(cmd, strings.Fields(schema), "vmUuid", "volumeUuid")
		if err != nil {
			return err
		}
		selector := args[0]
		if *timeout <= 0 || strings.TrimSpace(selector) == "" ||
			(exact || exactGroup) && !management.IsUUID(selector) {
			return output.Failure(output.Usage, "Expected a valid snapshot target and a positive deadline.")
		}
		if creates && (strings.TrimSpace(change.Name) == "" || flags.Changed("resource-uuid") && !management.IsUUID(change.UUID)) {
			return output.Failure(output.Usage, "Snapshot creation requires --name and a valid UUID when --resource-uuid is supplied.")
		}
		for _, tag := range change.TagUUIDs {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact tag UUIDs.")
			}
		}
		if !creates && !group && !management.IsUUID(expectVolume) {
			return output.Failure(output.Usage, "This snapshot operation requires an exact --volume UUID.")
		}
		if exactGroup && flags.Changed("instance") && !management.IsUUID(change.VMUUID) {
			return output.Failure(output.Usage, "Expected an exact --instance UUID.")
		}
		if flags.Changed("description") {
			change.Description = &description
		}
		if err := o.requireConfirmation(cmd, "snapshot "+operation, *dryRun, *yes); err != nil {
			return err
		}
		target := change
		if creates && target.UUID == "" {
			id, err := newResourceUUID()
			if err != nil {
				return err
			}
			target.UUID = id
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		if err := checkSnapshotChange(ctx, client, operation, selector, expectVolume, exact, &target); err != nil {
			return err
		}
		result := snapshotResult{Operation: operation, UUID: target.UUID, VolumeUUID: target.VolumeUUID, VMUUID: target.VMUUID,
			Status: "skipped", Members: target.Members}
		if *dryRun {
			return o.printSnapshotResult(cmd, result, columns)
		}
		if !*yes {
			scope := "snapshot " + target.UUID
			if target.VolumeUUID != "" {
				scope += " at volume " + target.VolumeUUID
			}
			if target.VMUUID != "" {
				scope += " for VM " + target.VMUUID
			}
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, scope)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printSnapshotResult(cmd, result, columns)
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := client.ChangeSnapshot(ctx, operation, target)
		if err != nil {
			result.Status = "failed"
			if outcome.Unknown {
				result.Outcome = "unknown"
			}
			if outcome.Unknown || o.format == "json" || o.format == "yaml" {
				if printErr := o.printSnapshotResult(cmd, result, columns); printErr != nil {
					return printErr
				}
			}
			return err
		}
		if outcome.Inventory != nil {
			if group {
				result.Snapshot = simpleListRow(outcome.Inventory, management.SnapshotGroups, strings.Fields(snapshotGroupColumns))
				result.Members, err = management.SnapshotMembers(outcome.Inventory)
				if err != nil {
					return err
				}
			} else {
				result.Snapshot = simpleListRow(outcome.Inventory, management.Snapshots, strings.Fields(snapshotColumns))
			}
		}
		result.Status = "succeeded"
		return o.printSnapshotResult(cmd, result, columns)
	}
	return cmd
}

func checkSnapshotChange(ctx context.Context, client *management.InventoryClient, operation, selector, volumeUUID string, exact bool, change *management.SnapshotChange) error {
	switch operation {
	case "create":
		volume, err := client.Resolve(ctx, management.Volumes, selector, exact)
		if err != nil {
			return err
		}
		if volume.Text("status") != "Ready" {
			return output.Failure(output.Conflict, "Snapshot creation requires a Ready volume.")
		}
		change.VolumeUUID = volume.Text("uuid")
		return requireUnusedSnapshotID(ctx, client, management.Snapshots, change.UUID)
	case "create-group":
		vm, err := client.Resolve(ctx, management.Instances, selector, exact)
		if err != nil {
			return err
		}
		state := vm.Text("state")
		if change.WithMemory && state != "Running" && state != "Paused" {
			return output.Failure(output.Conflict, "A group with memory requires a Running or Paused VM.")
		}
		volume, err := client.Get(ctx, management.Volumes, vm.Text("rootVolumeUuid"))
		if err != nil {
			return err
		}
		if volume.Text("type") != "Root" || volume.Text("status") != "Ready" || !strings.EqualFold(volume.Text("vmInstanceUuid"), vm.Text("uuid")) {
			return output.Failure(output.Conflict, "The VM has no verified Ready root volume.")
		}
		change.VMUUID, change.VolumeUUID = vm.Text("uuid"), volume.Text("uuid")
		return requireUnusedSnapshotID(ctx, client, management.SnapshotGroups, change.UUID)
	case "revert-group", "delete-group":
		return checkSnapshotGroupChange(ctx, client, selector, operation == "delete-group", change)
	}
	row, err := client.Resolve(ctx, management.Snapshots, selector, exact)
	if err != nil {
		return err
	}
	if !strings.EqualFold(row.Text("volumeUuid"), volumeUUID) {
		return output.Failure(output.Conflict, "The snapshot does not belong to the expected volume.")
	}
	if row.Text("status") != "Ready" {
		return output.Failure(output.Conflict, "The snapshot is not Ready.")
	}
	change.UUID, change.VolumeUUID = row.Text("uuid"), volumeUUID
	volume, err := client.Get(ctx, management.Volumes, volumeUUID)
	if err != nil {
		return err
	}
	if operation == "revert" {
		return checkSnapshotVolumeRevert(ctx, client, row, volume)
	}
	params := param.NewQueryParam()
	params.AddQ("parentUuid=" + change.UUID).Limit(1)
	children, err := client.Page(ctx, management.Snapshots, &params)
	if err != nil {
		return err
	}
	if len(children.Items) != 0 {
		return output.Failure(output.Conflict, "Only leaf snapshots can be deleted by this command.")
	}
	return nil
}

func requireUnusedSnapshotID(ctx context.Context, client *management.InventoryClient, resource, id string) error {
	_, err := client.Get(ctx, resource, id)
	if err == nil {
		return output.Failure(output.Conflict, "A snapshot or group already uses the selected UUID.")
	}
	if output.Describe(err).Code == output.NotFound {
		return nil
	}
	return err
}

func checkSnapshotVolumeRevert(ctx context.Context, client *management.InventoryClient, snapshot, volume management.Inventory) error {
	if snapshot.Text("status") != "Ready" || snapshot.Text("state") != "Enabled" ||
		volume.Text("status") != "Ready" || !management.IsUUID(snapshot.Text("treeUuid")) {
		return output.Failure(output.Conflict, "The snapshot, its tree or the destination volume is not ready for recovery.")
	}
	owners := make(map[string]bool)
	if owner := volume.Text("vmInstanceUuid"); owner != "" {
		owners[strings.ToLower(owner)] = true
	}
	if raw := volume["attachedVmUuids"]; raw != nil {
		list, ok := raw.([]any)
		if !ok {
			return output.Failure(output.API, "The volume returned an invalid list of attached VMs.")
		}
		for _, item := range list {
			id, ok := item.(string)
			if !ok || !management.IsUUID(id) {
				return output.Failure(output.API, "The volume returned an invalid attached VM UUID.")
			}
			owners[strings.ToLower(id)] = true
		}
	} else if shared, _ := volume["isShareable"].(bool); shared {
		return output.Failure(output.Conflict, "The attached VM list is required to revert a shareable volume.")
	}
	for id := range owners {
		vm, err := client.Get(ctx, management.Instances, id)
		if err != nil {
			return err
		}
		if vm.Text("state") != "Stopped" {
			return output.Failure(output.Conflict, "Every VM attached to the volume must be Stopped before reverting.")
		}
	}
	return nil
}

func checkSnapshotGroupChange(ctx context.Context, client *management.InventoryClient, id string, deleting bool, change *management.SnapshotChange) error {
	row, err := client.Get(ctx, management.SnapshotGroups, id)
	if err != nil {
		return err
	}
	vmUUID := row.Text("vmInstanceUuid")
	if !management.IsUUID(vmUUID) || change.VMUUID != "" && !strings.EqualFold(vmUUID, change.VMUUID) {
		return output.Failure(output.Conflict, "The snapshot group does not identify the expected VM.")
	}
	members, err := management.SnapshotMembers(row)
	if err != nil {
		return err
	}
	var vm management.Inventory
	if !deleting {
		vm, err = client.Get(ctx, management.Instances, vmUUID)
		if err != nil {
			return err
		}
		if vm.Text("state") != "Stopped" {
			return output.Failure(output.Conflict, "The VM must be Stopped before group recovery.")
		}
	}
	hasRoot := false
	live := 0
	for _, member := range members {
		if member.Deleted {
			if deleting {
				continue
			}
			return output.Failure(output.Conflict, "The snapshot group contains a deleted member.")
		}
		live++
		volume, err := client.Get(ctx, management.Volumes, member.VolumeUUID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(volume.Text("vmInstanceUuid"), vmUUID) || volume.Text("type") != member.VolumeType {
			return output.Failure(output.Conflict, "The VM no longer owns every volume in the snapshot group.")
		}
		snapshot, err := client.Get(ctx, management.Snapshots, member.SnapshotUUID)
		if err != nil {
			return err
		}
		if !strings.EqualFold(snapshot.Text("volumeUuid"), member.VolumeUUID) {
			return output.Failure(output.Conflict, "A group snapshot belongs to a different volume.")
		}
		if deleting && snapshot.Text("status") != "Ready" {
			return output.Failure(output.Conflict, "Every remaining group snapshot must be Ready before deletion.")
		}
		if !deleting && member.VolumeType != "Memory" {
			if err := checkSnapshotVolumeRevert(ctx, client, snapshot, volume); err != nil {
				return err
			}
		}
		hasRoot = hasRoot || member.VolumeType == "Root" && strings.EqualFold(member.VolumeUUID, vm.Text("rootVolumeUuid"))
	}
	if !deleting && !hasRoot {
		return output.Failure(output.Conflict, "The snapshot group does not contain the VM's current root volume.")
	}
	if deleting && live == 0 {
		return output.Failure(output.Conflict, "The snapshot group has no remaining snapshots to delete.")
	}
	change.UUID, change.VMUUID, change.Members = id, vmUUID, members
	return nil
}

func (o *options) printSnapshotResult(cmd *cobra.Command, result snapshotResult, columns []string) error {
	return o.print(cmd, result, func(w io.Writer) error {
		if columns != nil {
			return printActionTable(w, columns, result.Snapshot, management.Inventory{
				"operation": result.Operation, "operationStatus": result.Status, "outcome": result.Outcome,
				"uuid": result.UUID, "volumeUuid": result.VolumeUUID, "vmUuid": result.VMUUID,
			})
		}
		if o.format == "name" {
			_, err := fmt.Fprintln(w, result.UUID)
			return err
		}
		return output.YAML(w, result)
	})
}
