package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type backupSubmitter interface {
	SubmitCreateVolumeBackup(context.Context, string, param.CreateVolumeBackupParam) (string, jsonutils.JSONObject, error)
	SubmitCreateVmBackup(context.Context, string, param.CreateVmBackupParam) (string, jsonutils.JSONObject, error)
	SubmitCreateVmFromVmBackup(context.Context, string, param.CreateVmFromVmBackupParam) (string, jsonutils.JSONObject, error)
	SubmitRevertVmFromVmBackup(context.Context, string, param.RevertVmFromVmBackupParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteVolumeBackup(context.Context, string) (string, jsonutils.JSONObject, error)
}

type BackupCreate struct {
	ID, VolumeID, VMID, StorageID, Name string
	Description, Mode                   *string
	VolumeTypes                         map[string]string
	Group                               bool
}

// CheckReadyBackup verifies the selected readable copy without returning storage paths.
func CheckReadyBackup(row Inventory, storageID string) error {
	if row.Text("status") != "Ready" || row.Text("state") != "Enabled" {
		return output.Failure(output.Conflict, "A selected backup is not Ready and Enabled.")
	}
	refs, _ := row["backupStorageRefs"].([]any)
	for _, item := range refs {
		ref, ok := item.(map[string]any)
		if !ok {
			continue
		}
		id, _ := ref["backupStorageUuid"].(string)
		if IsUUID(id) && ref["status"] == "Ready" && (storageID == "" || strings.EqualFold(id, storageID)) {
			return nil
		}
	}
	return output.Failure(output.Conflict, "A selected backup has no Ready copy on the expected backup storage.")
}

func (c *InventoryClient) CreateBackup(ctx context.Context, change BackupCreate) ([]Inventory, MutationOutcome, error) {
	submitter, ok := any(c.sdk).(backupSubmitter)
	if !ok {
		return nil, MutationOutcome{}, output.Failure(output.General, "This build lacks SDK backup action receipts.")
	}
	if !IsUUID(change.ID) || !IsUUID(change.VolumeID) || !IsUUID(change.StorageID) {
		return nil, MutationOutcome{}, output.Failure(output.Usage, "Expected exact backup, volume and storage UUIDs.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	action := "Volume backup creation"
	if change.Group {
		action = "VM backup creation"
		params := param.CreateVmBackupParam{Params: param.CreateVmBackupParamDetail{
			ResourceUuid: &change.ID, BackupStorageUuid: change.StorageID, Name: change.Name,
			Description: change.Description, Mode: change.Mode,
		}}
		location, raw, err = submitter.SubmitCreateVmBackup(ctx, change.VolumeID, params)
	} else {
		params := param.CreateVolumeBackupParam{Params: param.CreateVolumeBackupParamDetail{
			ResourceUuid: &change.ID, BackupStorageUuid: change.StorageID, Name: change.Name,
			Description: change.Description, Mode: change.Mode,
		}}
		location, raw, err = submitter.SubmitCreateVolumeBackup(ctx, change.VolumeID, params)
	}
	response, outcome, err := c.awaitMutation(ctx, action, location, raw, err)
	if err != nil {
		return nil, outcome, err
	}
	rows := response.Inventories
	if !change.Group && response.Inventory != nil {
		rows = []Inventory{response.Inventory}
	}
	seen := make(map[string]bool)
	verified := make([]Inventory, 0, len(rows))
	if len(rows) != len(change.VolumeTypes) || len(rows) == 0 {
		outcome, err = unknownMutation(output.API, action, response.Phase)
		return nil, outcome, err
	}
	for _, row := range rows {
		id, source := row.Text("uuid"), strings.ToLower(row.Text("volumeUuid"))
		if !IsUUID(id) || seen[source] || change.VolumeTypes[source] == "" ||
			(change.Group && !strings.EqualFold(row.Text("groupUuid"), change.ID)) ||
			(!change.Group && !strings.EqualFold(id, change.ID)) {
			outcome, err = unknownMutation(output.API, action, response.Phase)
			return nil, outcome, err
		}
		seen[source] = true
		readBack, readErr := c.Get(ctx, VolumeBackups, id)
		if readErr != nil {
			outcome, err = unknownMutation(output.Describe(readErr).Code, action, "resource")
			return nil, outcome, err
		}
		if !strings.EqualFold(readBack.Text("volumeUuid"), source) || readBack.Text("type") != change.VolumeTypes[source] ||
			change.Group && (!strings.EqualFold(readBack.Text("groupUuid"), change.ID) || !strings.EqualFold(readBack.Text("vmInstanceUuid"), change.VMID)) ||
			CheckReadyBackup(readBack, change.StorageID) != nil {
			outcome, err = unknownMutation(output.Conflict, action, "resource")
			return nil, outcome, err
		}
		verified = append(verified, readBack)
	}
	return verified, MutationOutcome{}, nil
}

func (c *InventoryClient) DeleteBackup(ctx context.Context, id string) (MutationOutcome, error) {
	submitter, ok := any(c.sdk).(backupSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK backup action receipts.")
	}
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact volume backup UUID.")
	}
	const action = "Volume backup deletion"
	location, raw, err := submitter.SubmitDeleteVolumeBackup(ctx, id)
	if outcome, err := c.completeMutation(ctx, id, action, true, location, raw, err); err != nil {
		return outcome, err
	}
	row, err := c.Get(ctx, VolumeBackups, id)
	if err != nil && output.Describe(err).Code == output.NotFound {
		return MutationOutcome{}, nil
	}
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	if row.Text("status") == "Deleted" {
		return MutationOutcome{Inventory: row}, nil
	}
	return unknownMutation(output.Conflict, action, "resource")
}

func (c *InventoryClient) DeleteVMBackup(ctx context.Context, group string) (MutationOutcome, error) {
	if !IsUUID(group) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected the exact VM backup group UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitDeleteVmBackup(context.Context, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK VM backup deletion receipts.")
	}
	location, raw, err := submitter.SubmitDeleteVmBackup(ctx, group)
	return c.completeMutation(ctx, group, "VM backup deletion", true, location, raw, err)
}

func (c *InventoryClient) CreateVMFromBackup(ctx context.Context, groupID, oldRootID string, detail param.CreateVmFromVmBackupParamDetail) (MutationOutcome, error) {
	submitter, ok := any(c.sdk).(backupSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK backup action receipts.")
	}
	if !IsUUID(groupID) || detail.ResourceUuid == nil || !IsUUID(*detail.ResourceUuid) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact backup group and new VM UUIDs.")
	}
	id := *detail.ResourceUuid
	const action = "VM creation from backup"
	location, raw, err := submitter.SubmitCreateVmFromVmBackup(ctx, groupID, param.CreateVmFromVmBackupParam{Params: detail})
	if outcome, err := c.completeMutation(ctx, id, action, false, location, raw, err); err != nil {
		return outcome, err
	}
	row, err := c.Get(ctx, Instances, id)
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	rootID := row.Text("rootVolumeUuid")
	if row.Text("name") != detail.Name || !IsUUID(rootID) || strings.EqualFold(rootID, oldRootID) ||
		detail.Strategy != nil && *detail.Strategy == "CreateStopped" && row.Text("state") != "Stopped" {
		return unknownMutation(output.Conflict, action, "resource")
	}
	if err := c.checkRestoredVolume(ctx, rootID, id, "Root"); err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) RevertVMFromBackup(ctx context.Context, groupID, vmID, rootID string, storageID *string, backups []Inventory) (MutationOutcome, error) {
	submitter, ok := any(c.sdk).(backupSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK backup action receipts.")
	}
	if !IsUUID(groupID) || !IsUUID(vmID) || !IsUUID(rootID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact group, VM and root volume UUIDs.")
	}
	const action = "VM revert from backup"
	strategy := "CreateStopped"
	detail := param.RevertVmFromVmBackupParamDetail{BackupStorageUuid: storageID, Strategy: &strategy}
	location, raw, err := submitter.SubmitRevertVmFromVmBackup(ctx, groupID, param.RevertVmFromVmBackupParam{Params: detail})
	response, outcome, err := c.awaitMutation(ctx, action, location, raw, err)
	if err != nil {
		if output.Describe(err).Phase == "task" {
			outcome.Unknown = true
		}
		return outcome, err
	}
	if response.Phase != "task" && string(response.Success) != "true" && string(response.Success) != `"true"` {
		return unknownMutation(output.API, action, response.Phase)
	}
	row, err := c.Get(ctx, Instances, vmID)
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	if !strings.EqualFold(row.Text("rootVolumeUuid"), rootID) || row.Text("state") != "Stopped" {
		return unknownMutation(output.Conflict, action, "resource")
	}
	for _, backup := range backups {
		if err := c.checkRestoredVolume(ctx, backup.Text("volumeUuid"), vmID, backup.Text("type")); err != nil {
			return unknownMutation(output.Describe(err).Code, action, "resource")
		}
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) checkRestoredVolume(ctx context.Context, id, vmID, kind string) error {
	row, err := c.Get(ctx, Volumes, id)
	if err != nil {
		return err
	}
	if row.Text("status") != "Ready" || row.Text("type") != kind || !strings.EqualFold(row.Text("vmInstanceUuid"), vmID) {
		return output.Failure(output.Conflict, "The expected restored volume has not been observed on the VM.")
	}
	return nil
}
