package management

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type MutationOutcome struct {
	Inventory Inventory
	Unknown   bool
}

type mutationResponse struct {
	Phase       string          `json:"-"`
	Results     json.RawMessage `json:"results"`
	Result      json.RawMessage `json:"result"`
	Success     json.RawMessage `json:"success"`
	Error       json.RawMessage `json:"error"`
	Inventory   Inventory       `json:"inventory"`
	Inventories []Inventory     `json:"inventories"`
}

func (c *InventoryClient) Start(ctx context.Context, id string) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected a VM UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitStartVmInstance(context.Context, string, param.StartVmInstanceParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks the SDK VM start receipt support.")
	}
	location, raw, err := submitter.SubmitStartVmInstance(ctx, id, param.StartVmInstanceParam{})
	return c.completeVMAction(ctx, id, "start", location, raw, err)
}

type vmActionSubmitter interface {
	SubmitStopVmInstance(context.Context, string, param.StopVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitRebootVmInstance(context.Context, string, param.RebootVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitPauseVmInstance(context.Context, string, param.PauseVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitResumeVmInstance(context.Context, string, param.ResumeVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitRecoverVmInstance(context.Context, string, param.RecoverVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateVmInstance(context.Context, string, param.UpdateVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitDestroyVmInstance(context.Context, string, param.DeleteMode) (string, jsonutils.JSONObject, error)
	SubmitExpungeVmInstance(context.Context, string, param.ExpungeVmInstanceParam) (string, jsonutils.JSONObject, error)
}

type VMActionOptions struct {
	StopHA              bool
	Update              param.UpdateVmInstanceParamDetail
	RemovalPollInterval time.Duration
	RecoveryRootUUID    string
}

func (c *InventoryClient) CreateVM(ctx context.Context, params param.CreateVmInstanceParam) (MutationOutcome, error) {
	if params.Params.ResourceUuid == nil || !IsUUID(*params.Params.ResourceUuid) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected a new VM UUID.")
	}
	submitter, ok := any(c.sdk).(interface {
		SubmitCreateVmInstance(context.Context, param.CreateVmInstanceParam) (string, jsonutils.JSONObject, error)
	})
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK VM creation receipt support.")
	}
	location, raw, err := submitter.SubmitCreateVmInstance(ctx, params)
	return c.completeVMAction(ctx, *params.Params.ResourceUuid, "create", location, raw, err)
}

func (c *InventoryClient) RunVMAction(ctx context.Context, id, operation string, options VMActionOptions) (MutationOutcome, error) {
	if operation == "start" {
		return c.Start(ctx, id)
	}
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected a VM UUID.")
	}
	submitter, ok := any(c.sdk).(vmActionSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK VM lifecycle receipt support.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch operation {
	case "stop":
		mode := "grace"
		ha := strconv.FormatBool(options.StopHA)
		params := param.StopVmInstanceParam{Params: param.StopVmInstanceParamDetail{Type: &mode, StopHA: &ha}}
		location, raw, err = submitter.SubmitStopVmInstance(ctx, id, params)
	case "restart":
		location, raw, err = submitter.SubmitRebootVmInstance(ctx, id, param.RebootVmInstanceParam{})
	case "pause":
		location, raw, err = submitter.SubmitPauseVmInstance(ctx, id, param.PauseVmInstanceParam{})
	case "resume":
		location, raw, err = submitter.SubmitResumeVmInstance(ctx, id, param.ResumeVmInstanceParam{})
	case "recover":
		location, raw, err = submitter.SubmitRecoverVmInstance(ctx, id, param.RecoverVmInstanceParam{})
	case "update":
		location, raw, err = submitter.SubmitUpdateVmInstance(ctx, id, param.UpdateVmInstanceParam{Params: options.Update})
	case "delete":
		location, raw, err = submitter.SubmitDestroyVmInstance(ctx, id, param.DeleteModePermissive)
	case "expunge":
		location, raw, err = submitter.SubmitExpungeVmInstance(ctx, id, param.ExpungeVmInstanceParam{})
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported VM lifecycle operation.")
	}
	outcome, err := c.completeVMAction(ctx, id, operation, location, raw, err)
	removing := operation == "delete" || operation == "expunge"
	if err != nil || !removing && operation != "update" && operation != "recover" {
		return outcome, err
	}
	if removing {
		return c.verifyVMRemoval(ctx, id, operation, options.RemovalPollInterval)
	}
	inventory, err := c.Get(ctx, Instances, id)
	if err != nil {
		return unknownVMAction(output.Describe(err).Code, operation, "resource")
	}
	if operation == "recover" {
		if !strings.EqualFold(inventory.Text("state"), "Stopped") ||
			options.RecoveryRootUUID != "" && !strings.EqualFold(inventory.Text("rootVolumeUuid"), options.RecoveryRootUUID) {
			return unknownVMAction(output.Conflict, operation, "resource")
		}
		return MutationOutcome{Inventory: inventory}, nil
	}
	if options.Update.Name != "" && inventory.Text("name") != options.Update.Name ||
		options.Update.Description != nil && inventory.Text("description") != *options.Update.Description ||
		options.Update.Platform != nil && inventory["platform"] != *options.Update.Platform ||
		options.Update.GuestOsType != nil && inventory["guestOsType"] != *options.Update.GuestOsType ||
		options.Update.DefaultL3NetworkUuid != nil && !strings.EqualFold(inventory.Text("defaultL3NetworkUuid"), *options.Update.DefaultL3NetworkUuid) ||
		options.Update.CpuNum != nil && inventory["cpuNum"] != int64(*options.Update.CpuNum) ||
		options.Update.MemorySize != nil && inventory["memorySize"] != *options.Update.MemorySize ||
		options.Update.ReservedMemorySize != nil && inventory["reservedMemorySize"] != *options.Update.ReservedMemorySize {
		return unknownVMAction(output.Conflict, operation, "resource")
	}
	return MutationOutcome{Inventory: inventory}, nil
}

func (c *InventoryClient) verifyVMRemoval(ctx context.Context, id, operation string, interval time.Duration) (MutationOutcome, error) {
	for {
		inventory, err := c.Get(ctx, Instances, id)
		if err != nil {
			code := output.Describe(err).Code
			if code == output.NotFound {
				return MutationOutcome{}, nil
			}
			return unknownVMAction(code, operation, "resource")
		}
		state := inventory.Text("state")
		if operation == "delete" && strings.EqualFold(state, "Destroyed") {
			return MutationOutcome{Inventory: inventory}, nil
		}
		if interval <= 0 || state == "" {
			return unknownVMAction(output.Conflict, operation, "resource")
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			code := output.Timeout
			if ctx.Err() == context.Canceled {
				code = output.Canceled
			}
			return unknownVMAction(code, operation, "resource")
		case <-timer.C:
		}
	}
}

func (c *InventoryClient) completeVMAction(ctx context.Context, id, operation, location string, raw jsonutils.JSONObject, err error) (MutationOutcome, error) {
	allowEmptyInventory := operation == "delete" || operation == "expunge" || operation == "detach-port-group"
	return c.completeMutation(ctx, id, "VM "+operation, allowEmptyInventory, location, raw, err)
}

func (c *InventoryClient) completeMutation(ctx context.Context, id, action string, allowEmptyInventory bool, location string, raw jsonutils.JSONObject, err error) (MutationOutcome, error) {
	data, outcome, err := c.awaitMutation(ctx, action, location, raw, err)
	if err != nil {
		return outcome, err
	}
	row := data.Inventory
	if row == nil && len(data.Inventories) == 1 {
		row = data.Inventories[0]
	}
	if row == nil && len(data.Inventories) == 0 && allowEmptyInventory {
		return MutationOutcome{}, nil
	}
	if !strings.EqualFold(row.Text("uuid"), id) {
		return unknownMutation(output.API, action, data.Phase)
	}
	return MutationOutcome{Inventory: row}, nil
}

func (c *InventoryClient) awaitMutation(ctx context.Context, action, location string, raw jsonutils.JSONObject, err error) (mutationResponse, MutationOutcome, error) {
	if err != nil {
		outcome, failure := mutationError(apiError(ctx, err), action, "submit")
		return mutationResponse{}, outcome, failure
	}
	phase := "submit"
	data, failed, err := parseMutationResponse(raw, action)
	if err != nil {
		if failed {
			outcome, failure := mutationError(err, action, phase)
			return mutationResponse{}, outcome, failure
		}
		outcome, failure := unknownMutation(output.API, action, phase)
		return mutationResponse{}, outcome, failure
	}
	if location != "" {
		phase = "task"
		if strings.HasPrefix(location, "v1/api-jobs/") {
			location = "/zstack/" + location
		}
		if !isJobLocation(location) {
			outcome, failure := unknownMutation(output.API, action, phase)
			return mutationResponse{}, outcome, failure
		}
		var task *jsonutils.JSONDict
		if err := c.sdk.Wait(ctx, location, "", &task); err != nil {
			outcome, failure := mutationError(apiError(ctx, err), action, phase)
			return mutationResponse{}, outcome, failure
		}
		data, failed, err = parseMutationResponse(task, action)
		if err != nil {
			if failed {
				outcome, failure := mutationError(err, action, phase)
				return mutationResponse{}, outcome, failure
			}
			outcome, failure := unknownMutation(output.API, action, phase)
			return mutationResponse{}, outcome, failure
		}
	}
	data.Phase = phase
	return data, MutationOutcome{}, nil
}

type serviceErrorReply struct {
	Code  string             `json:"code"`
	Cause *serviceErrorReply `json:"cause"`
}

func (failure *serviceErrorReply) deniesAccess() bool {
	for current := failure; current != nil; current = current.Cause {
		if deniedServiceCode(current.Code) {
			return true
		}
	}
	return false
}

func parseMutationResponse(raw jsonutils.JSONObject, action string) (mutationResponse, bool, error) {
	var response mutationResponse
	doc, _ := raw.(*jsonutils.JSONDict)
	if err := decodeDocument(doc, &response); err != nil {
		return response, false, err
	}
	success := string(response.Success)
	if failure := string(response.Error); success == "false" || success == `"false"` || failure != "" && failure != "null" {
		var reason serviceErrorReply
		if json.Unmarshal(response.Error, &reason) == nil && reason.deniesAccess() {
			return response, true, output.Failure(output.Auth, "Authentication or permission check failed.")
		}
		return response, true, output.Failure(output.API, "The backend reported that the "+action+" failed.")
	}
	switch success {
	case "", "null", "true", `"true"`:
		return response, false, nil
	default:
		return response, false, output.Failure(output.API, "The backend returned an invalid "+action+" result.")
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

func mutationError(err error, action, phase string) (MutationOutcome, error) {
	diagnostic := output.Describe(err)
	switch diagnostic.Code {
	case output.Timeout, output.Connection, output.Canceled:
		return unknownMutation(diagnostic.Code, action, phase)
	default:
		return MutationOutcome{}, &output.Error{Code: diagnostic.Code, Message: diagnostic.Message, Phase: phase}
	}
}

func unknownVMAction(code output.Code, operation, phase string) (MutationOutcome, error) {
	return unknownMutation(code, "VM "+operation, phase)
}

func unknownMutation(code output.Code, action, phase string) (MutationOutcome, error) {
	message := action + " outcome is unknown. Read back the same UUID in the selected context before retrying."
	return MutationOutcome{Unknown: true}, &output.Error{Code: code, Message: message, Phase: phase}
}
