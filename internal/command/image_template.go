package command

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) createDataVolumeTemplateCommand(sourceKind string) *cobra.Command {
	isSnapshot := sourceKind == "snapshot"
	resource := management.Volumes
	if isSnapshot {
		resource = management.Snapshots
	}
	operation := "create-from-" + sourceKind
	cmd := &cobra.Command{Use: operation + " <name-or-uuid>", Short: "Create a data volume template from a " + sourceKind, Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	name := flags.String("name", "", "New template name")
	description := flags.StringP("description", "d", "", "New template description")
	destinations := flags.StringSlice("backup-storage", nil, "Destination backup storage names or UUIDs")
	requireDestination := flags.Bool("require-backup-storage", isSnapshot, "Require explicit storage (always required for snapshots)")
	idFlag := flags.String("resource-uuid", "", "New image UUID (generated when omitted)")
	tags := flags.StringSlice("tag", nil, "Existing tag UUIDs")
	systemTags := flags.StringSlice("system-tag", nil, "System tags")
	userTags := flags.StringSlice("user-tag", nil, "User tags")
	exact := flags.Bool("uuid-only", false, "Require UUIDs for resource selectors")
	yes := flags.BoolP("yes", "y", false, "Confirm template creation")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	timeout := flags.Duration("request-timeout", 30*time.Minute, "Deadline for lookup, task and readback")
	flags.StringSlice("fields", nil, "Select image or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.imageActionColumns(cmd, "sourceUuid", "volumeUuid", "automaticBackupStorage")
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(*name) == "" || utf8.RuneCountInString(*name) > 255 ||
			utf8.RuneCountInString(*description) > 2048 {
			return output.Failure(output.Usage, "Specify a template name, a valid description and a positive timeout.")
		}
		if len(*destinations) == 0 && (isSnapshot || *requireDestination) {
			return output.Failure(output.Usage, "Specify at least one --backup-storage for this template.")
		}
		for _, tag := range *tags {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact UUIDs for --tag.")
			}
		}
		if err := o.requireConfirmation(cmd, "create data volume template", *preview, *yes); err != nil {
			return err
		}
		id := strings.ToLower(*idFlag)
		if flags.Changed("resource-uuid") && !management.IsUUID(id) {
			return output.Failure(output.Usage, "Specify a valid --resource-uuid.")
		}
		if id == "" {
			id, err = newResourceUUID()
			if err != nil {
				return err
			}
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
		source, err := cli.Resolve(ctx, resource, args[0], *exact)
		if err != nil {
			return err
		}
		sourceID := source.Text("uuid")
		if !management.IsUUID(args[0]) {
			source, err = cli.Get(ctx, resource, sourceID)
			if err != nil {
				return err
			}
		}
		if source.Text("state") != "Enabled" || source.Text("status") != "Ready" {
			return output.Failure(output.Conflict, "The template source must be Enabled and Ready.")
		}
		volumeID := sourceID
		beforeVolume := source
		if isSnapshot {
			volumeID = source.Text("volumeUuid")
			if !management.IsUUID(volumeID) || !management.IsUUID(source.Text("treeUuid")) {
				return output.Failure(output.API, "The snapshot did not identify its volume and snapshot tree.")
			}
			beforeVolume, err = cli.Get(ctx, management.Volumes, volumeID)
			if err != nil {
				return err
			}
		}
		size, valid := beforeVolume["size"].(int64)
		if !valid || size < 0 {
			return output.Failure(output.API, "The source volume omitted its capacity.")
		}
		stableVolume := management.Inventory{"size": size, "status": beforeVolume.Text("status"),
			"primaryStorageUuid": beforeVolume.Text("primaryStorageUuid"), "vmInstanceUuid": beforeVolume.Text("vmInstanceUuid")}
		if err := requireUnusedResource(ctx, cli, management.Images, id); err != nil {
			return err
		}
		storage, err := resolveImageStorages(ctx, cli, *destinations, *exact, true)
		if err != nil {
			return err
		}
		target := management.Inventory{"name": *name, "mediaType": "DataVolumeTemplate"}
		var desc *string
		if flags.Changed("description") {
			desc, target["description"] = description, *description
		}
		scope := management.Inventory{"name": *name, "sourceUuid": sourceID, "volumeUuid": volumeID, "backupStorageUuids": storage}
		storageLabel := strings.Join(storage, ", ")
		if len(storage) == 0 {
			scope["automaticBackupStorage"] = true
			storageLabel = "server-selected backup storage"
		}
		result := serviceActionResult{Operation: operation, Kind: "image", UUID: id, Status: "skipped", Target: scope}
		if *preview {
			return o.printImageAction(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Create", contextName, "image "+id+" from "+sourceKind+" "+sourceID+" on "+storageLabel, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printImageAction(cmd, result, columns)
		}
		request := param.CreateDataVolumeTemplateFromVolumeParam{
			BaseParam: param.BaseParam{UserTags: *userTags, SystemTags: *systemTags},
			Params: param.CreateDataVolumeTemplateFromVolumeParamDetail{
				Name: *name, Description: desc, BackupStorageUuids: storage, ResourceUuid: &id, TagUuids: *tags,
			},
		}
		outcome, err := cli.CreateDataVolumeTemplate(ctx, sourceID, isSnapshot, request)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := verifyImageImport(ctx, cli, id, target, storage)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		afterVolume, err := cli.Get(ctx, management.Volumes, volumeID)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if !offeringMatches(afterVolume, stableVolume) {
			return o.reportServiceFailure(cmd, result, output.Failure(output.Conflict, "The source volume changed during template creation."), true)
		}
		if isSnapshot {
			after, err := cli.Get(ctx, resource, sourceID)
			if err != nil {
				return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
			}
			for _, field := range []string{"volumeUuid", "treeUuid", "status"} {
				if source.Text(field) != after.Text(field) {
					return o.reportServiceFailure(cmd, result, output.Failure(output.Conflict, "The source snapshot changed during template creation."), true)
				}
			}
		}
		result.Status, result.Resource = "succeeded", observed
		return o.printImageAction(cmd, result, columns)
	}
	return cmd
}
