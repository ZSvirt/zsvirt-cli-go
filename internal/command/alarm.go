package command

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const alarmFields = "name uuid namespace metricName comparisonOperator threshold period status state enableRecovery description repeatInterval repeatCount emergencyLevel"

func (o *options) createAlarmCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "alarm <name>", Short: "Create a monitoring alarm", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var spec param.CreateAlarmParamDetail
	flags.StringVar(&spec.Namespace, "namespace", "", "Metric namespace")
	flags.StringVar(&spec.MetricName, "metric", "", "Metric name")
	flags.StringVar(&spec.ComparisonOperator, "operator", "", "Native comparison operator")
	flags.Float64Var(&spec.Threshold, "threshold", 0, "Nonnegative metric threshold")
	description := flags.StringP("description", "d", "", "Alarm description")
	period := flags.Int("period", 0, "Metric period in seconds")
	interval := flags.Int("repeat-interval", 0, "Repeat interval in seconds")
	repeats := flags.Int("repeat-count", -1, "Repeat count")
	kind := flags.String("type", "", "Alarm aggregation (Any or Average)")
	recovery := flags.Bool("enable-recovery", false, "Enable recovery notification")
	level := flags.String("emergency-level", "", "Emergency level (Emergent, Important or Normal)")
	labels := flags.StringArray("label", nil, "Metric label in key=value form (repeatable)")
	actions := flags.StringSlice("action", nil, "Existing notification action UUID[:type] (default type sns)")
	idFlag := flags.String("resource-uuid", "", "New alarm UUID (generated when omitted)")
	flags.StringSliceVar(&spec.TagUuids, "tag", nil, "Existing tag UUIDs")
	systemTags := flags.StringSlice("system-tag", nil, "System tags")
	userTags := flags.StringSlice("user-tag", nil, "User tags")
	preview := flags.Bool("dry-run", false, "Verify the alarm scope without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm creating the alarm and binding its actions")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		params := spec
		params.Name = args[0]
		if *timeout <= 0 || strings.TrimSpace(params.Name) == "" ||
			strings.TrimSpace(params.Namespace) == "" || strings.TrimSpace(params.MetricName) == "" ||
			!flags.Changed("threshold") || math.IsNaN(params.Threshold) || params.Threshold < 0 || params.Threshold > math.MaxInt64 {
			return output.Failure(output.Usage, "Specify a name, namespace, metric, finite nonnegative threshold and positive timeout.")
		}
		if !slices.Contains([]string{"GreaterThanOrEqualTo", "GreaterThan", "LessThan", "LessThanOrEqualTo"}, params.ComparisonOperator) {
			return output.Failure(output.Usage, "Specify a native comparison operator.")
		}
		if flags.Changed("type") && !slices.Contains([]string{"Any", "Average"}, *kind) ||
			flags.Changed("emergency-level") && !slices.Contains([]string{"Emergent", "Important", "Normal"}, *level) {
			return output.Failure(output.Usage, "Specify a supported alarm type and emergency level.")
		}
		if flags.Changed("period") && (*period <= 0 || *period > math.MaxInt32) ||
			*interval < 0 || *interval > math.MaxInt32 || *repeats < -1 || *repeats > math.MaxInt32 {
			return output.Failure(output.Usage, "Specify a positive period, nonnegative repeat interval and repeat count of at least -1.")
		}
		var err error
		params.Labels, params.Actions, err = parseAlarmRelations(*labels, *actions)
		if err != nil {
			return err
		}
		for _, tag := range params.TagUuids {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Expected exact UUIDs for --tag.")
			}
		}
		if err := o.requireConfirmation(cmd, "create alarm", *preview, *yes); err != nil {
			return err
		}
		id := strings.ToLower(*idFlag)
		if flags.Changed("resource-uuid") && !management.IsUUID(id) {
			return output.Failure(output.Usage, "Specify a valid --resource-uuid.")
		}
		if id == "" {
			id, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		params.ResourceUuid, params.Type = &id, pointerIfSet(*kind)
		expected := management.Inventory{"name": params.Name, "metricName": params.MetricName,
			"namespace": params.Namespace, "comparisonOperator": params.ComparisonOperator}
		if flags.Changed("description") {
			params.Description, expected["description"] = description, *description
		}
		if flags.Changed("period") {
			params.Period, expected["period"] = period, int64(*period)
		}
		if flags.Changed("repeat-interval") {
			params.RepeatInterval, expected["repeatInterval"] = interval, int64(*interval)
		}
		if flags.Changed("repeat-count") {
			params.RepeatCount, expected["repeatCount"] = repeats, int64(*repeats)
		}
		if flags.Changed("enable-recovery") {
			params.EnableRecovery, expected["enableRecovery"] = recovery, *recovery
		}
		if flags.Changed("emergency-level") {
			params.EmergencyLevel, expected["emergencyLevel"] = level, *level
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
		if err := requireUnusedResource(ctx, cli, management.Alarms, id); err != nil {
			return err
		}
		scope := management.Inventory{"name": params.Name, "namespace": params.Namespace, "metricName": params.MetricName,
			"comparisonOperator": params.ComparisonOperator, "threshold": params.Threshold, "labels": params.Labels, "actions": params.Actions}
		result := serviceActionResult{Operation: "create", Kind: "alarm", UUID: id, Status: "skipped", Target: scope}
		if *preview {
			for _, action := range params.Actions {
				if *action.ActionType != "sns" {
					continue
				}
				if _, err := cli.Get(ctx, management.SNSTopics, *action.ActionUuid); err != nil {
					if output.Describe(err).Code == output.NotFound {
						return output.Failure(output.NotFound, "The requested alarm SNS topic was not found.")
					}
					return err
				}
			}
			return o.printServiceAction(cmd, result)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Create", contextName, "alarm "+id+" for "+params.Namespace+"/"+params.MetricName, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceAction(cmd, result)
		}
		request := param.CreateAlarmParam{BaseParam: param.BaseParam{SystemTags: *systemTags, UserTags: *userTags}, Params: params}
		outcome, err := cli.ChangeAlarm(ctx, id, &request)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		row, err := cli.Get(ctx, management.Alarms, id)
		if err == nil && (!offeringMatches(row, expected) || !alarmThresholdMatches(row["threshold"], params.Threshold) ||
			!alarmRelationsMatch(row, id, params.Labels, params.Actions)) {
			err = output.Failure(output.Conflict, "The alarm settings or bindings did not match the requested state.")
		}
		if err != nil {
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status, result.Resource = "succeeded", simpleListRow(row, management.Alarms, strings.Fields(alarmFields))
		return o.printServiceAction(cmd, result)
	}
	return cmd
}

func (o *options) deleteAlarmCommand() *cobra.Command {
	cmd := &cobra.Command{Use: "alarm <name-or-uuid>", Short: "Delete an alarm and verify its removal", Args: cobra.ExactArgs(1), Aliases: []string{"alarms"}}
	flags := cmd.Flags()
	exact := flags.Bool("uuid-only", false, "Require an exact alarm UUID")
	preview := flags.Bool("dry-run", false, "Verify alarm identity without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm deleting the alarm")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, task and readback")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Specify a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, "delete alarm", *preview, *yes); err != nil {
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
		row, err := cli.Resolve(ctx, management.Alarms, args[0], *exact)
		if err != nil {
			return err
		}
		id := row.Text("uuid")
		result := serviceActionResult{Operation: "delete", Kind: "alarm", UUID: id, Status: "skipped",
			Target: simpleListRow(row, management.Alarms, strings.Fields("name namespace metricName"))}
		if *preview {
			return o.printServiceAction(cmd, result)
		}
		confirmed, err := confirmServiceAction(ctx, cmd, "Delete", contextName, "alarm "+id, *yes)
		if err != nil {
			return err
		}
		if !confirmed {
			return o.printServiceAction(cmd, result)
		}
		outcome, err := cli.ChangeAlarm(ctx, id, nil)
		if err != nil {
			return o.reportServiceFailure(cmd, result, err, outcome.Unknown)
		}
		if _, err = cli.Get(ctx, management.Alarms, id); output.Describe(err).Code != output.NotFound {
			if err == nil {
				err = output.Failure(output.Conflict, "The alarm remains visible after deletion.")
			}
			return o.reportServiceFailure(cmd, result, serviceReadbackError(err), true)
		}
		result.Status = "succeeded"
		return o.printServiceAction(cmd, result)
	}
	return cmd
}

