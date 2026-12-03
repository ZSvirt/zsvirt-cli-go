package command

import (
	"context"
	"crypto/sha512"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/query"
)

func (o *options) describeAccount() *cobra.Command {
	cmd := &cobra.Command{Use: "account <name-or-uuid>", Short: "Describe an account and its role grants", Args: cobra.ExactArgs(1)}
	exact := cmd.Flags().Bool("uuid-only", false, "Require an exact UUID")
	inherited := cmd.Flags().Bool("include-inherited-roles", false, "Include role grants inherited from account groups")
	timeout := cmd.Flags().Duration("request-timeout", authTimeout, "Deadline for the account and role grant queries")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Specify a positive request timeout.")
		}
		_, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, true)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		account, err := client.Resolve(ctx, management.Accounts, args[0], *exact)
		if err != nil {
			return err
		}
		id := account.Text("uuid")
		params := param.NewQueryParam()
		params.AddQ("accountUuid=" + id)
		if !*inherited {
			params.AddQ("accountPermissionFrom is null")
		}
		page, err := query.Run(ctx, client, management.RoleAccounts, &params, true, 0, 0)
		if err != nil {
			return err
		}
		direct, inheritedGrants := []management.Inventory{}, []management.Inventory{}
		for _, row := range page.Items {
			group := row.Text("accountPermissionFrom")
			if !strings.EqualFold(row.Text("accountUuid"), id) || !*inherited && group != "" {
				return output.Failure(output.API, "A role grant is outside the selected account or inheritance scope.")
			}
			grant := management.Inventory{"roleUuid": row.Text("roleUuid")}
			if group == "" {
				direct = append(direct, grant)
				continue
			}
			grant["sourceGroupUuid"] = group
			inheritedGrants = append(inheritedGrants, grant)
		}
		result := map[string]any{
			"account":          simpleListRow(account, management.Accounts, strings.Fields("uuid name description type state createDate lastOpDate")),
			"directRoleGrants": direct, "inheritedRoleGrants": inheritedGrants,
		}
		return o.print(cmd, result, func(w io.Writer) error { return output.YAML(w, result) })
	}
	return cmd
}

func (o *options) addIdentityResources(parent *cobra.Command, action string) {
	parent.AddCommand(o.identityAction(action, "account", management.Accounts), o.identityAction(action, "role", management.Roles), o.accountGroupAction(action))
}

func (o *options) roleCommand() *cobra.Command {
	root := &cobra.Command{Use: "role", Short: "Manage direct account role grants"}
	root.AddCommand(o.identityAction("attach-account", "role", management.Roles),
		o.identityAction("detach-account", "role", management.Roles))
	return root
}

type identityActionOptions struct {
	name, description, id, account, accountType, accountState string
	statements, passwordFile, oldPasswordFile                 string
	passwordStdin                                             bool
	tags                                                      param.BaseParam
	tagIDs                                                    []string
}

