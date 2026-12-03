package command

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type dataVolumeResult struct {
	Operation string               `json:"operation" yaml:"operation"`
	UUID      string               `json:"uuid" yaml:"uuid"`
	VMUUID    string               `json:"vmUuid,omitempty" yaml:"vmUuid,omitempty"`
	SizeBytes int64                `json:"sizeBytes,omitempty" yaml:"sizeBytes,omitempty"`
	Status    string               `json:"status" yaml:"status"`
	Outcome   string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Volume    management.Inventory `json:"volume,omitempty" yaml:"volume,omitempty"`
}

func (o *options) volumeCommand() *cobra.Command {
	root := &cobra.Command{Use: "volume", Short: "Manage data volumes"}
	addActionPreviewFlags(root)
	root.AddCommand(o.dataVolumeAction("attach", false), o.dataVolumeAction("detach", false), o.dataVolumeAction("resize", false),
		o.dataVolumeAction("recover", false), o.backupCommand("volume-backup"))
	return root
}

func (o *options) dataVolumeAction(operation string, vmFirst bool) *cobra.Command {
	cmd := &cobra.Command{Use: operation + " <name-or-uuid>", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var size, id, vm, volume, offering, storage, host, description string
	var exact bool
	var tagIDs []string
	var tags param.BaseParam
	switch operation {
	case "create":
		cmd.Use, cmd.Short = "volume <name>", "Create one data volume with an exact UUID"
		flags.StringVar(&id, "resource-uuid", "", "Required UUID for the new volume")
		flags.StringVar(&offering, "disk-offering", "", "Exact disk offering UUID")
		flags.StringVar(&storage, "primary-storage", "", "Exact primary storage UUID")
		flags.StringVar(&host, "host", "", "Exact host UUID for explicit LocalStorage placement")
		flags.StringVarP(&description, "description", "d", "", "Volume description")
		flags.StringSliceVar(&tagIDs, "tag", nil, "Existing simple tag UUIDs")
		flags.StringSliceVar(&tags.UserTags, "user-tag", nil, "User tags to bind to the volume")
		flags.StringSliceVar(&tags.SystemTags, "system-tag", nil, "System tags to pass to the server")
		flags.BoolVar(&exact, "uuid-only", false, "Use exact UUIDs with a fixed JSON creation result")
	case "attach":
		cmd.Short = "Attach a data volume to an exact VM"
	case "detach":
		cmd.Short = "Detach a data volume from an exact VM"
	case "resize":
		cmd.Short = "Grow a data volume or the root volume of a stopped VM"
		flags.StringVar(&vm, "instance", "", "Exact owning VM UUID for root volume resize")
	case "delete":
		cmd.Use, cmd.Short = "volume <name-or-uuid>", "Delete a detached data volume under the server's policy"
	case "expunge":
		cmd.Use, cmd.Short = "volume <name-or-uuid>", "Permanently remove a deleted data volume"
	case "recover":
		cmd.Short = "Recover a data volume still in Deleted status"
	}
	if vmFirst {
		cmd.Use = operation + "-volume <vm-name-or-uuid>"
		flags.StringVar(&volume, "volume", "", "Data volume name or UUID")
	} else if operation == "attach" || operation == "detach" {
		flags.StringVar(&vm, "instance", "", "Exact VM UUID")
	}
	if operation == "create" || operation == "resize" {
		flags.StringVar(&size, "size", "", "Positive size in bytes or using a binary suffix, for example 20G")
	}
	if operation != "create" {
		flags.BoolVar(&exact, "uuid-only", false, "Require an exact volume UUID")
	}
	if operation == "attach" || operation == "detach" || operation == "resize" || operation == "recover" {
		flags.StringSlice("fields", nil, "Select volume or operation columns in table output")
	}
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, submission and readback")
	yes := flags.BoolP("yes", "y", false, "Confirm the data volume operation")
	dryRun := flags.Bool("dry-run", false, "Verify the intended change without writing")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, diskColumns, "vmUuid")
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" {
			return output.Failure(output.Usage, "Expected a volume target and positive request timeout.")
		}
		selector := args[0]
		if vmFirst {
			vm, selector = args[0], volume
			if strings.TrimSpace(volume) == "" || exact && (!management.IsUUID(vm) || !management.IsUUID(volume)) {
				return output.Failure(output.Usage, "Specify --volume and provide both UUIDs when using --uuid-only.")
			}
		}
		exactCreate := exact && operation == "create"
		if err := o.requireExactCreation(exactCreate, *dryRun, *yes); err != nil {
			return err
		}
		change := management.VolumeChange{VMID: vm, HostID: host, ExactCreate: exactCreate}
		if operation == "resize" && flags.Changed("instance") && !management.IsUUID(vm) {
			return output.Failure(output.Usage, "Root volume resize requires an exact --instance UUID when supplied.")
		}
		if operation == "resize" || flags.Changed("size") {
			var err error
			change.Bytes, err = parseVolumeSize(size)
			if err != nil {
				return err
			}
		}
		if operation == "create" {
			if flags.Changed("tag") && len(tagIDs) == 0 ||
				flags.Changed("user-tag") && len(tags.UserTags) == 0 ||
				flags.Changed("system-tag") && len(tags.SystemTags) == 0 {
				return output.Failure(output.Usage, "Provide at least one value for each supplied tag option.")
			}
			if err := validateVolumeCreationTags(tagIDs, tags); err != nil {
				return err
			}
			if !management.IsUUID(id) || flags.Changed("primary-storage") && !management.IsUUID(storage) ||
				flags.Changed("disk-offering") && !management.IsUUID(offering) {
				return output.Failure(output.Usage, "Volume creation requires an exact new UUID and exact UUIDs for any selected storage or offering.")
			}
			if (offering == "") == (change.Bytes == 0) {
				return output.Failure(output.Usage, "Specify one of --disk-offering and --size.")
			}
			if flags.Changed("host") && (!management.IsUUID(host) || storage == "") {
				return output.Failure(output.Usage, "--host requires an exact host UUID and --primary-storage.")
			}
			detail := param.CreateDataVolumeParamDetail{Name: args[0], ResourceUuid: &id, TagUuids: tagIDs}
			if change.Bytes > 0 {
				detail.DiskSize = &change.Bytes
			} else {
				detail.DiskOfferingUuid = &offering
			}
			if storage != "" {
				detail.PrimaryStorageUuid = &storage
			}
			if flags.Changed("description") {
				detail.Description = &description
			}
			change.Create = param.CreateDataVolumeParam{BaseParam: tags, Params: detail}
		} else if !vmFirst && (operation == "attach" || operation == "detach") && !management.IsUUID(vm) {
			return output.Failure(output.Usage, "Volume attachment changes require an exact --instance UUID.")
		}
		if err := o.requireConfirmation(cmd, "volume "+operation, *dryRun, *yes); err != nil {
			return err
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
		if vmFirst && !management.IsUUID(vm) {
			resolved, err := client.Resolve(ctx, management.Instances, vm, exact)
			if err != nil {
				return err
			}
			change.VMID = resolved.Text("uuid")
		}
		selectedID, skip, err := checkVolumeChange(ctx, client, operation, id, selector, exact, &change)
		if err != nil {
			return err
		}
		result := dataVolumeResult{Operation: operation, UUID: selectedID, VMUUID: change.VMID, SizeBytes: change.Bytes, Status: "skipped"}
		if *dryRun || skip {
			if exactCreate {
				return o.printExactVolumeCreation(cmd, selectedID, "skipped")
			}
			return o.printVolumeAction(cmd, result, columns)
		}
		if !*yes {
			target := "data volume " + selectedID
			if change.RootResize {
				target = fmt.Sprintf("root volume %s of VM %s to %d bytes", selectedID, change.VMID, change.Bytes)
			} else if operation == "detach" {
				target += " from VM " + change.VMID
			} else if change.VMID != "" {
				target += " to VM " + change.VMID
			} else if change.Bytes > 0 {
				target += fmt.Sprintf(" (%d bytes)", change.Bytes)
			}
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printVolumeAction(cmd, result, columns)
			}
		}
		if change.RootResize {
			volume, err := client.Get(ctx, management.Volumes, selectedID)
			if err != nil {
				return err
			}
			skip, err := checkRootVolumeResize(ctx, client, volume, &change)
			if err != nil {
				return err
			}
			if skip {
				return o.printVolumeAction(cmd, result, columns)
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := client.ChangeVolume(ctx, operation, selectedID, change)
		if err == nil && (len(tagIDs) != 0 || len(tags.UserTags) != 0) {
			if readErr := verifyResourceTagBindings(ctx, client, selectedID, []string{"VolumeVO"}, tagIDs, tags.UserTags); readErr != nil {
				outcome.Unknown = true
				err = &output.Error{Code: output.Describe(readErr).Code, Phase: "resource",
					Message: "The new volume's requested tag bindings could not be confirmed. Read back the same volume UUID and its tags before retrying."}
			}
		}
		if err != nil {
			if exactCreate {
				return err
			}
			result.Status = "failed"
			if outcome.Unknown {
				result.Outcome = "unknown"
			}
			if o.format == "json" || o.format == "yaml" {
				if printErr := o.printVolumeAction(cmd, result, nil); printErr != nil {
					return printErr
				}
			}
			return err
		}
		if exactCreate {
			return o.printExactVolumeCreation(cmd, selectedID, "succeeded")
		}
		if outcome.Inventory != nil {
			result.Volume, err = diskListRow(outcome.Inventory)
			if err != nil {
				return err
			}
		}
		result.Status = "succeeded"
		return o.printVolumeAction(cmd, result, columns)
	}
	return cmd
}