func parseAlarmRelations(labelValues, actionValues []string) ([]param.LabelParam, []param.CreateAlarm_ActionParamParam, error) {
	labels := make([]param.LabelParam, 0, len(labelValues))
	seen := make(map[string]bool)
	for _, value := range labelValues {
		key, text, ok := strings.Cut(value, "=")
		if !ok || strings.TrimSpace(key) != key || key == "" || seen[key] {
			return nil, nil, output.Failure(output.Usage, "Use distinct alarm labels in key=value form.")
		}
		seen[key] = true
		// The native Label default is Equal.
		labels = append(labels, param.LabelParam{Key: &key, Value: &text})
	}
	actions := make([]param.CreateAlarm_ActionParamParam, 0, len(actionValues))
	clear(seen)
	for _, value := range actionValues {
		uuid, kind, specified := strings.Cut(value, ":")
		uuid = strings.ToLower(uuid)
		if !specified {
			kind = "sns"
		}
		key := uuid + ":" + kind
		if !management.IsUUID(uuid) || strings.TrimSpace(kind) != kind || kind == "" || seen[key] {
			return nil, nil, output.Failure(output.Usage, "Use distinct alarm actions in UUID[:type] form.")
		}
		seen[key] = true
		actions = append(actions, param.CreateAlarm_ActionParamParam{ActionUuid: &uuid, ActionType: &kind})
	}
	return labels, actions, nil
}

