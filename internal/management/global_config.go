package management

import (
	"context"
	"regexp"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

var globalConfigSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

func IsGlobalConfigKey(category, name string) bool {
	return globalConfigSegment.MatchString(category) && globalConfigSegment.MatchString(name)
}

func (c *InventoryClient) ReadGlobalConfig(ctx context.Context, category, name string) (Inventory, error) {
	if !IsGlobalConfigKey(category, name) {
		return nil, output.Failure(output.Usage, "Expected a category and configuration name.")
	}
	params := param.NewQueryParam()
	params.AddQ("category=" + category).AddQ("name=" + name).Limit(2).ReplyWithCount(true)
	page, err := c.Page(ctx, GlobalConfigs, &params)
	if err != nil {
		return nil, err
	}
	if *page.Total == 0 && len(page.Items) == 0 {
		return nil, output.Failure(output.NotFound, "The global configuration key was not found.")
	}
	if *page.Total != 1 || len(page.Items) != 1 {
		return nil, output.Failure(output.Conflict, "Expected one exact global configuration key.")
	}
	row := page.Items[0]
	if row.Text("category") != category || row.Text("name") != name {
		return nil, output.Failure(output.API, "The global configuration key differs from the requested identity.")
	}
	return row, nil
}

func (c *InventoryClient) SetGlobalConfig(ctx context.Context, category, name, value string) (MutationOutcome, error) {
	if !IsGlobalConfigKey(category, name) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected a category and configuration name.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitUpdateGlobalConfig(context.Context, string, string, param.UpdateGlobalConfigParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK global configuration receipts.")
	}
	request := param.UpdateGlobalConfigParam{Params: param.UpdateGlobalConfigParamDetail{Value: &value}}
	location, raw, err := submitter.SubmitUpdateGlobalConfig(ctx, category, name, request)
	reply, outcome, err := c.awaitMutation(ctx, "Global configuration update", location, raw, err)
	if err != nil {
		if outcome.Unknown {
			d := output.Describe(err)
			return unknownGlobalConfig(d.Code, d.Phase)
		}
		return outcome, err
	}
	// Some supported events omit category. The independent query checks the full key.
	row := reply.Inventory
	if row.Text("name") != name || row.Text("category") != "" && row.Text("category") != category {
		return unknownGlobalConfig(output.API, reply.Phase)
	}
	observed, err := c.ReadGlobalConfig(ctx, category, name)
	if err != nil {
		return unknownGlobalConfig(output.Describe(err).Code, "resource")
	}
	actual, present := observed["value"].(string)
	if !present || actual != value {
		return unknownGlobalConfig(output.Conflict, "resource")
	}
	return MutationOutcome{Inventory: observed}, nil
}

func unknownGlobalConfig(code output.Code, phase string) (MutationOutcome, error) {
	return MutationOutcome{Unknown: true}, &output.Error{Code: code, Phase: phase,
		Message: "The global configuration update outcome is unknown. Read back the same category and name before retrying."}
}
