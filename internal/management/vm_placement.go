package management

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const LocalStorageRefs = "v1/primary-storage/local-storage/resource-refs"

type vmPlacementSubmitter interface {
	SubmitCloneVmInstance(context.Context, string, param.CloneVmInstanceParam) (string, jsonutils.JSONObject, error)
	SubmitMigrateVm(context.Context, string, param.MigrateVmParam) (string, jsonutils.JSONObject, error)
	SubmitPrimaryStorageMigrateVm(context.Context, string, param.PrimaryStorageMigrateVmParam) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) CloneVM(ctx context.Context, source, name, strategy string, full bool) (MutationOutcome, error) {
	if !IsUUID(source) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact source VM UUID.")
	}
	submitter, ok := any(c.sdk).(vmPlacementSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK VM placement receipts.")
	}
	params := param.CloneVmInstanceParam{Params: param.CloneVmInstanceParamDetail{
		Names: []string{name}, Full: &full,
	}}
	if strategy != "" {
		params.Params.Strategy = &strategy
	}
	location, raw, err := submitter.SubmitCloneVmInstance(ctx, source, params)
	data, outcome, err := c.awaitMutation(ctx, "VM clone", location, raw, err)
	if err != nil {
		if outcome.Unknown {
			diagnostic := output.Describe(err)
			return unknownClone(diagnostic.Code, diagnostic.Phase)
		}
		return outcome, err
	}
	var result struct {
		Count int `json:"numberOfClonedVm"`
		Items []struct {
			Inventory Inventory       `json:"inventory"`
			Error     json.RawMessage `json:"error"`
		} `json:"inventories"`
	}
	if json.Unmarshal(data.Result, &result) != nil || len(result.Items) != 1 {
		return unknownClone(output.API, data.Phase)
	}
	item := result.Items[0]
	if result.Count == 1 && (len(item.Error) == 0 || string(item.Error) == "null") &&
		IsUUID(item.Inventory.Text("uuid")) && !strings.EqualFold(item.Inventory.Text("uuid"), source) &&
		item.Inventory.Text("name") == name {
		return MutationOutcome{Inventory: item.Inventory}, nil
	}
	return unknownClone(output.API, data.Phase)
}

func unknownClone(code output.Code, phase string) (MutationOutcome, error) {
	return MutationOutcome{Unknown: true}, &output.Error{
		Code: code, Phase: phase,
		Message: "The VM clone result is unknown. Query the requested clone name in the selected context before retrying.",
	}
}

func (c *InventoryClient) MigrateVM(ctx context.Context, id, host string, storage param.PrimaryStorageMigrateVmParamDetail) (MutationOutcome, error) {
	if !IsUUID(id) || host != "" && !IsUUID(host) ||
		storage.DstPrimaryStorageUuid != "" && !IsUUID(storage.DstPrimaryStorageUuid) ||
		storage.DstPrimaryStorageUuid == "" && host == "" {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact migration resource UUIDs.")
	}
	submitter, ok := any(c.sdk).(vmPlacementSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK VM placement receipts.")
	}
	if storage.DstPrimaryStorageUuid == "" {
		location, raw, err := submitter.SubmitMigrateVm(ctx, id, param.MigrateVmParam{Params: param.MigrateVmParamDetail{HostUuid: &host}})
		return c.completeVMAction(ctx, id, "migrate", location, raw, err)
	}
	if host != "" {
		storage.DstHostUuid = &host
	}
	location, raw, err := submitter.SubmitPrimaryStorageMigrateVm(ctx, id, param.PrimaryStorageMigrateVmParam{Params: storage})
	return c.completeVMAction(ctx, id, "migrate-storage", location, raw, err)
}

func (c *InventoryClient) CheckVMPlacementCandidates(ctx context.Context, vm, host, storage string, dataVolumes bool) error {
	params := param.NewQueryParam()
	if storage == "" {
		return c.requireInventoryCandidate(ctx, "v1/vm-instances/"+vm+"/migration-target-hosts", host, &params)
	}
	params.Set("withDataVolumes", strconv.FormatBool(dataVolumes))
	params.Set("migrateStorageOnly", "false")
	if err := c.requireInventoryCandidate(ctx, "v1/vm-instances/"+vm+"/storage-migration-candidates", storage, &params); err != nil || host == "" {
		return err
	}
	params = param.NewQueryParam()
	params.Set("dstPrimaryStorageUuid", storage)
	return c.requireInventoryCandidate(ctx, "v1/primary-storage/hosts/"+vm+"/migration-candidates", host, &params)
}

func (c *InventoryClient) requireInventoryCandidate(ctx context.Context, resource, target string, params *param.QueryParam) error {
	var document *jsonutils.JSONDict
	if err := c.sdk.ListWithRespKey(ctx, resource, "", params, &document); err != nil {
		return apiError(ctx, err)
	}
	result, _, err := parseMutationResponse(document, "candidate query")
	if err != nil {
		return err
	}
	if result.Inventories == nil {
		return output.Failure(output.API, "The candidate response omitted its inventory list.")
	}
	var found bool
	for _, row := range result.Inventories {
		id := row.Text("uuid")
		if !IsUUID(id) {
			return output.Failure(output.API, "A candidate omitted its exact UUID.")
		}
		found = found || strings.EqualFold(id, target)
	}
	if !found {
		return output.Failure(output.Conflict, "The selected resource is absent from the server candidates.")
	}
	return nil
}
