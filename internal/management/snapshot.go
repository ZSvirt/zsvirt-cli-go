package management

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type snapshotSubmitter interface {
	SubmitCreateVolumeSnapshot(context.Context, string, param.CreateVolumeSnapshotParam) (string, jsonutils.JSONObject, error)
	SubmitCreateVolumeSnapshotGroup(context.Context, param.CreateVolumeSnapshotGroupParam) (string, jsonutils.JSONObject, error)
	SubmitRevertVolumeFromSnapshot(context.Context, string, param.RevertVolumeFromSnapshotParam) (string, jsonutils.JSONObject, error)
	SubmitRevertVmFromSnapshotGroup(context.Context, string, param.RevertVmFromSnapshotGroupParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteSingleVolumeSnapshot(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitDeleteVolumeSnapshotGroup(context.Context, string) (string, jsonutils.JSONObject, error)
}

type SnapshotChange struct {
	UUID, VolumeUUID, VMUUID, Name string
	Description                    *string
	WithMemory                     bool
	Tags                           param.BaseParam
	TagUUIDs                       []string
	Members                        []SnapshotMember
}

type SnapshotMember struct {
	SnapshotUUID string `json:"volumeSnapshotUuid" yaml:"volumeSnapshotUuid"`
	VolumeUUID   string `json:"volumeUuid" yaml:"volumeUuid"`
	VolumeType   string `json:"volumeType" yaml:"volumeType"`
	Deleted      bool   `json:"snapshotDeleted,omitempty" yaml:"snapshotDeleted,omitempty"`
}

func SnapshotMembers(group Inventory) ([]SnapshotMember, error) {
	raw, err := json.Marshal(group["volumeSnapshotRefs"])
	if err != nil {
		return nil, output.Failure(output.API, "Unable to decode the snapshot group members.")
	}
	var members []SnapshotMember
	if err := json.Unmarshal(raw, &members); err != nil || len(members) == 0 {
		return nil, output.Failure(output.API, "The snapshot group omitted its volume snapshot members.")
	}
	volumes, snapshots := map[string]bool{}, map[string]bool{}
	for _, member := range members {
		volume, snapshot := strings.ToLower(member.VolumeUUID), strings.ToLower(member.SnapshotUUID)
		if !IsUUID(volume) || !IsUUID(snapshot) || volumes[volume] || snapshots[snapshot] ||
			(member.VolumeType != "Root" && member.VolumeType != "Data" && member.VolumeType != "Memory") {
			return nil, output.Failure(output.API, "The snapshot group returned invalid or duplicate member identities.")
		}
		volumes[volume], snapshots[snapshot] = true, true
	}
	return members, nil
}

func (c *InventoryClient) ChangeSnapshot(ctx context.Context, operation string, change SnapshotChange) (MutationOutcome, error) {
	if !IsUUID(change.UUID) || change.VolumeUUID != "" && !IsUUID(change.VolumeUUID) ||
		change.VMUUID != "" && !IsUUID(change.VMUUID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact snapshot and parent resource UUIDs.")
	}
	submitter, ok := any(c.sdk).(snapshotSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK snapshot receipt support.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	action := "Snapshot " + operation
	switch operation {
	case "create":
		params := param.CreateVolumeSnapshotParam{BaseParam: change.Tags, Params: param.CreateVolumeSnapshotParamDetail{
			Name: change.Name, Description: change.Description, ResourceUuid: &change.UUID, TagUuids: change.TagUUIDs,
		}}
		location, raw, err = submitter.SubmitCreateVolumeSnapshot(ctx, change.VolumeUUID, params)
	case "create-group":
		params := param.CreateVolumeSnapshotGroupParam{BaseParam: change.Tags, Params: param.CreateVolumeSnapshotGroupParamDetail{
			RootVolumeUuid: change.VolumeUUID, Name: change.Name, Description: change.Description, ResourceUuid: &change.UUID,
			WithMemory: &change.WithMemory, TagUuids: change.TagUUIDs,
		}}
		location, raw, err = submitter.SubmitCreateVolumeSnapshotGroup(ctx, params)
	case "revert":
		location, raw, err = submitter.SubmitRevertVolumeFromSnapshot(ctx, change.UUID, param.RevertVolumeFromSnapshotParam{})
	case "revert-group":
		location, raw, err = submitter.SubmitRevertVmFromSnapshotGroup(ctx, change.UUID, param.RevertVmFromSnapshotGroupParam{})
		return c.finishSnapshotGroupChange(ctx, change, false, location, raw, err)
	case "delete-group":
		location, raw, err = submitter.SubmitDeleteVolumeSnapshotGroup(ctx, change.UUID)
		return c.finishSnapshotGroupChange(ctx, change, true, location, raw, err)
	case "delete":
		location, raw, err = submitter.SubmitDeleteSingleVolumeSnapshot(ctx, change.UUID)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported snapshot operation.")
	}
	if operation == "revert" && location == "" && err == nil {
		data, failed, parseErr := parseMutationResponse(raw, action)
		if !failed && (parseErr != nil || string(data.Success) != "true" && string(data.Success) != `"true"`) {
			return unknownMutation(output.API, action, "submit")
		}
	}
	if outcome, err := c.completeMutation(ctx, change.UUID, action, operation == "delete" || operation == "revert", location, raw, err); err != nil {
		return outcome, err
	}
	resource := Snapshots
	if operation == "create-group" {
		resource = SnapshotGroups
	}
	row, err := c.Get(ctx, resource, change.UUID)
	if err != nil {
		code := output.Describe(err).Code
		if operation == "delete" && code == output.NotFound {
			if _, err := c.Get(ctx, Volumes, change.VolumeUUID); err != nil {
				return unknownMutation(output.Describe(err).Code, action, "resource")
			}
			return MutationOutcome{}, nil
		}
		return unknownMutation(code, action, "resource")
	}
	switch operation {
	case "create":
		if !strings.EqualFold(row.Text("volumeUuid"), change.VolumeUUID) || row.Text("name") != change.Name || row.Text("status") != "Ready" {
			return unknownMutation(output.Conflict, action, "resource")
		}
	case "create-group":
		members, err := SnapshotMembers(row)
		if err != nil || !strings.EqualFold(row.Text("vmInstanceUuid"), change.VMUUID) || row.Text("name") != change.Name {
			return unknownMutation(output.Conflict, action, "resource")
		}
		hasRoot, hasMemory := false, false
		for _, member := range members {
			hasRoot = hasRoot || member.VolumeType == "Root" && strings.EqualFold(member.VolumeUUID, change.VolumeUUID)
			hasMemory = hasMemory || member.VolumeType == "Memory"
			if member.Deleted {
				return unknownMutation(output.Conflict, action, "resource")
			}
		}
		if !hasRoot || hasMemory != change.WithMemory {
			return unknownMutation(output.Conflict, action, "resource")
		}
	case "revert":
		if err := c.verifySnapshotRevert(ctx, row, change.VolumeUUID); err != nil {
			return unknownMutation(output.Describe(err).Code, action, "resource")
		}
	case "delete":
		return unknownMutation(output.Conflict, action, "resource")
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) verifySnapshotRevert(ctx context.Context, row Inventory, volumeUUID string) error {
	latest, _ := row["latest"].(bool)
	if !latest || !strings.EqualFold(row.Text("volumeUuid"), volumeUUID) {
		return output.Failure(output.Conflict, "The volume snapshot is not the observed recovery point.")
	}
	tree, err := c.Get(ctx, SnapshotTrees, row.Text("treeUuid"))
	if err != nil {
		return err
	}
	current, _ := tree["current"].(bool)
	if !current || !strings.EqualFold(tree.Text("volumeUuid"), volumeUUID) {
		return output.Failure(output.Conflict, "The snapshot tree is not current for the expected volume.")
	}
	volume, err := c.Get(ctx, Volumes, volumeUUID)
	if err != nil {
		return err
	}
	if volume.Text("status") != "Ready" {
		return output.Failure(output.Conflict, "The recovered volume is not Ready.")
	}
	return nil
}

func (c *InventoryClient) finishSnapshotGroupChange(ctx context.Context, change SnapshotChange, deleting bool, location string, raw jsonutils.JSONObject, err error) (MutationOutcome, error) {
	action := "Snapshot group revert"
	if deleting {
		action = "Snapshot group delete"
	}
	data, outcome, err := c.awaitMutation(ctx, action, location, raw, err)
	if err != nil {
		return outcome, err
	}
	var results []struct {
		VolumeUUID   string          `json:"volumeUuid"`
		SnapshotUUID string          `json:"snapshotUuid"`
		Success      *bool           `json:"success"`
		Error        json.RawMessage `json:"error"`
	}
	expected := make(map[string]string)
	for _, member := range change.Members {
		if deleting && !member.Deleted || !deleting && member.VolumeType != "Memory" {
			expected[strings.ToLower(member.VolumeUUID)] = member.SnapshotUUID
		}
	}
	if err := json.Unmarshal(data.Results, &results); err != nil || len(results) == 0 || len(results) != len(expected) {
		return unknownMutation(output.API, action, data.Phase)
	}
	for _, result := range results {
		volume := strings.ToLower(result.VolumeUUID)
		if expected[volume] == "" || !strings.EqualFold(expected[volume], result.SnapshotUUID) || result.Success == nil {
			return unknownMutation(output.API, action, data.Phase)
		}
		delete(expected, volume)
		if !*result.Success || len(result.Error) != 0 && string(result.Error) != "null" {
			return MutationOutcome{Unknown: true}, &output.Error{Code: output.API, Phase: data.Phase,
				Message: action + " reported a failed volume. Read back the group members before retrying."}
		}
	}
	if deleting {
		if err := c.requireSnapshotRemoved(ctx, SnapshotGroups, change.UUID); err != nil {
			return unknownMutation(output.Describe(err).Code, action, "resource")
		}
		for _, member := range change.Members {
			if err := c.requireSnapshotRemoved(ctx, Snapshots, member.SnapshotUUID); err != nil {
				return unknownMutation(output.Describe(err).Code, action, "resource")
			}
			if !member.Deleted && member.VolumeType != "Memory" {
				if _, err := c.Get(ctx, Volumes, member.VolumeUUID); err != nil {
					return unknownMutation(output.Describe(err).Code, action, "resource")
				}
			}
		}
		return MutationOutcome{}, nil
	}
	for _, member := range change.Members {
		if member.VolumeType != "Memory" {
			row, err := c.Get(ctx, Snapshots, member.SnapshotUUID)
			if err != nil {
				return unknownMutation(output.Describe(err).Code, action, "resource")
			}
			if err := c.verifySnapshotRevert(ctx, row, member.VolumeUUID); err != nil {
				return unknownMutation(output.Describe(err).Code, action, "resource")
			}
		}
	}
	row, err := c.Get(ctx, SnapshotGroups, change.UUID)
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	if !strings.EqualFold(row.Text("vmInstanceUuid"), change.VMUUID) {
		return unknownMutation(output.Conflict, action, "resource")
	}
	members, err := SnapshotMembers(row)
	if err != nil || len(members) != len(change.Members) {
		return unknownMutation(output.Conflict, action, "resource")
	}
	for _, member := range change.Members {
		expected[strings.ToLower(member.VolumeUUID)] = member.SnapshotUUID
	}
	for _, member := range members {
		if member.Deleted || !strings.EqualFold(expected[strings.ToLower(member.VolumeUUID)], member.SnapshotUUID) {
			return unknownMutation(output.Conflict, action, "resource")
		}
	}
	if _, err := c.Get(ctx, Instances, change.VMUUID); err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) requireSnapshotRemoved(ctx context.Context, resource, id string) error {
	_, err := c.Get(ctx, resource, id)
	if err == nil {
		return output.Failure(output.Conflict, "The snapshot or group is still present after deletion.")
	}
	if output.Describe(err).Code == output.NotFound {
		return nil
	}
	return err
}
