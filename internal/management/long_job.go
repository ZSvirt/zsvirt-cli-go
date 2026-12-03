package management

import (
	"context"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (c *InventoryClient) ChangeLongJob(ctx context.Context, operation, id string) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact long job UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitResumeLongJob(context.Context, string, param.ResumeLongJobParam) (string, jsonutils.JSONObject, error)
		SubmitCleanLongJob(context.Context, string, param.CleanLongJobParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK long job action receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch operation {
	case "resume":
		location, raw, err = submitter.SubmitResumeLongJob(ctx, id, param.ResumeLongJobParam{})
	case "clean":
		location, raw, err = submitter.SubmitCleanLongJob(ctx, id, param.CleanLongJobParam{})
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported long job action.")
	}
	action := "Long job " + operation
	if outcome, err := c.completeMutation(ctx, id, action, operation == "clean", location, raw, err); err != nil {
		return outcome, err
	}
	row, err := c.Get(ctx, LongJobs, id)
	if err != nil {
		return unknownMutation(output.Describe(err).Code, action, "resource")
	}
	switch row.Text("state") {
	case "Canceled":
		return MutationOutcome{Inventory: row}, nil
	case "Waiting", "Running", "Succeeded", "Failed", "Canceling":
		if operation == "resume" {
			return MutationOutcome{Inventory: row}, nil
		}
	}
	return unknownMutation(output.Conflict, action, "resource")
}
