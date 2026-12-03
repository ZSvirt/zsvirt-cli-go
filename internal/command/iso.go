package command

import (
	"context"
	"io"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

const cdromColumns = "name uuid vmInstanceUuid isoUuid deviceId occupant protocol description"

type isoResult struct {
	Operation string               `json:"operation" yaml:"operation"`
	VMUUID    string               `json:"vmUuid" yaml:"vmUuid"`
	DriveUUID string               `json:"cdromUuid" yaml:"cdromUuid"`
	ISOUUID   string               `json:"isoUuid,omitempty" yaml:"isoUuid,omitempty"`
	Status    string               `json:"status" yaml:"status"`
	Outcome   string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
	CDROM     management.Inventory `json:"cdrom,omitempty" yaml:"cdrom,omitempty"`
}

func (o *options) isoCommand(eject bool) *cobra.Command {
	operation, short := "attach-iso", "Insert an ISO into a VM CD-ROM"
	if eject {
		operation, short = "detach-iso", "Eject an ISO from a VM CD-ROM"
	}
	cmd := &cobra.Command{Use: operation + " <vm-name-or-uuid>", Short: short, Args: cobra.ExactArgs(1)}
	flags := cmd.Flags()
	drive := flags.String("cdrom", "", "Exact CD-ROM UUID")
	iso := flags.String("iso", "", "ISO image name or UUID")
	exact := flags.Bool("uuid-only", false, "Require exact VM, CD-ROM and ISO identities")
	dryRun := flags.Bool("dry-run", false, "Read back the proposed media change without writing")
	yes := flags.BoolP("yes", "y", false, "Confirm the ISO change")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, API job and readback")
	flags.StringSlice("fields", nil, "Select CD-ROM or operation columns in table output")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		columns, err := o.actionColumns(cmd, strings.Fields(cdromColumns), "vmUuid", "cdromUuid", "requestedIsoUuid")
		if err != nil {
			return err
		}
		if *timeout <= 0 || strings.TrimSpace(args[0]) == "" || !eject && strings.TrimSpace(*iso) == "" ||
			flags.Changed("cdrom") && !management.IsUUID(*drive) || flags.Changed("iso") && strings.TrimSpace(*iso) == "" ||
			*exact && (!management.IsUUID(args[0]) || !management.IsUUID(*drive) || *iso != "" && !management.IsUUID(*iso)) {
			return output.Failure(output.Usage, "Expected the VM, an ISO for insertion, and exact IDs with --uuid-only.")
		}
		if err := o.requireConfirmation(cmd, operation, *dryRun, *yes); err != nil {
			return err
		}
		contextName, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		result, skip, err := inspectISOChange(ctx, client, args[0], *drive, *iso, *exact, eject)
		if err != nil {
			return err
		}
		result.Operation, result.Status = operation, "skipped"
		if *dryRun || skip {
			return o.printISOResult(cmd, result, columns)
		}
		if !*yes {
			target := "ISO " + result.ISOUUID + " at drive " + result.DriveUUID + " on VM " + result.VMUUID
			confirmed, err := confirmResourceAction(ctx, cmd, operation, contextName, target)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printISOResult(cmd, result, columns)
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := client.ChangeISO(ctx, result.VMUUID, result.DriveUUID, result.ISOUUID, eject)
		if err != nil {
			result.Status = "failed"
			if outcome.Unknown {
				result.Outcome = "unknown"
			}
			if o.format == "json" || o.format == "yaml" {
				if printErr := o.printISOResult(cmd, result, nil); printErr != nil {
					return printErr
				}
			}
			return err
		}
		result.Status = "succeeded"
		result.CDROM = simpleListRow(outcome.Inventory, management.CDROMs, strings.Fields(cdromColumns))
		return o.printISOResult(cmd, result, columns)
	}
	return cmd
}

func inspectISOChange(ctx context.Context, client *management.InventoryClient, vmSelector, driveID, isoSelector string, exact, eject bool) (isoResult, bool, error) {
	result := isoResult{}
	vm, err := client.Resolve(ctx, management.Instances, vmSelector, exact)
	if err != nil {
		return result, false, err
	}
	switch vm.Text("state") {
	case "Running", "Stopped", "Paused":
	default:
		return result, false, output.Failure(output.Conflict, "The VM must be Running, Stopped or Paused to change its ISO.")
	}
	result.VMUUID = vm.Text("uuid")
	isoID := isoSelector
	if isoSelector != "" && (!eject || !management.IsUUID(isoSelector)) {
		row, err := client.Resolve(ctx, management.Images, isoSelector, exact)
		if err != nil {
			return result, false, err
		}
		if !eject && (row.Text("mediaType") != "ISO" || row.Text("state") != "Enabled" || row.Text("status") != "Ready") {
			return result, false, output.Failure(output.Conflict, "The selected image is not a Ready, Enabled ISO.")
		}
		isoID = row.Text("uuid")
	}
	drives, err := queryScopedRows(ctx, client, management.CDROMs, "vmInstanceUuid="+result.VMUUID)
	if err != nil {
		return result, false, err
	}
	var selected []management.Inventory
	var mounted []management.Inventory
	for _, drive := range drives {
		if !strings.EqualFold(drive.Text("vmInstanceUuid"), result.VMUUID) {
			return result, false, output.Failure(output.Conflict, "A CD-ROM does not belong to the selected VM.")
		}
		current := drive.Text("isoUuid")
		if isoID != "" && strings.EqualFold(current, isoID) {
			mounted = append(mounted, drive)
		}
		if driveID != "" {
			if strings.EqualFold(drive.Text("uuid"), driveID) {
				selected = append(selected, drive)
			}
		} else if eject && current != "" && (isoID == "" || strings.EqualFold(isoID, current)) ||
			!eject && current == "" && drive.Text("occupant") == "" {
			selected = append(selected, drive)
		}
	}
	if !eject && driveID == "" && len(mounted) != 0 {
		selected = mounted
	}
	if len(selected) != 1 {
		return result, false, output.Failure(output.Conflict, "Could not select one suitable CD-ROM. Pass its exact --cdrom UUID.")
	}
	row := selected[0]
	result.DriveUUID, result.ISOUUID = row.Text("uuid"), isoID
	result.CDROM = simpleListRow(row, management.CDROMs, strings.Fields(cdromColumns))
	current := row.Text("isoUuid")
	occupant := row.Text("occupant")
	if occupant != "" && occupant != "ISO" || occupant == "ISO" && !management.IsUUID(current) {
		return result, false, output.Failure(output.Conflict, "The selected CD-ROM is occupied by other or unidentified media.")
	}
	if eject {
		if current == "" {
			if isoID == "" {
				return result, true, nil
			}
			return result, false, output.Failure(output.Conflict, "The expected ISO is not in the selected drive.")
		}
		if !management.IsUUID(current) || isoID != "" && !strings.EqualFold(current, isoID) {
			return result, false, output.Failure(output.Conflict, "The selected drive contains a different ISO.")
		}
		result.ISOUUID = current
		for _, other := range drives {
			if !strings.EqualFold(other.Text("uuid"), result.DriveUUID) && strings.EqualFold(other.Text("isoUuid"), current) {
				return result, false, output.Failure(output.Conflict, "The ISO is not uniquely associated with the selected drive.")
			}
		}
		return result, false, nil
	}
	if len(mounted) == 1 && strings.EqualFold(current, isoID) {
		return result, true, nil
	}
	if current != "" || len(mounted) != 0 {
		return result, false, output.Failure(output.Conflict, "Eject the existing media or select a different ISO and drive.")
	}
	return result, false, nil
}

func (o *options) printISOResult(cmd *cobra.Command, result isoResult, columns []string) error {
	return o.print(cmd, result, func(w io.Writer) error {
		if columns != nil {
			return printActionTable(w, columns, result.CDROM, management.Inventory{
				"operation": result.Operation, "operationStatus": result.Status, "outcome": result.Outcome,
				"vmUuid": result.VMUUID, "cdromUuid": result.DriveUUID, "requestedIsoUuid": result.ISOUUID,
			})
		}
		return output.YAML(w, result)
	})
}