func checkVolumeChange(ctx context.Context, client *management.InventoryClient, operation, id, selector string, exact bool, change *management.VolumeChange) (string, bool, error) {
	if operation == "create" {
		if _, err := client.Get(ctx, management.Volumes, id); err == nil {
			return "", false, output.Failure(output.Conflict, "A volume already uses the selected UUID.")
		} else if output.Describe(err).Code != output.NotFound {
			return "", false, err
		}
		if offering := change.Create.Params.DiskOfferingUuid; offering != nil {
			row, err := client.Get(ctx, management.DiskOfferings, *offering)
			if err != nil {
				return "", false, err
			}
			if change.ExactCreate {
				change.Bytes, _ = row["diskSize"].(int64)
				if change.Bytes <= 0 {
					return "", false, output.Failure(output.API, "The disk offering does not report usable capacity.")
				}
			}
		}
		if storage := change.Create.Params.PrimaryStorageUuid; storage != nil {
			row, err := client.Get(ctx, management.PrimaryStorages, *storage)
			if err != nil {
				return "", false, err
			}
			if err := validateDataVolumeHost(ctx, client, row, change.HostID); err != nil {
				return "", false, err
			}
		}
		for _, id := range change.Create.Params.TagUuids {
			pattern, err := client.Get(ctx, management.TagPatterns, id)
			if err != nil {
				return "", false, err
			}
			if pattern.Text("type") != "simple" {
				return "", false, output.Failure(output.Conflict, "Volume creation requires simple tag pattern UUIDs.")
			}
		}
		return id, false, nil
	}
	row, err := client.Resolve(ctx, management.Volumes, selector, exact)
	if err != nil {
		return "", false, err
	}
	id = row.Text("uuid")
	if operation == "resize" && strings.EqualFold(row.Text("type"), "Root") {
		skip, err := checkRootVolumeResize(ctx, client, row, change)
		return id, skip, err
	}
	if !strings.EqualFold(row.Text("type"), "Data") {
		return "", false, output.Failure(output.Conflict, "This operation requires a data volume.")
	}
	if operation == "resize" {
		if change.VMID != "" {
			return "", false, output.Failure(output.Usage, "--instance for resize applies to root volumes.")
		}
		current, ok := row["size"].(int64)
		if !ok || current <= 0 {
			return "", false, output.Failure(output.API, "The volume does not report usable capacity.")
		}
		if change.Bytes < current {
			return "", false, output.Failure(output.Conflict, "The requested size would shrink the data volume.")
		}
		return id, change.Bytes == current, nil
	}
	if shareable, _ := row["isShareable"].(bool); shareable {
		return "", false, output.Failure(output.Conflict, "This operation requires a single-attachment data volume.")
	}
	owner := row.Text("vmInstanceUuid")
	if operation == "delete" || operation == "recover" || operation == "expunge" {
		if owner != "" {
			return "", false, output.Failure(output.Conflict, "Volume deletion or recovery requires a detached volume.")
		}
		deleted := strings.EqualFold(row.Text("status"), "Deleted")
		if operation == "delete" {
			if deleted {
				return id, true, nil
			}
			if status := row.Text("status"); !strings.EqualFold(status, "Ready") && !strings.EqualFold(status, "NotInstantiated") {
				return "", false, output.Failure(output.Conflict, "Volume deletion requires Ready or NotInstantiated status.")
			}
		} else if !deleted {
			return "", false, output.Failure(output.Conflict, "Volume recovery or expunge requires Deleted status.")
		}
		return id, false, nil
	}
	if owner != "" && !strings.EqualFold(owner, change.VMID) {
		return "", false, output.Failure(output.Conflict, "The data volume is attached to a different VM.")
	}
	if operation == "attach" && owner != "" || operation == "detach" && owner == "" {
		return id, true, nil
	}
	vm, err := client.Get(ctx, management.Instances, change.VMID)
	if err != nil {
		return "", false, err
	}
	if state := vm.Text("state"); !strings.EqualFold(state, "Running") && !strings.EqualFold(state, "Stopped") {
		return "", false, output.Failure(output.Conflict, "Volume attachment changes require a Running or Stopped VM.")
	}
	return id, false, nil
}

