package command

import (
	"context"
	"maps"
	"strings"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func checkMigrationPlacement(ctx context.Context, cli *management.InventoryClient, vm management.Inventory, host, storage string, exact bool, result *vmPlacementResult) ([]management.Inventory, map[string]string, bool, bool, error) {
	state := vm.Text("state")
	if storage == "" && (state != "Running" || !management.IsUUID(vm.Text("hostUuid"))) {
		return nil, nil, false, false, output.Failure(output.Conflict, "Host migration requires a Running VM with a known source host.")
	}
	if storage != "" && !editableVMState(state) {
		return nil, nil, false, false, output.Failure(output.Conflict, "Storage migration requires a Running, Stopped or Paused VM.")
	}
	if host != "" {
		destination, err := cli.Resolve(ctx, management.Hosts, host, exact)
		if err != nil {
			return nil, nil, false, false, err
		}
		result.HostUUID = destination.Text("uuid")
		if destination.Text("state") != "Enabled" || destination.Text("status") != "Connected" {
			return nil, nil, false, false, output.Failure(output.Conflict, "The destination host must be Enabled and Connected.")
		}
	}
	if storage == "" {
		if strings.EqualFold(result.HostUUID, vm.Text("hostUuid")) {
			return nil, nil, false, true, nil
		}
		if err := checkHostMigrationSource(ctx, cli, vm); err != nil {
			return nil, nil, false, false, err
		}
		err := cli.CheckVMPlacementCandidates(ctx, result.SourceUUID, result.HostUUID, "", false)
		return nil, nil, false, false, err
	}
	destination, err := cli.Resolve(ctx, management.PrimaryStorages, storage, exact)
	if err != nil {
		return nil, nil, false, false, err
	}
	if destination.Text("state") != "Enabled" || destination.Text("status") != "Connected" {
		return nil, nil, false, false, output.Failure(output.Conflict, "The destination primary storage must be Enabled and Connected.")
	}
	result.Storage = destination.Text("uuid")
	localStorage := destination.Text("type") == "LocalStorage"
	volumes, err := placementVolumes(ctx, cli, vm)
	if err != nil {
		return nil, nil, false, false, err
	}
	snapshots := make(map[string]string)
	alreadyPlaced := result.HostUUID == "" || strings.EqualFold(result.HostUUID, vm.Text("hostUuid"))
	snapshotsPlaced := true
	for _, volume := range volumes {
		if !includedMigrationVolume(volume, result.Data) {
			continue
		}
		alreadyPlaced = alreadyPlaced && strings.EqualFold(volume.Text("primaryStorageUuid"), result.Storage)
		if result.Snapshots {
			rows, err := queryScopedRows(ctx, cli, management.Snapshots, "volumeUuid="+volume.Text("uuid"))
			if err != nil {
				return nil, nil, false, false, err
			}
			for _, row := range rows {
				id := strings.ToLower(row.Text("uuid"))
				if !strings.EqualFold(row.Text("volumeUuid"), volume.Text("uuid")) || snapshots[id] != "" {
					return nil, nil, false, false, output.Failure(output.Conflict, "Snapshot membership differs from the migration scope.")
				}
				snapshots[id] = volume.Text("uuid")
				snapshotsPlaced = snapshotsPlaced && strings.EqualFold(row.Text("primaryStorageUuid"), result.Storage)
			}
		}
	}
	if alreadyPlaced && !snapshotsPlaced {
		return nil, nil, false, false, output.Failure(output.Conflict, "The disks already use the destination storage but an included snapshot does not. Inspect the snapshot before retrying.")
	}
	if !alreadyPlaced {
		if err := cli.CheckVMPlacementCandidates(ctx, result.SourceUUID, result.HostUUID, result.Storage, result.Data); err != nil {
			return nil, nil, false, false, err
		}
	}
	return volumes, snapshots, localStorage, alreadyPlaced, nil
}

func recheckStorageMigration(ctx context.Context, cli *management.InventoryClient, source management.Inventory, volumes []management.Inventory,
	snapshots map[string]string, local bool, result vmPlacementResult) error {
	current, err := cli.Get(ctx, management.Instances, result.SourceUUID)
	if err != nil {
		return err
	}
	if current.Text("state") != source.Text("state") ||
		!strings.EqualFold(current.Text("hostUuid"), source.Text("hostUuid")) ||
		!strings.EqualFold(current.Text("rootVolumeUuid"), source.Text("rootVolumeUuid")) {
		return output.Failure(output.Conflict, "The VM state or placement changed before storage migration. Review the current VM before retrying.")
	}
	disks, currentSnapshots, currentLocal, _, err := checkMigrationPlacement(ctx, cli, current, result.HostUUID, result.Storage, true, &result)
	if err != nil {
		return err
	}
	if currentLocal != local || !maps.EqualFunc(snapshots, currentSnapshots, strings.EqualFold) ||
		!sameMigrationVolumes(volumes, disks) {
		return output.Failure(output.Conflict, "The volume or snapshot scope changed before storage migration. Review the current placement before retrying.")
	}
	return nil
}

func sameMigrationVolumes(expected, current []management.Inventory) bool {
	if len(expected) != len(current) {
		return false
	}
	byID := make(map[string]management.Inventory, len(expected))
	for _, disk := range expected {
		byID[strings.ToLower(disk.Text("uuid"))] = disk
	}
	for _, disk := range current {
		previous := byID[strings.ToLower(disk.Text("uuid"))]
		if previous == nil || disk.Text("type") != previous.Text("type") || disk["size"] != previous["size"] ||
			!strings.EqualFold(disk.Text("primaryStorageUuid"), previous.Text("primaryStorageUuid")) {
			return false
		}
	}
	return true
}

func checkHostMigrationSource(ctx context.Context, cli *management.InventoryClient, vm management.Inventory) error {
	rootID := vm.Text("rootVolumeUuid")
	if !management.IsUUID(rootID) {
		return output.Failure(output.API, "The VM response omitted its root volume UUID.")
	}
	root, err := cli.Get(ctx, management.Volumes, rootID)
	if err != nil {
		return err
	}
	storageID := root.Text("primaryStorageUuid")
	if root.Text("type") != "Root" || !strings.EqualFold(root.Text("vmInstanceUuid"), vm.Text("uuid")) || !management.IsUUID(storageID) {
		return output.Failure(output.Conflict, "Could not verify the VM's root disk and its primary storage.")
	}
	storage, err := cli.Get(ctx, management.PrimaryStorages, storageID)
	if err != nil {
		return err
	}
	if storage.Text("type") == "" {
		return output.Failure(output.API, "The source primary storage response omitted its type.")
	}
	if storage.Text("type") != "LocalStorage" {
		return nil
	}
	volumes, err := placementVolumes(ctx, cli, vm)
	if err != nil {
		return err
	}
	if len(volumes) > 1 {
		return output.Failure(output.Conflict, "LocalStorage host migration requires a root disk only. The VM has attached data volumes.")
	}
	if vm.Text("platform") != "Linux" {
		return output.Failure(output.Conflict, "LocalStorage host migration requires a Linux guest.")
	}
	drives, err := queryScopedRows(ctx, cli, management.CDROMs, "vmInstanceUuid="+vm.Text("uuid"))
	if err != nil {
		return err
	}
	for _, drive := range drives {
		if !strings.EqualFold(drive.Text("vmInstanceUuid"), vm.Text("uuid")) {
			return output.Failure(output.Conflict, "A CD-ROM does not belong to the selected VM.")
		}
		if drive.Text("isoUuid") != "" {
			return output.Failure(output.Conflict, "LocalStorage host migration requires empty CD-ROM drives. The VM has a mounted ISO.")
		}
	}
	return nil
}

func includedMigrationVolume(volume management.Inventory, data bool) bool {
	return data || volume.Text("type") == "Root"
}

func verifyVMMigration(ctx context.Context, cli *management.InventoryClient, source, vm management.Inventory, volumes []management.Inventory, snapshots map[string]string, local bool, result vmPlacementResult) error {
	if vm.Text("state") != source.Text("state") {
		return output.Failure(output.Conflict, "The VM did not return to its original state after migration.")
	}
	stopped := vm.Text("state") == "Stopped"
	if result.HostUUID != "" && !stopped && !strings.EqualFold(result.HostUUID, vm.Text("hostUuid")) {
		return output.Failure(output.Conflict, "The VM readback did not match the requested destination host.")
	}
	if result.Storage == "" {
		return nil
	}
	if !strings.EqualFold(vm.Text("rootVolumeUuid"), source.Text("rootVolumeUuid")) {
		return output.Failure(output.Conflict, "The root volume identity changed during migration.")
	}
	rows, err := placementVolumes(ctx, cli, vm)
	if err != nil {
		return err
	}
	if len(rows) != len(volumes) {
		return output.Failure(output.Conflict, "The attached volume count changed during migration.")
	}
	before := make(map[string]management.Inventory, len(volumes))
	for _, row := range volumes {
		before[strings.ToLower(row.Text("uuid"))] = row
	}
	for _, row := range rows {
		previous := before[strings.ToLower(row.Text("uuid"))]
		if previous == nil || row.Text("type") != previous.Text("type") || row["size"] != previous["size"] {
			return output.Failure(output.Conflict, "Attached volume identities or sizes changed during migration.")
		}
		expect := previous.Text("primaryStorageUuid")
		included := includedMigrationVolume(row, result.Data)
		if included {
			expect = result.Storage
		}
		if !strings.EqualFold(row.Text("primaryStorageUuid"), expect) {
			return output.Failure(output.Conflict, "An attached disk did not read back on the expected primary storage.")
		}
		if included && local && stopped && result.HostUUID != "" {
			if err := cli.VerifyLocalVolumeHost(ctx, row.Text("uuid"), expect, result.HostUUID); err != nil {
				return err
			}
		}
	}
	for id, volume := range snapshots {
		snapshot, err := cli.Get(ctx, management.Snapshots, id)
		if err != nil {
			return err
		}
		if !strings.EqualFold(snapshot.Text("volumeUuid"), volume) || !strings.EqualFold(snapshot.Text("primaryStorageUuid"), result.Storage) {
			return output.Failure(output.Conflict, "An included snapshot did not read back on the destination storage.")
		}
	}
	return nil
}