func alarmThresholdMatches(value any, threshold float64) bool {
	switch value := value.(type) {
	case int64:
		return float64(value) == threshold
	case float64:
		return value == threshold
	default:
		return false
	}
}

func alarmRelationsMatch(row management.Inventory, id string, labels []param.LabelParam, actions []param.CreateAlarm_ActionParamParam) bool {
	expectedLabels := make(map[string]string, len(labels))
	for _, label := range labels {
		expectedLabels[*label.Key] = *label.Value
	}
	expectedActions := make(map[string]bool, len(actions))
	for _, action := range actions {
		expectedActions[*action.ActionUuid+":"+*action.ActionType] = true
	}
	for _, relation := range []string{"labels", "actions"} {
		items, ok := row[relation].([]any)
		if !ok && row[relation] != nil {
			return false
		}
		for _, item := range items {
			record, _ := item.(map[string]any)
			ref := management.Inventory(record)
			owner := ref.Text("alarmUuid")
			if (relation == "actions" || owner != "") && !strings.EqualFold(owner, id) {
				return false
			}
			if relation == "labels" {
				key, operator := ref.Text("key"), ref.Text("operator")
				value, exists := expectedLabels[key]
				actual, hasValue := ref["value"].(string)
				if !exists || !hasValue || value != actual || operator != "Equal" && operator != "=" {
					return false
				}
				delete(expectedLabels, key)
			} else {
				key := strings.ToLower(ref.Text("actionUuid")) + ":" + ref.Text("actionType")
				if !expectedActions[key] {
					return false
				}
				delete(expectedActions, key)
			}
		}
	}
	return len(expectedLabels) == 0 && len(expectedActions) == 0
}
