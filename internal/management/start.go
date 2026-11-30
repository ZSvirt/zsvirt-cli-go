package management

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type StartOutcome struct {
	Inventory Inventory
	Unknown   bool
}

type startResponse struct {
	Success     json.RawMessage `json:"success"`
	Error       json.RawMessage `json:"error"`
	Inventory   Inventory       `json:"inventory"`
	Inventories []Inventory     `json:"inventories"`
}

func (c *InventoryClient) Start(ctx context.Context, id string) (StartOutcome, error) {
	if !IsUUID(id) {
		return StartOutcome{}, output.Failure(output.Usage, "Expected a VM UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitStartVmInstance(context.Context, string, param.StartVmInstanceParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return StartOutcome{}, output.Failure(output.General, "This build lacks the SDK VM start receipt support.")
	}
	location, raw, err := submitter.SubmitStartVmInstance(ctx, id, param.StartVmInstanceParam{})
	if err != nil {
		return startError(apiError(ctx, err), "submit")
	}
	phase := "submit"
	data, failed, err := parseStartResponse(raw)
	if err != nil {
		if failed {
			return startError(err, phase)
		}
		return unknownStart(output.API, phase)
	}
	if location != "" {
		phase = "task"
		if strings.HasPrefix(location, "v1/api-jobs/") {
			location = "/zstack/" + location
		}
		if !isJobLocation(location) {
			return unknownStart(output.API, phase)
		}
		var task *jsonutils.JSONDict
		if err := c.sdk.Wait(ctx, location, "", &task); err != nil {
			return startError(apiError(ctx, err), phase)
		}
		data, failed, err = parseStartResponse(task)
		if err != nil {
			if failed {
				return startError(err, phase)
			}
			return unknownStart(output.API, phase)
		}
	}
	row := data.Inventory
	if row == nil && len(data.Inventories) == 1 {
		row = data.Inventories[0]
	}
	if !strings.EqualFold(row.Text("uuid"), id) {
		return unknownStart(output.API, phase)
	}
	return StartOutcome{Inventory: row}, nil
}

func parseStartResponse(raw jsonutils.JSONObject) (startResponse, bool, error) {
	var response startResponse
	doc, _ := raw.(*jsonutils.JSONDict)
	if err := decodeDocument(doc, &response); err != nil {
		return response, false, err
	}
	success := string(response.Success)
	if failure := string(response.Error); success == "false" || success == `"false"` || failure != "" && failure != "null" {
		var reason struct{ Code string }
		_ = json.Unmarshal(response.Error, &reason)
		if reason.Code == "ID.1000" || reason.Code == "ID.1002" {
			return response, true, output.Failure(output.Auth, "Authentication or permission check failed.")
		}
		return response, true, output.Failure(output.API, "The backend reported that the VM start failed.")
	}
	switch success {
	case "", "null", "true", `"true"`:
		return response, false, nil
	default:
		return response, false, output.Failure(output.API, "The backend returned an invalid VM start result.")
	}
}

func isJobLocation(location string) bool {
	const prefix = "/zstack/v1/api-jobs/"
	address, err := url.Parse(location)
	if err != nil || address.User != nil || address.RawQuery != "" || address.ForceQuery || address.Fragment != "" || address.Opaque != "" {
		return false
	}
	if address.Scheme != "" && address.Scheme != "http" && address.Scheme != "https" {
		return false
	}
	if !strings.HasPrefix(address.Path, prefix) {
		return false
	}
	id := strings.TrimPrefix(address.Path, prefix)
	return validSessionID(id)
}

func startError(err error, phase string) (StartOutcome, error) {
	diagnostic := output.Describe(err)
	switch diagnostic.Code {
	case output.Timeout, output.Connection, output.Canceled:
		return unknownStart(diagnostic.Code, phase)
	default:
		return StartOutcome{}, &output.Error{Code: diagnostic.Code, Message: diagnostic.Message, Phase: phase}
	}
}

func unknownStart(code output.Code, phase string) (StartOutcome, error) {
	message := "VM start outcome is unknown. Read back the same UUID in the selected context before retrying."
	return StartOutcome{Unknown: true}, &output.Error{Code: code, Message: message, Phase: phase}
}