func (o *options) identityAction(action, kind, resource string) *cobra.Command {
	create := action == "create"
	binding := action == "attach-account" || action == "detach-account"
	var input identityActionOptions
	usage := kind + " <name-or-uuid>"
	if create {
		usage = kind + " <name>"
	} else if binding {
		usage = action + " <role-name-or-uuid>"
	}
	cmd := &cobra.Command{Use: usage, Short: action + " a native " + kind + " and read it back", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	if create {
		flags.StringVar(&input.id, "resource-uuid", "", "New UUID (generated when omitted)")
		flags.StringSliceVar(&input.tagIDs, "tag", nil, "Existing tag UUIDs")
		flags.StringSliceVar(&input.tags.SystemTags, "system-tag", nil, "System tags to pass to the server")
		flags.StringSliceVar(&input.tags.UserTags, "user-tag", nil, "User tags to pass to the server")
	}
	if create || action == "update" {
		flags.StringVarP(&input.description, "description", "d", "", "New description")
		if resource == management.Accounts {
			flags.StringVar(&input.passwordFile, "password-file", "", "Read the password from a local file")
			flags.BoolVar(&input.passwordStdin, "password-stdin", false, "Read the new password exactly through EOF")
			flags.StringVar(&input.accountState, "state", "", "Account state (Enabled, Disabled or Staled)")
			if create {
				flags.StringVar(&input.accountType, "type", "Normal", "Account type (Normal or SystemAdmin)")
			} else {
				flags.StringVar(&input.oldPasswordFile, "old-password-file", "", "Read the old password for a password change")
			}
		} else {
			flags.StringVar(&input.statements, "statements-file", "", "JSON array of native role statements; on update replaces the full set")
		}
	}
	if action == "update" {
		flags.StringVar(&input.name, "name", "", "New name")
		flags.StringSlice("fields", nil, "Select resource or operation columns in table output")
	}
	var deleteMode string
	if action == "delete" {
		flags.StringVar(&deleteMode, "delete-mode", "Permissive", "Server deletion mode (Permissive)")
	}
	if binding {
		flags.StringVar(&input.account, "account", "", "Account name or UUID to bind")
	}
	exact := flags.Bool("uuid-only", false, "Require UUIDs for existing resource selectors")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	preview := flags.Bool("dry-run", false, "Verify scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the identity operation")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		fields := strings.Fields("uuid name description type state")
		columns, err := o.actionColumns(cmd, fields)
		if err != nil {
			return err
		}
		if strings.TrimSpace(args[0]) == "" || *timeout <= 0 || binding && strings.TrimSpace(input.account) == "" ||
			flags.Changed("name") && strings.TrimSpace(input.name) == "" {
			return output.Failure(output.Usage, "Specify a resource, required account and a positive timeout.")
		}
		if action == "delete" && deleteMode != "Permissive" {
			return output.Failure(output.Usage, "Identity deletion supports Permissive mode.")
		}
		if err := o.requireConfirmation(cmd, action+" "+kind, *preview, *yes); err != nil {
			return err
		}
		if input.passwordStdin && !*preview && !*yes {
			return output.Failure(output.Usage, "--password-stdin requires --yes because stdin carries the password.")
		}

		id := input.id
		if create {
			input.name = args[0]
			if !flags.Changed("resource-uuid") {
				id, err = newResourceUUID()
				if err != nil {
					return err
				}
			}
			if !management.IsUUID(id) {
				return output.Failure(output.Usage, "Expected an exact new account or role UUID.")
			}
			for _, tag := range input.tagIDs {
				if !management.IsUUID(tag) {
					return output.Failure(output.Usage, "Expected exact UUIDs for existing tags.")
				}
			}
		}
		result := serviceActionResult{Operation: action, Kind: kind, UUID: id, Status: "skipped", Target: management.Inventory{}}
		change, expected, err := input.prepareIdentity(cmd, action, resource, id, *preview, result.Target)
		if err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *preview)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()

		var current management.Inventory
		var present bool
		if create {
			if err := requireUnusedResource(ctx, cli, resource, id); err != nil {
				return err
			}
		} else {
			current, err = cli.Resolve(ctx, resource, args[0], *exact)
			if err != nil {
				return err
			}
			id, result.UUID = current.Text("uuid"), current.Text("uuid")
			if !management.IsUUID(args[0]) {
				current, err = cli.Get(ctx, resource, id)
				if err != nil {
					return err
				}
			}
			if resource == management.Roles && (action == "update" || action == "delete") && current.Text("type") != "Customized" {
				return output.Failure(output.Conflict, "Only customized roles can be changed or deleted.")
			}
			if action == "delete" {
				if err := checkIdentityDeletion(ctx, cli, resource, id); err != nil {
					return err
				}
			} else if binding {
				account, err := cli.Resolve(ctx, management.Accounts, input.account, *exact)
				if err != nil {
					return err
				}
				change.AccountID = account.Text("uuid")
				result.Target["accountUuid"] = change.AccountID
				present, err = cli.HasDirectRole(ctx, id, change.AccountID)
				if err != nil {
					return err
				}
			} else if resource == management.Roles && input.statements == "" {
				expected, err = observedRolePolicies(current)
				if err != nil {
					return err
				}
			}
		}

		if columns != nil {
			result.Resource = projectMetadataPreview(resource, current, result.Target, fields)
		}
		attach := action == "attach-account"
		if *preview || binding && present == attach {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if action == "update" {
			unchanged := identityMetadataMatches(current, result.Target)
			if resource == management.Roles {
				before, err := observedRolePolicies(current)
				if err != nil {
					return err
				}
				unchanged = unchanged && slices.Equal(before, expected)
			}
			if unchanged && change.UpdateAccount.Params.Password == nil {
				return o.printServiceActionColumns(cmd, result, columns)
			}
			// Account updates reject even the same name when sent explicitly.
			if resource == management.Accounts && current.Text("name") == input.name {
				change.UpdateAccount.Params.Name = ""
			}
		}
		scope := kind + " " + id
		if binding {
			scope += " and account " + change.AccountID
		}
		confirmed, err := confirmServiceAction(ctx, cmd, action, contextName, scope, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceActionColumns(cmd, result, columns)
		}
		if action == "delete" {
			if err := checkIdentityDeletion(ctx, cli, resource, id); err != nil {
				return err
			}
		}
		if !*yes && binding {
			now, err := cli.HasDirectRole(ctx, id, change.AccountID)
			if err != nil {
				return err
			}
			if now != present {
				return output.Failure(output.Conflict, "The role association changed during confirmation.")
			}
		}
		outcome, err := cli.ChangeIdentity(ctx, action, resource, id, change)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		observed, err := verifyIdentityChange(ctx, cli, action, resource, id, change.AccountID, result.Target, expected)
		if err != nil {
			diagnostic := &output.Error{Code: output.Describe(err).Code, Phase: "resource",
				Message: "The identity operation outcome is unknown. Read the same resource and its relationships before retrying."}
			return o.reportServiceFailure(cmd, result, diagnostic, true)
		}
		if observed != nil {
			result.Resource = simpleListRow(observed, resource, fields)
		}
		result.Status = "succeeded"
		return o.printServiceActionColumns(cmd, result, columns)
	}
	return cmd
}