func checkRootVolumeResize(ctx context.Context, client *management.InventoryClient, volume management.Inventory, change *management.VolumeChange) (bool, error) {
	id, owner := volume.Text("uuid"), volume.Text("vmInstanceUuid")
	if !strings.EqualFold(volume.Text("type"), "Root") {
		return false, output.Failure(output.Conflict, "The selected volume is no longer a root volume.")
	}
	if !management.IsUUID(owner) || change.VMID != "" && !strings.EqualFold(owner, change.VMID) {
		return false, output.Failure(output.Conflict, "The root volume does not identify the selected VM.")
	}
	vm, err := client.Get(ctx, management.Instances, owner)
	if err != nil {
		return false, err
	}
	if !strings.EqualFold(vm.Text("rootVolumeUuid"), id) || !strings.EqualFold(vm.Text("state"), "Stopped") ||
		!strings.EqualFold(volume.Text("status"), "Ready") || strings.EqualFold(volume.Text("state"), "Disabled") {
		return false, output.Failure(output.Conflict, "Resize requires the ready root volume of a stopped VM.")
	}
	current, _ := volume["size"].(int64)
	if current <= 0 {
		return false, output.Failure(output.API, "The root volume does not report usable capacity.")
	}
	change.RootResize, change.VMID = true, owner
	if change.Bytes == current {
		return true, nil
	}
	// The root resize API requires a 4 MiB increase and rounds up to a 4 MiB boundary.
	const unit = 4 << 20
	if change.Bytes < current || change.Bytes-current < unit {
		return false, output.Failure(output.Conflict, "Increase the root volume capacity by at least 4 MiB.")
	}
	if change.Bytes > math.MaxInt64-(unit-1) {
		return false, output.Failure(output.Usage, "The rounded root volume capacity is too large.")
	}
	change.Bytes = ((change.Bytes + unit - 1) / unit) * unit
	return false, nil
}

