package management

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/util/jsonutils"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const AccountGroups = "v1/account-groups"
const AccountGroupFields = "name uuid parentUuid rootGroupUuid description createDate lastOpDate"

type accountGroupSubmitter interface {
	SubmitCreateAccountGroup(context.Context, param.CreateAccountGroupParam) (string, jsonutils.JSONObject, error)
	SubmitUpdateAccountGroup(context.Context, string, param.UpdateAccountGroupParam) (string, jsonutils.JSONObject, error)
	SubmitDeleteAccountGroup(context.Context, string) (string, jsonutils.JSONObject, error)
}

func (c *InventoryClient) ChangeAccountGroup(ctx context.Context, id string, create *param.CreateAccountGroupParam, update *param.UpdateAccountGroupParam) (MutationOutcome, error) {
	if !IsUUID(id) {
		return MutationOutcome{}, output.Failure(output.Usage, "Expected an exact account group UUID.")
	}
	sdk, ok := any(c.sdk).(accountGroupSubmitter)
	if !ok {
		return MutationOutcome{}, output.Failure(output.General, "This build lacks SDK account group receipts.")
	}
	var location string
	var raw jsonutils.JSONObject
	var err error
	var action string
	switch {
	case create != nil:
		action = "Account group creation"
		location, raw, err = sdk.SubmitCreateAccountGroup(ctx, *create)
	case update != nil:
		action = "Account group update"
		location, raw, err = sdk.SubmitUpdateAccountGroup(ctx, id, *update)
	default:
		action = "Account group deletion"
		location, raw, err = sdk.SubmitDeleteAccountGroup(ctx, id)
	}
	outcome, err := c.completeMutation(ctx, id, action, create == nil && update == nil, location, raw, err)
	if err != nil && !outcome.Unknown && create != nil && create.Params.ParentUuid != nil && output.Describe(err).Code == output.API {
		// The service persists a new root before moving it under the parent.
		// A failed move can leave the caller's UUID visible as a root.
		if _, readErr := c.Get(ctx, AccountGroups, id); output.Describe(readErr).Code != output.NotFound {
			return unknownMutation(output.API, action, "resource")
		}
	}
	return outcome, err
}

func (c *InventoryClient) RequireNoAccountGroupAccess(ctx context.Context, group Inventory) error {
	detail, err := c.ReadAccountGroupDetail(ctx, group, false)
	if err != nil {
		return err
	}
	if len(detail.Members) != 0 || len(detail.DirectRoles) != 0 {
		return output.Failure(output.Conflict, "The account group still has direct members or roles.")
	}
	filter := struct {
		IncludeInheritedResources bool `json:"includeInheritedResources"`
	}{}
	var shares struct {
		CurrentGroup struct {
			UUID      string            `json:"groupUuid"`
			Resources []json.RawMessage `json:"resources"`
		} `json:"currentGroup"`
		ParentGroups []json.RawMessage `json:"parentGroups"`
	}
	id := group.Text("uuid")
	if err := c.readAccountGroupResponse(ctx, AccountGroups, id, "resources", &filter, &shares); err != nil {
		return err
	}
	if !strings.EqualFold(shares.CurrentGroup.UUID, id) || shares.CurrentGroup.Resources == nil || len(shares.ParentGroups) != 0 {
		return output.Failure(output.API, "The shared resource list does not identify the selected account group and scope.")
	}
	if len(shares.CurrentGroup.Resources) != 0 {
		return output.Failure(output.Conflict, "The account group still has directly shared resources.")
	}
	return nil
}

type AccountGroupPrincipal struct {
	UUID string `json:"uuid" yaml:"uuid"`
	Name string `json:"name" yaml:"name"`
	Type string `json:"type,omitempty" yaml:"type,omitempty"`
}

type AccountGroupRoleGrant struct {
	GroupUUID string                  `json:"groupUuid" yaml:"groupUuid"`
	GroupName string                  `json:"groupName" yaml:"groupName"`
	Roles     []AccountGroupPrincipal `json:"roles" yaml:"roles"`
}

type accountGroupRoleGrants struct {
	CurrentGroup AccountGroupRoleGrant   `json:"currentGroup"`
	ParentGroups []AccountGroupRoleGrant `json:"parentGroups"`
}

type AccountGroupDetail struct {
	Group               Inventory               `json:"group" yaml:"group"`
	Members             []AccountGroupPrincipal `json:"members" yaml:"members"`
	DirectRoles         []AccountGroupPrincipal `json:"directRoles" yaml:"directRoles"`
	InheritedRoleGroups []AccountGroupRoleGrant `json:"inheritedRoleGroups" yaml:"inheritedRoleGroups"`
}