func (input identityActionOptions) prepareIdentity(cmd *cobra.Command, action, resource, id string, preview bool, target management.Inventory) (management.IdentityChange, []string, error) {
	change := management.IdentityChange{}
	if action != "create" && action != "update" {
		return change, nil, nil
	}
	var description *string
	if cmd.Flags().Changed("description") {
		description, target["description"] = &input.description, input.description
	}
	if input.name != "" {
		target["name"] = input.name
	}
	if resource == management.Accounts {
		newPassword := input.passwordStdin || input.passwordFile != ""
		if input.passwordStdin && input.passwordFile != "" || action == "create" && !newPassword ||
			input.oldPasswordFile != "" && !newPassword ||
			action == "update" && len(target) == 0 && !newPassword && input.accountState == "" {
			return change, nil, output.Failure(output.Usage, "Specify the requested account changes and one password source when needed.")
		}
		if action == "create" && input.accountType != "Normal" && input.accountType != "SystemAdmin" ||
			input.accountState != "" && input.accountState != "Enabled" && input.accountState != "Disabled" && input.accountState != "Staled" {
			return change, nil, output.Failure(output.Usage, "Specify a supported account type and state.")
		}
		password, err := digestAccountPassword(cmd.InOrStdin(), input.passwordFile, input.passwordStdin, preview)
		if err != nil {
			return change, nil, err
		}
		old, err := digestAccountPassword(cmd.InOrStdin(), input.oldPasswordFile, false, preview)
		if err != nil {
			return change, nil, err
		}
		if input.accountState != "" {
			target["state"] = input.accountState
		}
		if newPassword {
			target["passwordChange"] = true
		}
		if action == "create" {
			target["type"] = input.accountType
			if input.accountState == "" {
				input.accountState, target["state"] = "Enabled", "Enabled"
			}
			params := param.CreateAccountParamDetail{Name: input.name, Type: &input.accountType, State: &input.accountState,
				Description: description, ResourceUuid: &id, TagUuids: input.tagIDs}
			if password != nil {
				params.Password = *password
			}
			change.CreateAccount = param.CreateAccountParam{BaseParam: input.tags, Params: params}
		} else {
			change.UpdateAccount.Params = param.UpdateAccountParamDetail{Name: input.name, Description: description,
				Password: password, OldPassword: old, State: pointerIfSet(input.accountState)}
		}
		return change, nil, nil
	}

	var policies []any
	var expected []string
	if cmd.Flags().Changed("statements-file") {
		var err error
		policies, expected, err = loadRolePolicies(input.statements)
		if err != nil {
			return change, nil, err
		}
		target["statementCount"] = len(policies)
	}
	if action == "create" {
		target["type"] = "Customized"
		change.CreateRole = param.CreateRoleParam{BaseParam: input.tags, Params: param.CreateRoleParamDetail{
			Name: input.name, Description: description, Policies: policies, ResourceUuid: &id, TagUuids: input.tagIDs,
		}}
	} else {
		if len(target) == 0 {
			return change, nil, output.Failure(output.Usage, "Specify a role metadata or statement change.")
		}
		params := param.UpdateRoleParamDetail{Name: input.name, Description: description, CreatePolicies: policies}
		if cmd.Flags().Changed("statements-file") {
			replace := true
			params.ClearPoliciesBeforeUpdate = &replace
		}
		change.UpdateRole.Params = params
	}
	return change, expected, nil
}

