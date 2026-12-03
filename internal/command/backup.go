package command

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const backupColumns = "name uuid volumeUuid vmInstanceUuid groupUuid state status type mode size description"

type backupPlan struct {
	operation, selector, id, name, storage, volume, instance, offering, memory, strategy, mode string
	cpu                                                                                        int
	networks                                                                                   []string
	legacyNetworks                                                                             bool
	basicNetworks                                                                              []l3SettingTarget
	exact                                                                                      bool
	noNetwork                                                                                  bool
	placement                                                                                  vmCreationPlacement
	description                                                                                *string
	create                                                                                     management.BackupCreate
	restore                                                                                    param.CreateVmFromVmBackupParamDetail
	members                                                                                    []management.Inventory
}

type backupResult struct {
	Operation   string                 `json:"operation" yaml:"operation"`
	UUID        string                 `json:"uuid,omitempty" yaml:"uuid,omitempty"`
	GroupUUID   string                 `json:"groupUuid,omitempty" yaml:"groupUuid,omitempty"`
	VolumeUUID  string                 `json:"volumeUuid,omitempty" yaml:"volumeUuid,omitempty"`
	VMUUID      string                 `json:"vmUuid,omitempty" yaml:"vmUuid,omitempty"`
	StorageUUID string                 `json:"backupStorageUuid,omitempty" yaml:"backupStorageUuid,omitempty"`
	Status      string                 `json:"status" yaml:"status"`
	Outcome     string                 `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Retained    bool                   `json:"retained,omitempty" yaml:"retained,omitempty"`
	Backups     []management.Inventory `json:"backups,omitempty" yaml:"backups,omitempty"`
	Instance    management.Inventory   `json:"instance,omitempty" yaml:"instance,omitempty"`
}

func (o *options) backupCommand(operation string) *cobra.Command {
	var input backupPlan
	input.operation = operation
	cmd := &cobra.Command{Args: cobra.ExactArgs(1), Annotations: map[string]string{"name-output": "true"}}
	flags := cmd.Flags()
	var description string
	restore := operation == "create-from-backup" || operation == "revert-backup"
	schema := strings.Fields(backupColumns)
	if restore {
		schema = slices.Concat(vmColumns, []string{"groupUuid", "volumeUuid"})
	}
	switch operation {
	case "volume-backup", "vm-backup":
		cmd.Use = "backup <name-or-uuid>"
		cmd.Short = "Create a volume backup"
		if operation == "vm-backup" {
			cmd.Short = "Back up a VM and its eligible volumes"
		}
		flags.StringVar(&input.name, "name", "", "Backup name")
		flags.StringVar(&input.mode, "mode", "", "Backup mode (auto, full or incremental)")
		flags.StringVarP(&description, "description", "d", "", "Backup description")
		flags.StringVar(&input.id, "resource-uuid", "", "UUID of the new volume backup or VM backup group")
		flags.BoolVar(&input.exact, "uuid-only", false, "Require exact source and storage UUIDs")
	case "create-from-backup":
		cmd.Use, cmd.Short = "create-from-backup <group-uuid>", "Create a new VM from a backup group"
		flags.StringVar(&input.name, "name", "", "New VM name")
		flags.StringVar(&input.id, "resource-uuid", "", "UUID of the new VM")
		flags.StringVar(&input.offering, "instance-offering", "", "Compute offering name or UUID")
		flags.IntVar(&input.cpu, "cpu", 0, "CPU count instead of a compute offering")
		flags.StringVar(&input.memory, "memory", "", "Memory size to use with --cpu")
		flags.StringSliceVar(&input.networks, "port-group", nil, "Native port group names or UUIDs")
		flags.StringSlice("l3-network", nil, "Basic L3 network or native port group names or UUIDs")
		flags.BoolVar(&input.noNetwork, "no-network", false, "Create the restored VM without NICs")
		flags.StringVar(&input.placement.cluster, "cluster", "", "Destination cluster UUID")
		flags.StringVar(&input.placement.storage, "primary-storage", "", "Destination root primary storage UUID")
		flags.StringVarP(&description, "description", "d", "", "New VM description")
		flags.StringVar(&input.strategy, "strategy", "InstantStart", "VM creation strategy (InstantStart or CreateStopped)")
	case "revert-backup":
		cmd.Use, cmd.Short = "revert-backup <group-uuid>", "Restore the original VM from a backup group"
		flags.StringVar(&input.instance, "instance", "", "Required UUID of the stopped VM whose disks will be overwritten")
	case "delete-volume-backup":
		cmd.Use, cmd.Short = "volume-backup <uuid>", "Delete one volume backup by UUID"
		flags.StringVar(&input.volume, "volume", "", "Expected original volume UUID")
	case "delete-vm-backup":
		cmd.Use, cmd.Short = "vm-backup <group-uuid>", "Delete the members of a VM backup group"
		flags.StringVar(&input.instance, "instance", "", "Expected original VM UUID")
	}
	if operation != "delete-volume-backup" && operation != "delete-vm-backup" {
		flags.StringVar(&input.storage, "backup-storage", "", "Backup storage name or UUID")
		flags.StringSlice("fields", nil, "Select backup, VM or operation columns in table output")
	}
	dryRun := flags.Bool("dry-run", false, "Verify identities and readiness without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the backup operation")
	timeout := flags.Duration("request-timeout", 30*time.Minute, "Deadline for lookup, API job and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, schema, "vmUuid", "backupStorageUuid")
		if err != nil {
			return err
		}
		plan := input
		plan.selector = args[0]
		if *timeout <= 0 || strings.TrimSpace(plan.selector) == "" {
			return output.Failure(output.Usage, "Expected a backup target and a positive deadline.")
		}
		for _, option := range []struct{ flag, value string }{
			{"resource-uuid", plan.id}, {"backup-storage", plan.storage}, {"volume", plan.volume}, {"mode", plan.mode},
			{"instance-offering", plan.offering}, {"instance", plan.instance},
		} {
			if flags.Changed(option.flag) && strings.TrimSpace(option.value) == "" {
				return output.Failure(output.Usage, "--"+option.flag+" may not be empty.")
			}
		}
		if flags.Changed("description") {
			plan.description = &description
		}
		if flags.Changed("l3-network") {
			if flags.Changed("port-group") {
				return output.Failure(output.Usage, "Specify only one of --port-group and --l3-network.")
			}
			plan.networks, _ = flags.GetStringSlice("l3-network")
			plan.legacyNetworks = true
		}
		if plan.noNetwork && (flags.Changed("port-group") || flags.Changed("l3-network")) {
			return output.Failure(output.Usage, "Do not combine --no-network with a port group option.")
		}
		if flags.Changed("cluster") && !management.IsUUID(plan.placement.cluster) ||
			flags.Changed("primary-storage") && !management.IsUUID(plan.placement.storage) {
			return output.Failure(output.Usage, "Expected exact cluster and primary storage UUIDs.")
		}
		if err := plan.validateInput(); err != nil {
			return err
		}
		if err := o.requireConfirmation(cmd, operation, *dryRun, *yes); err != nil {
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
		result, err := plan.prepare(ctx, client)
		if err != nil {
			return err
		}
		if *dryRun {
			return o.printBackup(cmd, result, columns)
		}
		if !*yes {
			target := plan.selector
			if result.GroupUUID != "" {
				target = "group " + result.GroupUUID
			} else if result.UUID != "" {
				target = "backup " + result.UUID
			}
			if result.VMUUID != "" {
				target += " for VM " + result.VMUUID
			} else if result.VolumeUUID != "" {
				target += " for volume " + result.VolumeUUID
			}
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printBackup(cmd, result, columns)
			}
			if err := plan.placement.recheckBasicNetworks(ctx, client, plan.basicNetworks); err != nil {
				return err
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := plan.submit(ctx, client, &result)
		if err != nil {
			result.Status = "failed"
			if outcome.Unknown {
				result.Outcome = "unknown"
			}
			if outcome.Unknown || o.format == "json" || o.format == "yaml" {
				if printErr := o.printBackup(cmd, result, columns); printErr != nil {
					return printErr
				}
			}
			return err
		}
		result.Status = "succeeded"
		return o.printBackup(cmd, result, columns)
	}
	return cmd
}

func (p *backupPlan) validateInput() error {
	switch p.operation {
	case "volume-backup", "vm-backup":
		if strings.TrimSpace(p.name) == "" || strings.TrimSpace(p.storage) == "" {
			return output.Failure(output.Usage, "Backup creation requires --name and --backup-storage.")
		}
		if p.mode != "" && p.mode != "auto" && p.mode != "full" && p.mode != "incremental" {
			return output.Failure(output.Usage, "Expected --mode auto, full or incremental.")
		}
		if p.exact && (!management.IsUUID(p.selector) || !management.IsUUID(p.storage)) {
			return output.Failure(output.Usage, "--uuid-only requires exact source and backup storage UUIDs.")
		}
	case "delete-volume-backup":
		if !management.IsUUID(p.selector) || p.volume != "" && !management.IsUUID(p.volume) {
			return output.Failure(output.Usage, "Expected an exact backup UUID and, if supplied, an exact volume UUID.")
		}
		return nil
	case "delete-vm-backup":
		if !management.IsUUID(p.selector) || p.instance != "" && !management.IsUUID(p.instance) {
			return output.Failure(output.Usage, "Expected the exact backup group UUID and, if supplied, the exact original VM UUID.")
		}
		return nil
	case "revert-backup":
		if !management.IsUUID(p.selector) || !management.IsUUID(p.instance) {
			return output.Failure(output.Usage, "Backup revert requires the group UUID and exact --instance UUID.")
		}
		return nil
	case "create-from-backup":
		if !management.IsUUID(p.selector) || strings.TrimSpace(p.name) == "" {
			return output.Failure(output.Usage, "Creation from backup requires a group UUID and --name.")
		}
		if p.noNetwork && (p.placement.cluster == "" || p.placement.storage == "") {
			return output.Failure(output.Usage, "--no-network requires --cluster and --primary-storage.")
		}
		if !p.noNetwork && len(p.networks) == 0 {
			return output.Failure(output.Usage, "Specify --port-group, --l3-network or --no-network.")
		}
		if p.strategy != "InstantStart" && p.strategy != "CreateStopped" {
			return output.Failure(output.Usage, "Expected --strategy InstantStart or CreateStopped.")
		}
		if p.offering == "" && (p.cpu <= 0 || p.memory == "") || p.offering != "" && (p.cpu != 0 || p.memory != "") {
			return output.Failure(output.Usage, "Specify --instance-offering or both positive --cpu and --memory values.")
		}
		if p.memory != "" {
			size, err := parseVolumeSize(p.memory)
			if err != nil {
				return output.Failure(output.Usage, "Expected --memory in positive bytes or binary units such as 2GiB.")
			}
			p.restore.CpuNum, p.restore.MemorySize = &p.cpu, &size
		}
	}
	if p.id == "" {
		id, err := newResourceUUID()
		if err != nil {
			return err
		}
		p.id = id
	} else if !management.IsUUID(p.id) {
		return output.Failure(output.Usage, "Expected a valid --resource-uuid.")
	}
	return nil
}

func (p *backupPlan) prepare(ctx context.Context, client *management.InventoryClient) (backupResult, error) {
	result := backupResult{Operation: p.operation, UUID: p.id, Status: "skipped"}
	if p.storage != "" {
		storage, err := client.Resolve(ctx, management.BackupStorages, p.storage, p.exact)
		if err != nil {
			return result, err
		}
		if storage.Text("type") != "ImageStoreBackupStorage" || storage.Text("status") != "Connected" || storage.Text("state") != "Enabled" {
			return result, output.Failure(output.Conflict, "The selected image store must be Connected and Enabled.")
		}
		result.StorageUUID = storage.Text("uuid")
		p.storage = result.StorageUUID
	}
	switch p.operation {
	case "volume-backup", "vm-backup":
		return p.prepareCreate(ctx, client, result)
	case "delete-volume-backup":
		row, err := client.Get(ctx, management.VolumeBackups, p.selector)
		if err != nil {
			return result, err
		}
		if p.volume != "" && !strings.EqualFold(row.Text("volumeUuid"), p.volume) {
			return result, output.Failure(output.Conflict, "The selected backup belongs to a different volume.")
		}
		result.UUID, result.VolumeUUID, result.GroupUUID = row.Text("uuid"), row.Text("volumeUuid"), row.Text("groupUuid")
		return result, nil
	case "delete-vm-backup":
		return p.prepareVMBackupDeletion(ctx, client, result)
	default:
		return p.prepareRestore(ctx, client, result)
	}
}

func (p *backupPlan) prepareCreate(ctx context.Context, client *management.InventoryClient, result backupResult) (backupResult, error) {
	group := p.operation == "vm-backup"
	p.create = management.BackupCreate{ID: p.id, StorageID: p.storage, Name: p.name, Description: p.description,
		Mode: pointerIfSet(p.mode), Group: group, VolumeTypes: make(map[string]string)}
	var sources []management.Inventory
	if group {
		vm, err := client.Resolve(ctx, management.Instances, p.selector, p.exact)
		if err != nil {
			return result, err
		}
		p.create.VMID, p.create.VolumeID = vm.Text("uuid"), vm.Text("rootVolumeUuid")
		if !management.IsUUID(p.create.VolumeID) || !backupVMRunning(vm) {
			return result, output.Failure(output.Conflict, "VM backup requires a Running or Paused VM with a root volume.")
		}
		sources, err = queryScopedRows(ctx, client, management.Volumes, "vmInstanceUuid="+p.create.VMID)
		if err != nil {
			return result, err
		}
		rows, err := queryScopedRows(ctx, client, management.VolumeBackups, "groupUuid="+p.id)
		if err != nil {
			return result, err
		}
		if len(rows) != 0 {
			return result, output.Failure(output.Conflict, "The backup group UUID already exists.")
		}
		result.UUID, result.GroupUUID = "", p.id
	} else {
		vol, err := client.Resolve(ctx, management.Volumes, p.selector, p.exact)
		if err != nil {
			return result, err
		}
		p.create.VolumeID, p.create.VMID = vol.Text("uuid"), vol.Text("vmInstanceUuid")
		if !management.IsUUID(p.create.VMID) {
			return result, output.Failure(output.Conflict, "A single-volume backup requires an attached volume.")
		}
		vm, err := client.Get(ctx, management.Instances, p.create.VMID)
		if err != nil {
			return result, err
		}
		if !backupVMRunning(vm) {
			return result, output.Failure(output.Conflict, "The volume must be attached to a Running or Paused VM.")
		}
		if err := requireUnusedResource(ctx, client, management.VolumeBackups, p.id); err != nil {
			return result, err
		}
		sources = []management.Inventory{vol}
	}
	for _, source := range sources {
		if !strings.EqualFold(source.Text("vmInstanceUuid"), p.create.VMID) {
			return result, output.Failure(output.Conflict, "A volume does not belong to the VM selected for backup.")
		}
		shared, _ := source["isShareable"].(bool)
		kind := source.Text("type")
		if shared || kind != "Root" && kind != "Data" {
			if group {
				continue
			}
			return result, output.Failure(output.Conflict, "Volume backup requires a non-shareable root or data volume.")
		}
		if source.Text("status") != "Ready" {
			return result, output.Failure(output.Conflict, "All eligible source volumes must be Ready.")
		}
		p.create.VolumeTypes[strings.ToLower(source.Text("uuid"))] = kind
	}
	if group && p.create.VolumeTypes[strings.ToLower(p.create.VolumeID)] != "Root" {
		return result, output.Failure(output.Conflict, "The VM root volume is missing from the backup plan.")
	}
	result.VMUUID, result.VolumeUUID = p.create.VMID, p.create.VolumeID
	return result, nil
}

func (p *backupPlan) prepareRestore(ctx context.Context, client *management.InventoryClient, result backupResult) (backupResult, error) {
	result.GroupUUID = p.selector
	rows, err := queryScopedRows(ctx, client, management.VolumeBackups, "groupUuid="+p.selector)
	if err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, output.Failure(output.NotFound, "The backup group was not found.")
	}
	beforeVM, rootVolume := "", ""
	seen := make(map[string]bool)
	for _, row := range rows {
		volumeID, vmID := strings.ToLower(row.Text("volumeUuid")), row.Text("vmInstanceUuid")
		kind := row.Text("type")
		if !strings.EqualFold(row.Text("groupUuid"), p.selector) || !management.IsUUID(volumeID) || !management.IsUUID(vmID) ||
			seen[volumeID] || beforeVM != "" && !strings.EqualFold(vmID, beforeVM) || kind != "Root" && kind != "Data" {
			return result, output.Failure(output.Conflict, "The backup group returned invalid or mismatched member identities.")
		}
		if err := management.CheckReadyBackup(row, p.storage); err != nil {
			return result, err
		}
		seen[volumeID], beforeVM = true, vmID
		if kind == "Root" {
			if rootVolume != "" {
				return result, output.Failure(output.Conflict, "The backup group identifies multiple root volumes.")
			}
			rootVolume = volumeID
		}
	}
	if rootVolume == "" {
		return result, output.Failure(output.Conflict, "The backup group does not identify a root volume.")
	}
	p.volume, p.members = rootVolume, rows
	result.VolumeUUID, result.Backups = rootVolume, publicBackupRows(rows)
	if p.operation == "revert-backup" {
		result.VMUUID = p.instance
		if !strings.EqualFold(p.instance, beforeVM) {
			return result, output.Failure(output.Conflict, "The backup group belongs to a different original VM.")
		}
		vm, err := client.Get(ctx, management.Instances, p.instance)
		if err != nil {
			return result, err
		}
		if vm.Text("state") != "Stopped" || !strings.EqualFold(vm.Text("rootVolumeUuid"), rootVolume) {
			return result, output.Failure(output.Conflict, "The original VM must be Stopped and retain the backed-up root volume.")
		}
		for _, member := range rows {
			row, err := client.Get(ctx, management.Volumes, member.Text("volumeUuid"))
			if err != nil {
				return result, err
			}
			if !strings.EqualFold(row.Text("vmInstanceUuid"), p.instance) || row.Text("type") != member.Text("type") || row.Text("status") != "Ready" {
				return result, output.Failure(output.Conflict, "An original volume is not Ready or no longer attaches to the expected VM.")
			}
		}
		return result, nil
	}
	if strings.EqualFold(p.id, beforeVM) {
		return result, output.Failure(output.Conflict, "Creation from backup requires a new VM UUID.")
	}
	if err := requireUnusedResource(ctx, client, management.Instances, p.id); err != nil {
		return result, err
	}
	if p.offering != "" {
		offering, err := client.Resolve(ctx, management.InstanceOfferings, p.offering, false)
		if err != nil {
			return result, err
		}
		p.restore.InstanceOfferingUuid = pointerIfSet(offering.Text("uuid"))
	}
	p.placement, err = planVMCreationPlacement(ctx, client, p.placement)
	if err != nil {
		return result, err
	}
	if !p.noNetwork {
		p.restore.L3NetworkUuids, p.basicNetworks, err = resolveVMCreationNetworks(ctx, client, p.networks, &p.placement, p.legacyNetworks)
		if err != nil {
			return result, err
		}
		if len(p.basicNetworks) != 0 {
			p.restore.ZoneUuid = pointerIfSet(p.placement.zone)
		}
	}
	p.restore.Name, p.restore.Description = p.name, p.description
	p.restore.ClusterUuid = pointerIfSet(p.placement.cluster)
	p.restore.PrimaryStorageUuidForRootVolume = pointerIfSet(p.placement.storage)
	p.restore.ResourceUuid, p.restore.Strategy, p.restore.BackupStorageUuid = &p.id, &p.strategy, pointerIfSet(p.storage)
	result.VMUUID = p.id
	if p.placement != (vmCreationPlacement{}) {
		result.Instance = management.Inventory{"uuid": p.id, "name": p.name, "clusterUuid": p.placement.cluster,
			"primaryStorageUuidForRootVolume": p.placement.storage, "noNetwork": p.noNetwork}
		if len(p.basicNetworks) != 0 {
			result.Instance["zoneUuid"] = p.placement.zone
			result.Instance["l3NetworkUuids"] = p.restore.L3NetworkUuids
		}
	}
	return result, nil
}

func (p *backupPlan) submit(ctx context.Context, client *management.InventoryClient, result *backupResult) (management.MutationOutcome, error) {
	var outcome management.MutationOutcome
	var err error
	switch p.operation {
	case "volume-backup", "vm-backup":
		var rows []management.Inventory
		rows, outcome, err = client.CreateBackup(ctx, p.create)
		if err == nil {
			if p.create.Group {
				if readErr := verifyCreatedBackupGroup(ctx, client, p.id, rows); readErr != nil {
					return management.MutationOutcome{Unknown: true}, &output.Error{Code: output.Describe(readErr).Code, Phase: "resource",
						Message: "The new backup group could not be verified. Read its group UUID before retrying."}
				}
			}
			result.Backups = publicBackupRows(rows)
		}
	case "delete-volume-backup":
		outcome, err = client.DeleteBackup(ctx, p.selector)
		if err == nil && outcome.Inventory != nil {
			result.Retained = true
			result.Backups = publicBackupRows([]management.Inventory{outcome.Inventory})
			outcome.Inventory = nil
		}
	case "delete-vm-backup":
		outcome, err = client.DeleteVMBackup(ctx, p.selector)
		if err == nil {
			retained, readErr := verifyDeletedVMBackup(ctx, client, p.selector, p.members)
			if readErr != nil {
				return management.MutationOutcome{Unknown: true}, &output.Error{Code: output.Describe(readErr).Code, Phase: "resource",
					Message: "The VM backup group cleanup could not be verified. Read its group UUID and members before retrying."}
			}
			result.Retained, result.Backups = len(retained) != 0, publicBackupRows(retained)
		}
	case "revert-backup":
		outcome, err = client.RevertVMFromBackup(ctx, p.selector, p.instance, p.volume, pointerIfSet(p.storage), p.members)
	case "create-from-backup":
		outcome, err = client.CreateVMFromBackup(ctx, p.selector, p.volume, p.restore)
		if err == nil {
			if readErr := p.verifyNewBackupVM(ctx, client, outcome.Inventory); readErr != nil {
				return management.MutationOutcome{Unknown: true}, &output.Error{Code: output.Describe(readErr).Code, Phase: "resource",
					Message: "The restored VM or its expected resources could not be verified. Read the VM UUID before retrying."}
			}
		}
	}
	if err == nil && outcome.Inventory != nil {
		result.Instance = simpleListRow(outcome.Inventory, management.Instances, vmColumns)
	}
	return outcome, err
}

func verifyCreatedBackupGroup(ctx context.Context, client *management.InventoryClient, groupID string, backups []management.Inventory) error {
	rows, err := queryScopedRows(ctx, client, management.VolumeBackups, "groupUuid="+groupID)
	if err != nil {
		return err
	}
	ids := make(map[string]bool, len(backups))
	for _, row := range backups {
		ids[strings.ToLower(row.Text("uuid"))] = true
	}
	if len(rows) != len(ids) {
		return output.Failure(output.Conflict, "The backup group does not have exactly the confirmed members.")
	}
	for _, row := range rows {
		if !ids[strings.ToLower(row.Text("uuid"))] || !strings.EqualFold(row.Text("groupUuid"), groupID) {
			return output.Failure(output.Conflict, "The backup group member IDs differ from the confirmed job result.")
		}
	}
	return nil
}

func (p *backupPlan) prepareVMBackupDeletion(ctx context.Context, client *management.InventoryClient, result backupResult) (backupResult, error) {
	groupID := strings.ToLower(p.selector)
	rows, err := queryScopedRows(ctx, client, management.VolumeBackups, "groupUuid="+groupID)
	if err != nil {
		return result, err
	}
	if len(rows) == 0 {
		return result, output.Failure(output.NotFound, "The backup group was not found.")
	}
	seenIDs := make(map[string]bool, len(rows))
	seenVolumes := make(map[string]bool, len(rows))
	owner := strings.ToLower(p.instance)
	var roots int
	for _, row := range rows {
		id, volume, vm := strings.ToLower(row.Text("uuid")), strings.ToLower(row.Text("volumeUuid")), strings.ToLower(row.Text("vmInstanceUuid"))
		kind := row.Text("type")
		if !strings.EqualFold(row.Text("groupUuid"), groupID) || !management.IsUUID(id) || !management.IsUUID(volume) ||
			!management.IsUUID(vm) || seenIDs[id] || seenVolumes[volume] || (owner != "" && vm != owner) ||
			(kind != "Root" && kind != "Data") {
			return result, output.Failure(output.Conflict, "The backup group has invalid members or belongs to a different VM.")
		}
		if kind == "Root" {
			roots++
		}
		owner, seenIDs[id], seenVolumes[volume] = vm, true, true
	}
	if roots != 1 {
		return result, output.Failure(output.Conflict, "VM backup group cleanup requires exactly one root backup. Inspect any remaining volume backups individually.")
	}
	p.selector, p.members = groupID, rows
	result.GroupUUID, result.VMUUID, result.Backups = groupID, owner, publicBackupRows(rows)
	return result, nil
}

func verifyDeletedVMBackup(ctx context.Context, client *management.InventoryClient, groupID string, before []management.Inventory) ([]management.Inventory, error) {
	rows, err := queryScopedRows(ctx, client, management.VolumeBackups, "groupUuid="+groupID)
	if err != nil {
		return nil, err
	}
	listed := make(map[string]management.Inventory, len(rows))
	for _, row := range rows {
		if !strings.EqualFold(row.Text("groupUuid"), groupID) || row.Text("status") != "Deleted" {
			return nil, output.Failure(output.Conflict, "The backup group still contains an active or unexpected member.")
		}
		listed[strings.ToLower(row.Text("uuid"))] = row
	}
	var retained []management.Inventory
	for _, prior := range before {
		id := strings.ToLower(prior.Text("uuid"))
		row, err := client.Get(ctx, management.VolumeBackups, id)
		if output.Describe(err).Code == output.NotFound && listed[id] == nil {
			continue
		}
		if err != nil {
			return nil, err
		}
		if listed[id] == nil || row.Text("status") != "Deleted" || !strings.EqualFold(row.Text("groupUuid"), groupID) ||
			!strings.EqualFold(row.Text("volumeUuid"), prior.Text("volumeUuid")) || !strings.EqualFold(row.Text("vmInstanceUuid"), prior.Text("vmInstanceUuid")) {
			return nil, output.Failure(output.Conflict, "A backup member could not be confirmed as deleted.")
		}
		copies, _ := row["backupStorageRefs"].([]any)
		for _, item := range copies {
			copy, _ := item.(map[string]any)
			if management.Inventory(copy).Text("status") != "Deleted" {
				return nil, output.Failure(output.Conflict, "A retained backup member still has a copy that was not marked Deleted.")
			}
		}
		retained = append(retained, row)
		delete(listed, id)
	}
	if len(listed) != 0 {
		return nil, output.Failure(output.Conflict, "The backup group now contains unexpected members.")
	}
	return retained, nil
}

func (p *backupPlan) verifyNewBackupVM(ctx context.Context, client *management.InventoryClient, vm management.Inventory) error {
	if err := p.placement.verifyVM(vm); err != nil {
		return err
	}
	if p.description != nil && vm.Text("description") != *p.description {
		return output.Failure(output.Conflict, "The restored VM description differs from the request.")
	}
	if err := verifyVMBasicNetworks(ctx, client, vm, p.basicNetworks); err != nil {
		return err
	}
	if p.noNetwork {
		nics, err := queryScopedRows(ctx, client, management.NICs, "vmInstanceUuid="+p.id)
		if err != nil {
			return err
		}
		if len(nics) != 0 {
			return output.Failure(output.Conflict, "The restored VM has unexpected NICs.")
		}
	}
	vmID, rootID := vm.Text("uuid"), vm.Text("rootVolumeUuid")
	rows, err := queryScopedRows(ctx, client, management.Volumes, "vmInstanceUuid="+vmID)
	if err != nil {
		return err
	}
	expected, sourceIDs := make(map[string]int), make(map[string]bool)
	for _, backup := range p.members {
		expected[backup.Text("type")]++
		sourceIDs[strings.ToLower(backup.Text("volumeUuid"))] = true
	}
	for _, row := range rows {
		id, kind := row.Text("uuid"), row.Text("type")
		if !strings.EqualFold(row.Text("vmInstanceUuid"), vmID) || sourceIDs[strings.ToLower(id)] ||
			row.Text("status") != "Ready" || expected[kind] == 0 || kind == "Root" && !strings.EqualFold(id, rootID) {
			return output.Failure(output.Conflict, "The VM does not have exactly the expected restored volumes.")
		}
		if kind == "Root" && p.placement.storage != "" && !strings.EqualFold(row.Text("primaryStorageUuid"), p.placement.storage) {
			return output.Failure(output.Conflict, "The restored root volume is on a different primary storage.")
		}
		expected[kind]--
	}
	for _, remaining := range expected {
		if remaining != 0 {
			return output.Failure(output.Conflict, "A restored volume is missing from the new VM.")
		}
	}
	return nil
}

func pointerIfSet(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func backupVMRunning(vm management.Inventory) bool {
	return vm.Text("state") == "Running" || vm.Text("state") == "Paused"
}

func publicBackupRows(rows []management.Inventory) []management.Inventory {
	projected := make([]management.Inventory, 0, len(rows))
	fields := strings.Fields(backupColumns)
	for _, row := range rows {
		projected = append(projected, simpleListRow(row, management.VolumeBackups, fields))
	}
	return projected
}

func (o *options) printBackup(cmd *cobra.Command, result backupResult, columns []string) error {
	return o.print(cmd, result, func(w io.Writer) error {
		if columns != nil {
			action := management.Inventory{
				"operation": result.Operation, "operationStatus": result.Status, "outcome": result.Outcome,
				"uuid": result.UUID, "groupUuid": result.GroupUUID, "vmUuid": result.VMUUID,
				"backupStorageUuid": result.StorageUUID,
			}
			switch result.Operation {
			case "create-from-backup", "revert-backup":
				action["uuid"], action["volumeUuid"] = result.VMUUID, result.VolumeUUID
				return printActionTable(w, columns, result.Instance, action)
			case "volume-backup":
				action["volumeUuid"] = result.VolumeUUID
			}
			if len(result.Backups) == 0 {
				return printActionTable(w, columns, nil, action)
			}
			rows := slices.Clone(result.Backups)
			slices.SortFunc(rows, func(a, b management.Inventory) int { return strings.Compare(a.Text("uuid"), b.Text("uuid")) })
			return printActionRows(w, columns, rows, action)
		}
		if o.format == "name" {
			id := result.UUID
			if id == "" {
				id = result.GroupUUID
			}
			_, err := fmt.Fprintln(w, id)
			return err
		}
		return output.YAML(w, result)
	})
}
