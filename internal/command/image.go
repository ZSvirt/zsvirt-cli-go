package command

import (
	"context"
	"io"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const imageActionFields = "uuid name description mediaType guestOsType architecture platform format state status size system virtio"

func (o *options) imageCommand() *cobra.Command {
	root := &cobra.Command{Use: "image", Short: "Manage image backup storage copies"}
	addActionPreviewFlags(root)
	root.AddCommand(o.imageMutation("recover"), o.syncImageCommand())
	root.AddCommand(o.createDataVolumeTemplateCommand("volume"), o.createDataVolumeTemplateCommand("snapshot"))
	return root
}

func (o *options) imageMutation(action string) *cobra.Command {
	use := "image <name-or-uuid>"
	if action == "recover" {
		use = "recover <name-or-uuid>"
	}
	cmd := &cobra.Command{Use: use, Short: action + " an image and verify its inventory", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var storage []string
	var deleteMode string
	if action != "update" {
		flags.StringSliceVar(&storage, "backup-storage", nil, "Backup storage names or UUIDs (all eligible copies when omitted)")
	}
	if action == "delete" {
		flags.StringVar(&deleteMode, "delete-mode", "Permissive", "Server deletion mode (Permissive)")
	}
	change := management.ImageChange{}
	update := &change.Update
	var description, guestOS, media, format, platform, arch string
	var system, virtio bool
	if action == "update" {
		flags.StringVar(&update.Name, "name", "", "New image name")
		flags.StringVarP(&description, "description", "d", "", "New image description")
		flags.StringVar(&guestOS, "guest-os-type", "", "Guest operating system type")
		flags.StringVar(&media, "media-type", "", "Image media type")
		flags.StringVar(&format, "format", "", "Image format")
		flags.StringVar(&platform, "platform", "", "Image platform")
		flags.StringVar(&arch, "architecture", "", "Image architecture")
		flags.BoolVar(&system, "system", false, "Set the system image flag")
		flags.BoolVar(&virtio, "virtio", false, "Set VirtIO support")
	}
	exact := flags.Bool("uuid-only", false, "Require UUIDs for image and storage selectors")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, submission and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the image action")
	preview := flags.Bool("dry-run", false, "Verify the selected image and backup storage scope without writing")
	if action == "update" || action == "recover" {
		flags.StringSlice("fields", nil, "Select image or operation columns in table output")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.imageActionColumns(cmd)
		if err != nil {
			return err
		}
		if strings.TrimSpace(args[0]) == "" || *timeout <= 0 || action == "delete" && deleteMode != "Permissive" {
			return output.Failure(output.Usage, "Specify an image, a positive timeout and Permissive deletion where applicable.")
		}
		target := management.Inventory{}
		if action == "update" {
			for _, item := range []struct {
				flag, field, value string
				destination        **string
			}{
				{"description", "description", description, &update.Description},
				{"guest-os-type", "guestOsType", guestOS, &update.GuestOsType},
				{"media-type", "mediaType", media, &update.MediaType}, {"format", "format", format, &update.Format},
				{"platform", "platform", platform, &update.Platform}, {"architecture", "architecture", arch, &update.Architecture},
			} {
				if flags.Changed(item.flag) {
					*item.destination, target[item.field] = &item.value, item.value
				}
			}
			if flags.Changed("name") {
				if strings.TrimSpace(update.Name) == "" {
					return output.Failure(output.Usage, "The image name cannot be empty.")
				}
				target["name"] = update.Name
			}
			if flags.Changed("system") {
				update.System, target["system"] = &system, system
			}
			if flags.Changed("virtio") {
				update.Virtio, target["virtio"] = &virtio, virtio
			}
			if len(target) == 0 || !validImageMetadata(target) {
				return output.Failure(output.Usage, "Specify supported image metadata fields.")
			}
		}
		if err := o.requireConfirmation(cmd, action+" image", *preview, *yes); err != nil {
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
		row, err := cli.Resolve(ctx, management.Images, args[0], *exact)
		if err != nil {
			return err
		}
		id := row.Text("uuid")
		if !management.IsUUID(args[0]) {
			row, err = cli.Get(ctx, management.Images, id)
			if err != nil {
				return err
			}
		}
		copies, err := readImageReplicaStates(row)
		if err != nil {
			return err
		}
		var selected []string
		if action != "update" {
			selected, err = resolveImageStorages(ctx, cli, storage, *exact, false)
			if err != nil {
				return err
			}
			change.Storage, err = selectImageReplicas(action, copies, selected)
			if err != nil {
				return err
			}
			target["backupStorageUuids"] = change.Storage
			target["backupStorageStates"] = copies
		}
		result := serviceActionResult{Operation: action, Kind: "image", UUID: id, Status: "skipped", Target: target}
		if *preview || action == "update" && offeringMatches(row, target) || action != "update" && len(change.Storage) == 0 {
			return o.printImageAction(cmd, result, columns)
		}
		scope := "image " + id
		if len(change.Storage) != 0 {
			scope += " on backup storage " + strings.Join(change.Storage, ", ")
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printImageAction(cmd, result, columns)
		}
		if action != "update" && !*yes {
			fresh, err := cli.Get(ctx, management.Images, id)
			if err != nil {
				return err
			}
			observed, err := readImageReplicaStates(fresh)
			if err != nil {
				return err
			}
			if !maps.Equal(copies, observed) {
				return output.Failure(output.Conflict, "The selected image copies changed during confirmation.")
			}
		}
		outcome, err := cli.ChangeImage(ctx, action, id, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		after, err := verifyImageMutation(ctx, cli, action, row, result, copies, change.Storage)
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", after
		return o.printImageAction(cmd, result, columns)
	}
	return cmd
}

func validImageMetadata(row management.Inventory) bool {
	for _, group := range []struct {
		field   string
		allowed []string
	}{
		{"mediaType", []string{"RootVolumeTemplate", "ISO", "DataVolumeTemplate"}},
		{"format", []string{"raw", "qcow2", "iso"}},
		{"platform", vmPlatforms},
		{"architecture", []string{"x86_64", "aarch64", "mips64el", "loongarch64"}},
	} {
		if value, exists := row[group.field]; exists {
			text, _ := value.(string)
			if !slices.Contains(group.allowed, text) {
				return false
			}
		}
	}
	return true
}

func resolveImageStorages(ctx context.Context, cli *management.InventoryClient, selectors []string, exact, importing bool) ([]string, error) {
	ids := make([]string, 0, len(selectors))
	for _, selector := range selectors {
		if strings.TrimSpace(selector) == "" {
			return nil, output.Failure(output.Usage, "Backup storage selectors cannot be empty.")
		}
		row, err := cli.Resolve(ctx, management.BackupStorages, selector, exact)
		if err != nil {
			return nil, err
		}
		if importing {
			capacity, valid := row["availableCapacity"].(int64)
			if row.Text("status") != "Connected" || !valid || capacity <= 0 {
				return nil, output.Failure(output.Conflict, "Image import requires connected backup storage with positive available capacity.")
			}
		}
		id := strings.ToLower(row.Text("uuid"))
		if slices.Contains(ids, id) {
			return nil, output.Failure(output.Usage, "Choose distinct backup storage UUIDs.")
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids, nil
}

func readImageReplicaStates(row management.Inventory) (map[string]string, error) {
	id := row.Text("uuid")
	raw, ok := row["backupStorageRefs"].([]any)
	if !ok {
		return nil, output.Failure(output.API, "Image inventory omitted its backup storage copies.")
	}
	copies := make(map[string]string, len(raw))
	for _, value := range raw {
		fields, _ := value.(map[string]any)
		ref := management.Inventory(fields)
		storage, status := strings.ToLower(ref.Text("backupStorageUuid")), ref.Text("status")
		if !management.IsUUID(storage) || copies[storage] != "" || status == "" ||
			!strings.EqualFold(ref.Text("imageUuid"), id) {
			return nil, output.Failure(output.API, "An image copy has an invalid owner, state or backup storage.")
		}
		copies[storage] = status
	}
	return copies, nil
}

func selectImageReplicas(action string, copies map[string]string, requested []string) ([]string, error) {
	targets := requested
	if len(targets) == 0 {
		for id, status := range copies {
			if action == "delete" || status == "Deleted" {
				targets = append(targets, id)
			}
		}
		slices.Sort(targets)
	}
	selected := []string{}
	for _, id := range targets {
		status, exists := copies[id]
		if !exists {
			return nil, output.Failure(output.Conflict, "The selected backup storage does not hold a copy of the image.")
		}
		if action == "delete" && status == "Deleted" || action == "recover" && status == "Ready" {
			continue
		}
		switch action {
		case "delete":
			if status != "Ready" && status != "Error" {
				return nil, output.Failure(output.Conflict, "Wait for image copy operations to finish before deleting the image.")
			}
		case "recover", "expunge":
			if status != "Deleted" {
				return nil, output.Failure(output.Conflict, "Recovery and permanent removal require a Deleted image copy.")
			}
		}
		selected = append(selected, id)
	}
	return selected, nil
}

func verifyImageMutation(ctx context.Context, cli *management.InventoryClient, action string, prior management.Inventory, result serviceActionResult, before map[string]string, selected []string) (management.Inventory, error) {
	image, err := cli.Get(ctx, management.Images, result.UUID)
	if err != nil {
		if output.Describe(err).Code == output.NotFound && (action == "delete" || action == "expunge") && len(selected) == len(before) {
			return nil, nil
		}
		return nil, err
	}
	after, err := readImageReplicaStates(image)
	if err != nil {
		return nil, err
	}
	if action == "update" {
		size, valid := prior["size"].(int64)
		if !valid || !offeringMatches(image, result.Target) || image["size"] != size {
			return nil, output.Failure(output.Conflict, "Image metadata or capacity differs from the expected result.")
		}
	}
	if !imageReplicaChangeMatches(action, before, after, selected) {
		return nil, output.Failure(output.Conflict, "Image storage copies differ from the expected result.")
	}
	if action == "recover" && image.Text("status") != "Ready" {
		return nil, output.Failure(output.Conflict, "The recovered image did not report Ready.")
	}
	if action == "delete" && len(after) != 0 && allDeleted(after) && image.Text("status") != "Deleted" {
		return nil, output.Failure(output.Conflict, "The image and its deleted storage copies disagree.")
	}
	if (action == "delete" || action == "expunge") && len(after) == 0 {
		return nil, output.Failure(output.Conflict, "The image remains visible without its storage copies.")
	}
	return projectImageAction(image, after), nil
}

func imageReplicaChangeMatches(action string, before, after map[string]string, selected []string) bool {
	for id, state := range before {
		observed, ok := after[id]
		if !slices.Contains(selected, id) {
			if !ok || observed != state {
				return false
			}
		} else {
			switch action {
			case "delete":
				if ok && observed != "Deleted" {
					return false
				}
			case "expunge":
				if ok {
					return false
				}
			case "recover":
				if observed != "Ready" {
					return false
				}
			}
		}
	}
	for id := range after {
		if _, exists := before[id]; !exists {
			return false
		}
	}
	return true
}

func allDeleted(copies map[string]string) bool {
	for _, state := range copies {
		if state != "Deleted" {
			return false
		}
	}
	return true
}

func projectImageAction(row management.Inventory, copies map[string]string) management.Inventory {
	result := simpleListRow(row, management.Images, strings.Fields(imageActionFields))
	result["backupStorageStates"] = copies
	return result
}

func (o *options) imageActionColumns(cmd *cobra.Command, scope ...string) ([]string, error) {
	return o.actionColumns(cmd, strings.Fields(imageActionFields+" backupStorageStates backupStorageUuids"), scope...)
}

func (o *options) printImageAction(cmd *cobra.Command, result serviceActionResult, columns []string) error {
	if columns == nil {
		return o.printServiceAction(cmd, result)
	}
	return o.print(cmd, result, func(w io.Writer) error {
		action := management.Inventory{"uuid": result.UUID, "operation": result.Operation,
			"operationStatus": result.Status, "outcome": result.Outcome}
		maps.Copy(action, result.Target)
		return printActionTable(w, columns, result.Resource, action)
	})
}
