package command

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type nativeRolePolicy struct {
	effect    string
	action    string
	resources []string
}

func loadRolePolicies(path string) ([]any, []string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, output.Failure(output.Usage, "Could not read the selected role statements file.")
	}
	defer file.Close()
	const limit = 1024 * 1024
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	var statements []json.RawMessage
	if err != nil || len(data) > limit || json.Unmarshal(data, &statements) != nil || statements == nil {
		return nil, nil, output.Failure(output.Usage, "Expected a JSON array of native role statements up to 1 MiB.")
	}
	policies := []nativeRolePolicy{}
	for _, statement := range statements {
		rows, valid := parseRolePolicyJSON(statement)
		if !valid {
			return nil, nil, output.Failure(output.Usage, "An invalid role statement was found. Use Allow or Exclude, API actions and optional exact resource UUIDs.")
		}
		policies = append(policies, rows...)
	}
	expected := rolePolicySet(policies)
	submitted := make([]any, len(policies))
	for i, policy := range policies {
		statement := policy.effect + ": " + policy.action
		if len(policy.resources) > 0 {
			statement += " -> " + strings.Join(policy.resources, ",")
		}
		submitted[i] = statement
	}
	return submitted, expected, nil
}

func parseRolePolicyJSON(statement json.RawMessage) ([]nativeRolePolicy, bool) {
	var expression string
	if json.Unmarshal(statement, &expression) == nil && expression != "" {
		policy, ok := parseNativeRolePolicy(expression, false)
		return []nativeRolePolicy{policy}, ok
	}
	var object struct {
		Name      string          `json:"name"`
		Effect    string          `json:"effect"`
		Actions   json.RawMessage `json:"actions"`
		Resources json.RawMessage `json:"resources"`
	}
	decoder := json.NewDecoder(bytes.NewReader(statement))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&object) != nil {
		return nil, false
	}
	actions, valid := rolePolicyStrings(object.Actions)
	resources, hasResources := rolePolicyStrings(object.Resources)
	if !valid || !hasResources || len(actions) == 0 {
		return nil, false
	}
	policies := make([]nativeRolePolicy, 0, len(actions))
	for _, action := range actions {
		policy, valid := normalizeRolePolicy(object.Effect, action, resources, false)
		if !valid {
			return nil, false
		}
		policies = append(policies, policy)
	}
	return policies, true
}

func rolePolicyStrings(raw json.RawMessage) ([]string, bool) {
	var list []string
	if raw == nil || json.Unmarshal(raw, &list) == nil {
		return list, true
	}
	var text string
	if json.Unmarshal(raw, &text) != nil || strings.TrimSpace(text) == "" {
		return nil, false
	}
	return []string{text}, true
}

func parseNativeRolePolicy(expression string, readBack bool) (nativeRolePolicy, bool) {
	head, tail, scoped := strings.Cut(expression, "->")
	head = strings.TrimSpace(head)
	effect, action := "", head
	if left, right, found := strings.Cut(head, ":"); found && (left == "Allow" || left == "Exclude") {
		effect, action = left, right
	}
	var resources []string
	if scoped {
		resources = []string{tail}
	}
	return normalizeRolePolicy(effect, action, resources, readBack)
}

func normalizeRolePolicy(effect, action string, raw []string, readBack bool) (nativeRolePolicy, bool) {
	if effect == "" {
		effect = "Allow"
	}
	action = strings.TrimSpace(action)
	if short, ok := strings.CutPrefix(action, "org.zstack."); ok {
		action = "." + short
	}
	if (effect != "Allow" && effect != "Exclude") || action == "" || strings.Contains(action, "->") {
		return nativeRolePolicy{}, false
	}
	policy := nativeRolePolicy{effect: effect, action: action}
	for _, value := range raw {
		for _, resource := range strings.Split(value, ",") {
			resource = strings.TrimSpace(resource)
			id := resource
			if readBack {
				id = strings.TrimPrefix(id, "Exclude:")
			}
			if !management.IsUUID(id) {
				return nativeRolePolicy{}, false
			}
			if id == resource {
				policy.resources = append(policy.resources, strings.ToLower(id))
			} else {
				policy.resources = append(policy.resources, "Exclude:"+strings.ToLower(id))
			}
		}
	}
	return policy, true
}

// Native RBAC groups statements by exact action. Its latest effect replaces
// prior effects and an unscoped statement supersedes resource-specific entries.
func rolePolicySet(policies []nativeRolePolicy) []string {
	byAction := make(map[string]nativeRolePolicy)
	for _, policy := range policies {
		current, exists := byAction[policy.action]
		if !exists || current.effect != policy.effect || len(policy.resources) == 0 {
			byAction[policy.action] = policy
		} else if len(current.resources) != 0 {
			current.resources = append(slices.Clone(current.resources), policy.resources...)
			byAction[policy.action] = current
		}
	}
	result := make([]string, 0, len(byAction))
	for _, policy := range byAction {
		resources := slices.Clone(policy.resources)
		slices.Sort(resources)
		result = append(result, policy.effect+": "+policy.action+" -> "+strings.Join(slices.Compact(resources), ","))
	}
	slices.Sort(result)
	return result
}

func observedRolePolicies(row management.Inventory) ([]string, error) {
	items, ok := row["policies"].([]any)
	if !ok {
		return nil, output.Failure(output.API, "The role statements have an invalid shape.")
	}
	policies := make([]nativeRolePolicy, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			if policy, valid := parseNativeRolePolicy(text, true); valid {
				policies = append(policies, policy)
				continue
			}
		}
		return nil, output.Failure(output.API, "The role includes an unreadable native statement.")
	}
	return rolePolicySet(policies), nil
}
