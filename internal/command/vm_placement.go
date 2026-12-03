package command

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type vmPlacementResult struct {
	Operation  string               `json:"operation" yaml:"operation"`
	SourceUUID string               `json:"sourceUuid" yaml:"sourceUuid"`
	Name       string               `json:"name,omitempty" yaml:"name,omitempty"`
	HostUUID   string               `json:"destinationHostUuid,omitempty" yaml:"destinationHostUuid,omitempty"`
	Storage    string               `json:"destinationPrimaryStorageUuid,omitempty" yaml:"destinationPrimaryStorageUuid,omitempty"`
	Data       bool                 `json:"withDataVolumes" yaml:"withDataVolumes"`
	Snapshots  bool                 `json:"withSnapshots" yaml:"withSnapshots"`
	Strategy   string               `json:"strategy,omitempty" yaml:"strategy,omitempty"`
	Status     string               `json:"status" yaml:"status"`
	Outcome    string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	Instance   management.Inventory `json:"instance,omitempty" yaml:"instance,omitempty"`
}

var placementVMFields = strings.Fields("uuid name state hostUuid clusterUuid rootVolumeUuid")

func (o *options) vmPlacementCommand(operation string) *cobra.Command {
	cmd := &cobra.Command{Use: operation + " <name-or-uuid>", Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	var host, storage, name, strategy string
	var data, snapshots bool
	switch operation {
	case "clone":
		cmd.Short = "Clone a VM and read back the new instance and its disks"
		flags.StringVar(&name, "name", "", "Name of the new VM")
		flags.BoolVar(&data, "full", false, "Include attached data volumes in the clone")
		flags.StringVar(&strategy, "strategy", "InstantStart", "Clone strategy (InstantStart or CreateStopped)")
	case "migrate":
		cmd.Short = "Migrate a running VM to another host"
		flags.StringVar(&host, "host", "", "Destination host name or UUID")
	case "migrate-storage":
		cmd.Short = "Migrate VM disks to a candidate primary storage"
		flags.StringVar(&storage, "primary-storage", "", "Destination primary storage name or UUID")
		flags.StringVar(&host, "host", "", "Optional destination host name or UUID")
		flags.BoolVar(&data, "with-data-volumes", true, "Include attached data volumes")
		flags.BoolVar(&snapshots, "with-snapshots", true, "Include snapshots of migrated volumes")
	}
	timeout := flags.Duration("request-timeout", 30*time.Minute, "Deadline for lookup, submission, polling and readback")
	exact := flags.Bool("uuid-only", false, "Require exact UUIDs for existing resources")
	yes := flags.BoolP("yes", "y", false, "Confirm this VM operation")
	dryRun := flags.Bool("dry-run", false, "Verify the selected target without writing")
	flags.StringSlice("fields", nil, "Select VM or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, vmColumns, "sourceUuid", "destinationHostUuid", "destinationPrimaryStorageUuid")
		if err != nil {
			return err
		}
		if *timeout <= 0 || operation == "migrate" && strings.TrimSpace(host) == "" ||
			operation == "migrate-storage" && strings.TrimSpace(storage) == "" ||
			operation == "clone" && (strings.TrimSpace(name) == "" || strategy != "CreateStopped" && strategy != "InstantStart") ||
			flags.Changed("host") && strings.TrimSpace(host) == "" {
			return output.Failure(output.Usage, "Specify the required destination, a valid clone strategy when cloning, and a positive timeout.")
		}
		if err := o.requireConfirmation(cmd, "VM "+operation, *dryRun, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		cli, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		source, err := cli.Resolve(ctx, management.Instances, args[0], *exact)
		if err != nil {
			return err
		}
		result := vmPlacementResult{
			Operation: operation, SourceUUID: source.Text("uuid"), Name: name,
			Data: data, Snapshots: snapshots, Strategy: strategy, Status: "skipped",
		}
		var volumes []management.Inventory
		var snapshotIDs map[string]string
		var localStorage, alreadyPlaced bool
		if operation == "clone" {
			if err := checkCloneSource(ctx, cli, source, name); err != nil {
				return err
			}
			volumes, err = placementVolumes(ctx, cli, source)
		} else {
			volumes, snapshotIDs, localStorage, alreadyPlaced, err = checkMigrationPlacement(ctx, cli, source, host, storage, *exact, &result)
		}
		if err != nil {
			return err
		}
		if alreadyPlaced {
			result.Instance, err = placementResultRow(source, columns)
			if err != nil {
				return err
			}
		}
		if *dryRun || alreadyPlaced {
			return o.printPlacement(cmd, result, columns)
		}
		if !*yes {
			target := "VM " + result.SourceUUID
			switch operation {
			case "clone":
				target += fmt.Sprintf(" as %q (%s, full=%t)", result.Name, result.Strategy, result.Data)
			case "migrate":
				target += " to host " + result.HostUUID
			case "migrate-storage":
				target += fmt.Sprintf(" to storage %s (host=%s, data volumes=%t, snapshots=%t)",
					result.Storage, result.HostUUID, result.Data, result.Snapshots)
			}
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printPlacement(cmd, result, columns)
			}
		}
		if operation == "migrate-storage" {
			if err := recheckStorageMigration(ctx, cli, source, volumes, snapshotIDs, localStorage, result); err != nil {
				return err
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		var outcome management.MutationOutcome
		if operation == "clone" {
			outcome, err = cli.CloneVM(ctx, result.SourceUUID, result.Name, result.Strategy, data)
		} else {
			destination := param.PrimaryStorageMigrateVmParamDetail{
				DstPrimaryStorageUuid: result.Storage, WithDataVolumes: &data, WithSnapshots: &snapshots,
			}
			outcome, err = cli.MigrateVM(ctx, result.SourceUUID, result.HostUUID, destination)
		}
		if err != nil {
			return o.reportPlacementFailure(cmd, result, err, outcome.Unknown)
		}
		id := outcome.Inventory.Text("uuid")
		row, err := cli.Get(ctx, management.Instances, id)
		if err == nil && operation == "clone" {
			err = verifyVMClone(ctx, cli, row, volumes, result)
		} else if err == nil {
			err = verifyVMMigration(ctx, cli, source, row, volumes, snapshotIDs, localStorage, result)
		}
		if err != nil {
			failure := &output.Error{Code: output.Describe(err).Code, Phase: "resource",
				Message: "The VM placement result could not be verified. Read back VM " + id + " before retrying."}
			result.Instance = management.Inventory{"uuid": id}
			return o.reportPlacementFailure(cmd, result, failure, true)
		}
		result.Status = "succeeded"
		result.Instance, err = placementResultRow(row, columns)
		if err != nil {
			return err
		}
		return o.printPlacement(cmd, result, columns)
	}
	return cmd
}

func checkCloneSource(ctx context.Context, cli *management.InventoryClient, source management.Inventory, name string) error {
	if source.Text("type") != "UserVm" || !editableVMState(source.Text("state")) {
		return output.Failure(output.Conflict, "Clone requires a Running, Stopped or Paused user VM.")
	}
	params := param.NewQueryParam()
	params.AddQ("name=" + name).Limit(1).ReplyWithCount(true)
	page, err := cli.Page(ctx, management.Instances, &params)
	if err != nil {
		return err
	}
	if len(page.Items) != 0 || *page.Total != 0 {
		return output.Failure(output.Conflict, "The clone name is already in use. Query that name before retrying.")
	}
	return nil
}

func placementVolumes(ctx context.Context, cli *management.InventoryClient, vm management.Inventory) ([]management.Inventory, error) {
	vmID, root := vm.Text("uuid"), vm.Text("rootVolumeUuid")
	if !management.IsUUID(root) {
		return nil, output.Failure(output.API, "The VM response omitted its root volume UUID.")
	}
	rows, err := queryScopedRows(ctx, cli, management.Volumes, "vmInstanceUuid="+vmID)
	if err != nil {
		return nil, err
	}
	rootFound := false
	for _, row := range rows {
		id, kind := row.Text("uuid"), row.Text("type")
		size, _ := row["size"].(int64)
		shareable, _ := row["isShareable"].(bool)
		if !strings.EqualFold(vmID, row.Text("vmInstanceUuid")) || kind != "Root" && kind != "Data" ||
			kind == "Root" && !strings.EqualFold(root, id) || size <= 0 || shareable ||
			!management.IsUUID(row.Text("primaryStorageUuid")) || row.Text("status") != "Ready" {
			return nil, output.Failure(output.Conflict, "The VM disk inventory is inconsistent or contains an unsupported volume.")
		}
		rootFound = rootFound || kind == "Root"
	}
	if !rootFound {
		return nil, output.Failure(output.Conflict, "The attached volumes omit the expected root disk.")
	}
	return rows, nil
}

func verifyVMClone(ctx context.Context, cli *management.InventoryClient, vm management.Inventory, source []management.Inventory, result vmPlacementResult) error {
	state := "Running"
	if result.Strategy == "CreateStopped" {
		state = "Stopped"
	}
	if vm.Text("name") != result.Name || vm.Text("state") != state || vm.Text("type") != "UserVm" {
		return output.Failure(output.Conflict, "The cloned VM readback did not match its requested name, type and strategy.")
	}
	rows, err := placementVolumes(ctx, cli, vm)
	if err != nil {
		return err
	}
	type sizeAndType struct {
		kind string
		size int64
	}
	expected := make(map[sizeAndType]int)
	originalIDs := make(map[string]bool)
	for _, disk := range source {
		originalIDs[strings.ToLower(disk.Text("uuid"))] = true
		if result.Data || disk.Text("type") == "Root" {
			expected[sizeAndType{disk.Text("type"), disk["size"].(int64)}]++
		}
	}
	for _, disk := range rows {
		key := sizeAndType{disk.Text("type"), disk["size"].(int64)}
		if originalIDs[strings.ToLower(disk.Text("uuid"))] || expected[key] == 0 {
			return output.Failure(output.Conflict, "The clone contains an unexpected or reused disk.")
		}
		expected[key]--
	}
	for _, count := range expected {
		if count > 0 {
			return output.Failure(output.Conflict, "The clone is missing an expected disk.")
		}
	}
	return nil
}

func (o *options) reportPlacementFailure(cmd *cobra.Command, value vmPlacementResult, failure error, unknown bool) error {
	value.Status = "failed"
	if unknown {
		value.Outcome = "unknown"
	}
	if o.format == "json" || o.format == "yaml" {
		if err := o.printPlacement(cmd, value, nil); err != nil {
			return err
		}
	}
	return failure
}

func placementResultRow(row management.Inventory, columns []string) (management.Inventory, error) {
	if columns != nil {
		return listRow(row, management.Instances)
	}
	return simpleListRow(row, management.Instances, placementVMFields), nil
}

func (o *options) printPlacement(cmd *cobra.Command, value vmPlacementResult, columns []string) error {
	return o.print(cmd, value, func(w io.Writer) error {
		if columns != nil {
			return printActionTable(w, columns, value.Instance, management.Inventory{
				"operation": value.Operation, "operationStatus": value.Status, "outcome": value.Outcome,
				"name": value.Name, "sourceUuid": value.SourceUUID, "destinationHostUuid": value.HostUUID,
				"destinationPrimaryStorageUuid": value.Storage,
			})
		}
		return output.YAML(w, value)
	})
}
