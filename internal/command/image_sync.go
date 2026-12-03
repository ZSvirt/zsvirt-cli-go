package command

import (
	"context"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) syncImageCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "sync <name-or-uuid>", Short: "Sync the selected ImageStore's image metadata", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	storage := flags.String("image-storage", "", "Exact ImageStore name or UUID when the image has multiple copies")
	exact := flags.Bool("uuid-only", false, "Require UUIDs for resource selectors")
	yes := flags.BoolP("yes", "y", false, "Confirm syncing metadata for the entire ImageStore")
	preview := flags.Bool("dry-run", false, "Verify the ImageStore scope without writing")
	timeout := flags.Duration("request-timeout", 5*time.Minute, "Deadline for lookup, sync task and readback")
	flags.StringSlice("fields", nil, "Select image or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.imageActionColumns(cmd, "imageStoreUuid", "scope")
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" || flags.Changed("image-storage") && strings.TrimSpace(*storage) == "" {
			return output.Failure(output.Usage, "Specify an image, a nonempty ImageStore selector when supplied, and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, "ImageStore metadata sync", *preview, *yes); err != nil {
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
		image, err := cli.Resolve(ctx, management.Images, args[0], *exact)
		if err != nil {
			return err
		}
		id := image.Text("uuid")
		if !management.IsUUID(args[0]) {
			image, err = cli.Get(ctx, management.Images, id)
			if err != nil {
				return err
			}
		}
		copies, err := readImageReplicaStates(image)
		if err != nil {
			return err
		}
		selector := *storage
		inferred := selector == ""
		if inferred {
			if len(copies) != 1 {
				return output.Failure(output.Conflict, "Specify --image-storage when an image has zero or multiple storage copies.")
			}
			for uuid := range copies {
				selector = uuid
			}
		}
		store, err := cli.Resolve(ctx, management.BackupStorages, selector, *exact)
		if err != nil {
			return err
		}
		if store.Text("type") != "ImageStoreBackupStorage" || store.Text("status") != "Connected" {
			return output.Failure(output.Conflict, "Metadata sync requires a connected ImageStore backup storage.")
		}
		storeID := store.Text("uuid")
		storeKey := strings.ToLower(storeID)
		expectedCopy := copies[storeKey]
		switch expectedCopy {
		case "", "Ready":
		case "Deleted":
			return output.Failure(output.Conflict, "The selected ImageStore already has a Deleted copy. Use image recover for that copy.")
		default:
			return output.Failure(output.Conflict, "The selected ImageStore already has a copy that is not Ready. Check that copy before syncing metadata.")
		}
		result := serviceActionResult{Operation: "sync", Kind: "image", UUID: id, Status: "skipped",
			Target: management.Inventory{"imageStoreUuid": storeID, "scope": "all image metadata on this ImageStore"}}
		if *preview {
			return o.printImageAction(cmd, result, columns)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Sync all image metadata on ImageStore", contextName, storeID, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printImageAction(cmd, result, columns)
		}
		currentStore, err := cli.Get(ctx, management.BackupStorages, storeID)
		if err != nil {
			return err
		}
		if currentStore.Text("type") != "ImageStoreBackupStorage" || currentStore.Text("status") != "Connected" {
			return output.Failure(output.Conflict, "The selected ImageStore is no longer connected or has changed type.")
		}
		current, err := cli.Get(ctx, management.Images, id)
		if err != nil {
			return err
		}
		currentCopies, err := readImageReplicaStates(current)
		if err != nil {
			return err
		}
		if currentCopies[storeKey] != expectedCopy || inferred && len(currentCopies) != 1 {
			return output.Failure(output.Conflict, "The selected image copy or inferred ImageStore changed before submission. Check the image copies before syncing.")
		}
		outcome, err := cli.SyncImageStore(ctx, storeID)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := cli.Get(ctx, management.Images, id)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		observedCopies, err := readImageReplicaStates(observed)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		if observedCopies[storeKey] != "Ready" {
			err := output.Failure(output.Conflict, "The selected image has no Ready copy on the synced ImageStore.")
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", projectImageAction(observed, observedCopies)
		return o.printImageAction(cmd, result, columns)
	}
	return cmd
}
