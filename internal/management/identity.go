package management

import (
	"context"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const (
	Accounts         = "v1/accounts"
	AccountResources = "v1/accounts/resources/refs"
	Roles            = "v1/identities/roles"
	RoleAccounts     = "v1/identities/role-account-refs"
)

type IdentityChange struct {
	CreateAccount param.CreateAccountParam
	UpdateAccount param.UpdateAccountParam
	CreateRole    param.CreateRoleParam
	UpdateRole    param.UpdateRoleParam
	AccountID     string
}

type identitySubmitter interface {
	SubmitCreateAccount(context.Context, param.CreateAccountParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateAccount(context.Context, string, param.UpdateAccountParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteAccount(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitCreateRole(context.Context, param.CreateRoleParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateRole(context.Context, string, param.UpdateRoleParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteRole(context.Context, string) (string, jsonutils.JSONObject, error)
	SubmitAttachRoleToAccount(context.Context, string, string) (string, jsonutils.JSONObject, error)
	SubmitDetachRoleFromAccount(context.Context, string, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeIdentity(ctx context.Context, action, resource, id string, change IdentityChange) (MutationOutcome, error) {
	binding := action == "attach-account" || action == "detach-account"
	if !IsUUID(id) || binding && !IsUUID(change.AccountID) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected exact account or role UUIDs.")
	}
	sdk, ok := any(c.sdk).(identitySubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks the SDK identity action receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	switch resource + "/" + action {
	case Accounts + "/create":
		location, raw, err = sdk.SubmitCreateAccount(ctx, change.CreateAccount)
	case Accounts + "/update":
		location, raw, err = sdk.SubmitUpdateAccount(ctx, id, change.UpdateAccount)
	case Accounts + "/delete":
		location, raw, err = sdk.SubmitDeleteAccount(ctx, id)
	case Roles + "/create":
		location, raw, err = sdk.SubmitCreateRole(ctx, change.CreateRole)
	case Roles + "/update":
		location, raw, err = sdk.SubmitUpdateRole(ctx, id, change.UpdateRole)
	case Roles + "/delete":
		location, raw, err = sdk.SubmitDeleteRole(ctx, id)
	case Roles + "/attach-account":
		location, raw, err = sdk.SubmitAttachRoleToAccount(ctx, id, change.AccountID)
	case Roles + "/detach-account":
		location, raw, err = sdk.SubmitDetachRoleFromAccount(ctx, id, change.AccountID)
	default:
		return MutationOutcome{}, output.Failure(output.Usage, "Unsupported identity action.")
	}
	return c.completeMutation(ctx, id, "Identity "+action, action == "delete" || binding, location, raw, err)
}

func (c *InventoryClient) HasDirectRole(ctx context.Context, role, account string) (bool, error) {
	if !IsUUID(role) || !IsUUID(account) {
		return false, output.Failure(output.Usage, "Expected exact role and account UUIDs.")
	}
	params := param.NewQueryParam()
	params.AddQ("roleUuid=" + role).AddQ("accountUuid=" + account).AddQ("accountPermissionFrom is null").Limit(2).ReplyWithCount(true)
	page, err := c.Page(ctx, RoleAccounts, &params)
	if err != nil {
		return false, err
	}
	if len(page.Items) != *page.Total || *page.Total > 1 {
		return false, output.Failure(output.Conflict, "The direct account role association is ambiguous.")
	}
	if len(page.Items) == 0 {
		return false, nil
	}
	row := page.Items[0]
	if !strings.EqualFold(row.Text("accountUuid"), account) || !strings.EqualFold(row.Text("roleUuid"), role) ||
		row.Text("accountPermissionFrom") != "" {
		return false, output.Failure(output.API, "The role association does not identify the selected direct grant.")
	}
	return true, nil
}