func validateVolumeCreationTags(ids []string, tags param.BaseParam) error {
	if err := validateTagInputs(ids, tags); err != nil {
		return err
	}
	for _, value := range tags.SystemTags {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(value)), "localstorage::hostuuid::") {
			return output.Failure(output.Usage, "Use --host with --primary-storage to select a LocalStorage host.")
		}
	}
	return nil
}

func validateDataVolumeHost(ctx context.Context, client *management.InventoryClient, storage management.Inventory, hostID string) error {
	local := strings.EqualFold(storage.Text("type"), "LocalStorage")
	if hostID == "" {
		if local {
			return output.Failure(output.Conflict, "Creating a volume on LocalStorage requires --host.")
		}
		return nil
	}
	if !local {
		return output.Failure(output.Conflict, "--host is supported only for LocalStorage placement.")
	}
	host, err := client.Get(ctx, management.Hosts, hostID)
	if err != nil {
		return err
	}
	attached, err := storageAttachments(storage, primaryStorage)
	if err != nil {
		return err
	}
	if !strings.EqualFold(host.Text("state"), "Enabled") || !strings.EqualFold(host.Text("status"), "Connected") ||
		!slices.Contains(attached, strings.ToLower(host.Text("clusterUuid"))) {
		return output.Failure(output.Conflict, "Select an enabled, connected host in a cluster attached to the LocalStorage.")
	}
	return nil
}