func digestAccountPassword(stdin io.Reader, file string, fromStdin, preview bool) (*string, error) {
	source := stdin
	if file != "" {
		handle, err := os.Open(file)
		if err != nil {
			return nil, output.Failure(output.Usage, "Could not read the account password file.")
		}
		defer handle.Close()
		source = handle
	} else if !fromStdin || preview {
		return nil, nil
	}
	secret, err := readSecret(source)
	if file != "" {
		secret = strings.TrimSuffix(strings.TrimSuffix(secret, "\n"), "\r")
	}
	if err != nil || secret == "" {
		return nil, output.Failure(output.Usage, "Expected a nonempty UTF-8 account password.")
	}
	if preview {
		return nil, nil
	}
	digest := fmt.Sprintf("%x", sha512.Sum512([]byte(secret)))
	return &digest, nil
}

func identityMetadataMatches(row, target management.Inventory) bool {
	for _, field := range []string{"name", "description", "state", "type"} {
		if value, exists := target[field]; exists && row.Text(field) != value {
			return false
		}
	}
	return true
}

func checkIdentityDeletion(ctx context.Context, cli *management.InventoryClient, resource, id string) error {
	if resource == management.Accounts {
		// AccountBase removes quota records, and RBAC installs this predefined role on every new account.
		const defaultAccountRole = "80315b1f85314917826b182bf6def552"
		if err := requireNoServiceReferences(ctx, cli, management.AccountResources, "accountUuid="+id, "resourceType!=QuotaVO"); err != nil {
			return err
		}
		return requireNoServiceReferences(ctx, cli, management.RoleAccounts, "accountUuid="+id, "roleUuid!="+defaultAccountRole)
	}
	if err := requireNoServiceReferences(ctx, cli, management.RoleAccounts, "roleUuid="+id); err != nil {
		return err
	}
	params := param.NewQueryParam()
	groups, err := query.Run(ctx, cli, management.AccountGroups, &params, true, 0, 100)
	if err != nil {
		return err
	}
	for _, group := range groups.Items {
		roles, err := cli.ReadDirectAccountGroupRoles(ctx, group.Text("uuid"))
		if err != nil {
			return err
		}
		for _, role := range roles {
			if strings.EqualFold(role.UUID, id) {
				return output.Failure(output.Conflict, "The role still has a direct grant to an account group. Remove the group grant before deleting the role.")
			}
		}
	}
	return nil
}

func verifyIdentityChange(ctx context.Context, cli *management.InventoryClient, action, resource, id, account string, target management.Inventory, expectedPolicies []string) (management.Inventory, error) {
	row, err := cli.Get(ctx, resource, id)
	if action == "delete" {
		if output.Describe(err).Code == output.NotFound {
			return nil, nil
		}
		if err == nil {
			err = output.Failure(output.Conflict, "The identity record remains visible.")
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	if account != "" {
		if _, err := cli.Get(ctx, management.Accounts, account); err != nil {
			return nil, err
		}
		present, err := cli.HasDirectRole(ctx, id, account)
		if err == nil && present != (action == "attach-account") {
			err = output.Failure(output.Conflict, "The direct role grant differs from the requested state.")
		}
		return row, err
	}
	if !identityMetadataMatches(row, target) {
		return nil, output.Failure(output.Conflict, "The identity metadata differs from the requested state.")
	}
	if resource == management.Roles {
		observed, err := observedRolePolicies(row)
		if err != nil {
			return nil, err
		}
		if !slices.Equal(expectedPolicies, observed) {
			return nil, output.Failure(output.Conflict, "The role statements differ from the requested state.")
		}
	}
	return row, nil
}