func (c *InventoryClient) ReadAccountGroupDetail(ctx context.Context, group Inventory, inherited bool) (AccountGroupDetail, error) {
	id := group.Text("uuid")
	var detail AccountGroupDetail
	if !IsUUID(id) {
		return detail, output.Failure(output.Usage, "Expected an exact account group UUID.")
	}
	// Level zero returns only direct members. Request account data without returning the tree.
	membership := struct {
		GroupUUID   string `json:"groupUuid"`
		Level       int    `json:"level"`
		ShowGroup   bool   `json:"showGroup"`
		ShowAccount bool   `json:"showAccount"`
	}{GroupUUID: id, ShowAccount: true}
	var tree struct {
		Inventory struct {
			GroupUUID string                  `json:"groupUuid"`
			Accounts  []AccountGroupPrincipal `json:"accounts"`
		}
	}
	if err := c.readAccountGroupResponse(ctx, AccountGroups+"/tree", "", "", &membership, &tree); err != nil {
		return detail, err
	}
	if !strings.EqualFold(tree.Inventory.GroupUUID, id) || !validGroupPrincipals(tree.Inventory.Accounts) {
		return detail, output.Failure(output.API, "The member list does not identify the selected account group.")
	}
	grants, err := c.readAccountGroupRoleGrants(ctx, id, inherited)
	if err != nil {
		return detail, err
	}
	parents, err := c.verifiedParentRoleGrants(ctx, group, grants.ParentGroups)
	if err != nil {
		return detail, err
	}
	fields := Inventory{}
	for _, field := range strings.Fields(AccountGroupFields) {
		fields[field] = group[field]
	}
	return AccountGroupDetail{Group: fields, Members: tree.Inventory.Accounts,
		DirectRoles: grants.CurrentGroup.Roles, InheritedRoleGroups: parents}, nil
}

func (c *InventoryClient) ReadDirectAccountGroupRoles(ctx context.Context, id string) ([]AccountGroupPrincipal, error) {
	grants, err := c.readAccountGroupRoleGrants(ctx, id, false)
	return grants.CurrentGroup.Roles, err
}

func (c *InventoryClient) readAccountGroupRoleGrants(ctx context.Context, id string, inherited bool) (accountGroupRoleGrants, error) {
	var grants accountGroupRoleGrants
	if !IsUUID(id) {
		return grants, output.Failure(output.Usage, "Expected an exact account group UUID.")
	}
	roleParams := struct {
		IncludeInheritedRoles bool `json:"includeInheritedRoles"`
	}{IncludeInheritedRoles: inherited}
	if err := c.readAccountGroupResponse(ctx, AccountGroups, id, "roles", &roleParams, &grants); err != nil {
		return accountGroupRoleGrants{}, err
	}
	if !strings.EqualFold(grants.CurrentGroup.GroupUUID, id) || !validGroupPrincipals(grants.CurrentGroup.Roles) ||
		!inherited && len(grants.ParentGroups) != 0 {
		return accountGroupRoleGrants{}, output.Failure(output.API, "The role grants do not identify the selected account group and scope.")
	}
	return grants, nil
}

func (c *InventoryClient) readAccountGroupResponse(ctx context.Context, path, id, spec string, params, target any) error {
	// The SDK's typed decoder can turn empty arrays into nil slices. Decode
	// the envelope to preserve an explicit empty collection for access checks.
	var document *jsonutils.JSONDict
	if err := c.sdk.GetWithSpec(ctx, path, id, spec, "", params, &document); err != nil {
		return apiError(ctx, err)
	}
	return decodeDocument(document, target)
}

func validGroupPrincipals(rows []AccountGroupPrincipal) bool {
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		key := strings.ToLower(row.UUID)
		if !IsUUID(key) || seen[key] {
			return false
		}
		seen[key] = true
	}
	return rows != nil
}

func (c *InventoryClient) verifiedParentRoleGrants(ctx context.Context, group Inventory, grants []AccountGroupRoleGrant) ([]AccountGroupRoleGrant, error) {
	byGroup := make(map[string]AccountGroupRoleGrant, len(grants))
	for _, grant := range grants {
		key := strings.ToLower(grant.GroupUUID)
		if !IsUUID(key) || byGroup[key].GroupUUID != "" || !validGroupPrincipals(grant.Roles) {
			return nil, output.Failure(output.API, "The inherited role grant response contains an invalid group or role list.")
		}
		byGroup[key] = grant
	}
	ordered := make([]AccountGroupRoleGrant, 0, len(grants))
	seen := map[string]bool{strings.ToLower(group.Text("uuid")): true}
	for parent := strings.ToLower(group.Text("parentUuid")); len(byGroup) != 0; {
		if !IsUUID(parent) || seen[parent] {
			return nil, output.Failure(output.API, "An inherited role grant is outside the selected account group's parent chain.")
		}
		seen[parent] = true
		row, err := c.Get(ctx, AccountGroups, parent)
		if err != nil {
			return nil, err
		}
		if grant, ok := byGroup[parent]; ok {
			grant.GroupName = row.Text("name")
			ordered = append(ordered, grant)
			delete(byGroup, parent)
		}
		parent = strings.ToLower(row.Text("parentUuid"))
	}
	return ordered, nil
}