func (o *options) printVolumeAction(cmd *cobra.Command, result dataVolumeResult, columns []string) error {
	return o.print(cmd, result, func(w io.Writer) error {
		if columns != nil {
			row := management.Inventory{"uuid": result.UUID, "vmUuid": result.VMUUID,
				"operation": result.Operation, "operationStatus": result.Status, "outcome": result.Outcome}
			if result.SizeBytes > 0 {
				row["sizeBytes"] = result.SizeBytes
			}
			return printActionTable(w, columns, result.Volume, row)
		}
		return output.YAML(w, result)
	})
}

func (o *options) printExactVolumeCreation(cmd *cobra.Command, id, status string) error {
	result := struct {
		Operation string `json:"operation"`
		Target    string `json:"targetUuid"`
		UUID      string `json:"uuid,omitempty"`
		Status    string `json:"status"`
	}{Operation: "create-volume", Target: id, Status: status}
	if status == "succeeded" {
		result.UUID = id
	}
	return o.print(cmd, result, nil)
}

func parseVolumeSize(value string) (int64, error) {
	size, valid := parseSizeBytes(value)
	if !valid || size == 0 {
		return 0, output.Failure(output.Usage, "Expected a positive volume size in bytes or an integer with a binary suffix.")
	}
	return size, nil
}

func parseSizeBytes(value string) (int64, bool) {
	value = strings.TrimSpace(value)
	number, suffix := value, ""
	if cut := strings.IndexFunc(value, func(r rune) bool { return r < '0' || r > '9' }); cut >= 0 {
		number, suffix = value[:cut], strings.ToUpper(strings.TrimSpace(value[cut:]))
	}
	factor := map[string]int64{
		"": 1, "B": 1, "K": 1 << 10, "KB": 1 << 10, "KIB": 1 << 10,
		"M": 1 << 20, "MB": 1 << 20, "MIB": 1 << 20,
		"G": 1 << 30, "GB": 1 << 30, "GIB": 1 << 30,
		"T": 1 << 40, "TB": 1 << 40, "TIB": 1 << 40,
		"P": 1 << 50, "PB": 1 << 50, "PIB": 1 << 50,
	}[suffix]
	count, err := strconv.ParseInt(number, 10, 64)
	if err != nil || factor == 0 || count > math.MaxInt64/factor {
		return 0, false
	}
	return count * factor, true
}
