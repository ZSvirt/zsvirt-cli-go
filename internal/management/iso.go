package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (c *InventoryClient) ChangeISO(ctx context.Context, vmID, driveID, isoID string, eject bool) (MutationOutcome, error) {
	if !IsUUID(vmID) || !IsUUID(driveID) || !IsUUID(isoID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact VM, CD-ROM and ISO UUIDs.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitAttachIsoToVmInstance(context.Context, string, string, string) (string, jsonutils.JSONObject, error)
		SubmitDetachIsoFromVmInstance(context.Context, string, string) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK ISO action receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	action, expected := "ISO insertion", isoID
	if eject {
		action, expected = "ISO ejection", ""
		location, raw, err = submitter.SubmitDetachIsoFromVmInstance(ctx, vmID, isoID)
	} else {
		location, raw, err = submitter.SubmitAttachIsoToVmInstance(ctx, vmID, isoID, driveID)
	}
	if outcome, err := c.completeMutation(ctx, vmID, action, eject, location, raw, err); err != nil {
		return outcome, err
	}
	row, err := c.Get(ctx, CDROMs, driveID)
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	if !strings.EqualFold(row.Text("vmInstanceUuid"), vmID) || !strings.EqualFold(row.Text("isoUuid"), expected) ||
		eject && row.Text("occupant") != "" {
		return unknownMutation(output.Conflict, action, "resource")
	}
	return MutationOutcome{Inventory: row}, nil
}
