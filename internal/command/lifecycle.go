package command

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
	"golang.org/x/term"
)

type vmActionItem struct {
	UUID      string               `json:"uuid" yaml:"uuid"`
	Status    string               `json:"status" yaml:"status"`
	Inventory management.Inventory `json:"inventory,omitempty" yaml:"inventory,omitempty"`
	Requested management.Inventory `json:"requested,omitempty" yaml:"requested,omitempty"`
	Error     *output.Diagnostic   `json:"error,omitempty" yaml:"error,omitempty"`
	Outcome   string               `json:"outcome,omitempty" yaml:"outcome,omitempty"`
}

func (o *options) instanceCommand() *cobra.Command {
	root := &cobra.Command{Use: "instance", Short: "Manage virtual machine instances"}
	addActionPreviewFlags(root)
	root.Flags().BoolP("yes", "y", false, "Confirm the action on the selected VM")
	for _, action := range []struct {
		name, label, initialState, completedState string
	}{
		{"start", "Start", "Stopped", "Running"},
		{"stop", "Stop", "Running", "Stopped"},
		{"restart", "Restart", "Running", "Running"},
		{"pause", "Pause", "Running", "Paused"},
		{"resume", "Resume", "Paused", "Running"},
		{"recover", "Recover", "Destroyed", "Stopped"},
		{"update", "Update", "", ""},
	} {
		root.AddCommand(o.vmActionCommand(action.name, action.label, action.initialState, action.completedState))
	}
	root.AddCommand(o.portGroupAction("attach-port-group", true), o.portGroupAction("detach-port-group", false))
	root.AddCommand(o.dataVolumeAction("attach", true), o.dataVolumeAction("detach", true))
	root.AddCommand(o.backupCommand("vm-backup"), o.backupCommand("create-from-backup"), o.backupCommand("revert-backup"))
	root.AddCommand(o.isoCommand(false), o.isoCommand(true))
	root.AddCommand(o.vmPlacementCommand("clone"), o.vmPlacementCommand("migrate"), o.vmPlacementCommand("migrate-storage"))
	return root
}

func (o *options) vmActionCommand(operation, label, initialState, completedState string) *cobra.Command {
	cmd := &cobra.Command{
		Use:         operation + " <name-or-uuid>",
		Short:       label + " one VM and report its API operation result",
		Args:        cobra.ExactArgs(1),
		Annotations: map[string]string{"vm-action": operation},
	}
	flags := cmd.Flags()
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for target lookup, submission and API job polling")
	exact := flags.Bool("uuid-only", false, "Require an exact UUID")
	dryRun := flags.Bool("dry-run", false, "Preview a "+operation+" without sending a write request")
	yes := flags.BoolP("yes", "y", false, "Confirm the operation on the selected VM")
	fields := flags.StringSlice("fields", nil, "Select VM columns in table output")
	var actionOptions management.VMActionOptions
	var description, memory, reservedMemory, platform, guestOS string
	var defaultGroupFlag, legacyDefaultGroup, parentSwitchFlag string
	var confirmedVM string
	var cpu int
	if operation == "stop" {
		flags.BoolVar(&actionOptions.StopHA, "stop-ha", true, "Completely shut down an HA VM")
	}
	if operation == "delete" || operation == "expunge" {
		flags.DurationVar(&actionOptions.RemovalPollInterval, "interval", 0, "Poll for confirmed removal at this interval when specified")
	}
	if operation == "delete" || operation == "expunge" || operation == "recover" {
		flags.StringVar(&confirmedVM, "confirmed-vm", "", "VM state and root volume observed by the PowerShell confirmation")
		_ = flags.MarkHidden("confirmed-vm")
	}
	if operation == "update" {
		flags.StringVar(&actionOptions.Update.Name, "name", "", "New VM name")
		flags.StringVarP(&description, "description", "d", "", "New VM description")
		flags.IntVar(&cpu, "cpu", 0, "New number of vCPUs (1-1024)")
		flags.StringVar(&memory, "memory", "", "New memory size in bytes or binary units")
		flags.StringVar(&reservedMemory, "reserved-memory", "", "New reserved memory in bytes or binary units (0 to clear)")
		flags.StringVar(&platform, "platform", "", "VM platform (Linux, Windows, Other, Paravirtualization, WindowsVirtio)")
		flags.StringVar(&guestOS, "guest-os-type", "", "Guest operating system type")
		flags.StringVar(&defaultGroupFlag, "default-port-group", "", "Exact UUID of an attached native port group")
		flags.StringVar(&legacyDefaultGroup, "default-l3-network", "", "Attached basic L3 or native port group name or UUID")
		flags.StringVar(&parentSwitchFlag, "vswitch", "", "Exact parent vSwitch UUID for the default port group")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 {
			return output.Failure(output.Usage, "Request timeout must be positive.")
		}
		if flags.Changed("interval") && actionOptions.RemovalPollInterval <= 0 {
			return output.Failure(output.Usage, "Removal polling interval must be positive.")
		}
		if (o.format == "json" || o.format == "yaml") && len(*fields) > 0 {
			return output.Failure(output.Usage, "Structured "+operation+" output uses a fixed schema.")
		}
		hasConfirmation := flags.Changed("confirmed-vm")
		confirmedState, confirmedRoot, hasSeparator := strings.Cut(confirmedVM, ":")
		if hasConfirmation && (!*exact || !*yes || *dryRun || !hasSeparator || confirmedState == "" ||
			confirmedRoot != "" && !management.IsUUID(confirmedRoot)) {
			return output.Failure(output.Usage, "Supply the PowerShell confirmation only for an exact, confirmed VM action.")
		}
		requested := management.Inventory{}
		defaultGroup, parentSwitch := defaultGroupFlag, parentSwitchFlag
		var defaultL3 *l3SettingTarget
		if operation == "update" {
			update := &actionOptions.Update
			if flags.Changed("name") && strings.TrimSpace(actionOptions.Update.Name) == "" {
				return output.Failure(output.Usage, "The new VM name must not be blank.")
			}
			if flags.Changed("description") {
				update.Description = &description
			}
			if flags.Changed("cpu") {
				if cpu < 1 || cpu > 1024 {
					return output.Failure(output.Usage, "CPU count must be between 1 and 1024.")
				}
				update.CpuNum, requested["cpuNum"] = &cpu, cpu
			}
			if flags.Changed("memory") {
				size, valid := parseSizeBytes(memory)
				if !valid || size == 0 {
					return output.Failure(output.Usage, "Expected a positive memory size in bytes or with an integer binary suffix.")
				}
				update.MemorySize, requested["memorySize"] = &size, size
			}
			if flags.Changed("reserved-memory") {
				size, valid := parseSizeBytes(reservedMemory)
				if !valid {
					return output.Failure(output.Usage, "Expected a non-negative reserved memory size in bytes or with an integer binary suffix.")
				}
				update.ReservedMemorySize, requested["reservedMemorySize"] = &size, size
			}
			if flags.Changed("platform") {
				if !slices.Contains(vmPlatforms, platform) {
					return output.Failure(output.Usage, "Specify a supported VM platform. See the command's --help.")
				}
				update.Platform, requested["platform"] = &platform, platform
			}
			if flags.Changed("guest-os-type") {
				if len(utf16.Encode([]rune(guestOS))) > 255 {
					return output.Failure(output.Usage, "Guest OS type is too long.")
				}
				update.GuestOsType, requested["guestOsType"] = &guestOS, guestOS
			}
			if flags.Changed("default-l3-network") {
				if flags.Changed("default-port-group") || strings.TrimSpace(legacyDefaultGroup) == "" ||
					*exact && !management.IsUUID(legacyDefaultGroup) || flags.Changed("vswitch") && !management.IsUUID(parentSwitch) {
					return output.Failure(output.Usage, "Specify one default port group selector and an exact vSwitch UUID when supplied.")
				}
			} else if flags.Changed("default-port-group") || flags.Changed("vswitch") {
				if !management.IsUUID(defaultGroup) || !management.IsUUID(parentSwitch) {
					return output.Failure(output.Usage, "Provide exact UUIDs for both --default-port-group and --vswitch.")
				}
				update.DefaultL3NetworkUuid, requested["defaultL3NetworkUuid"] = &defaultGroup, defaultGroup
			}
			if len(requested) == 0 && legacyDefaultGroup == "" && update.Name == "" && update.Description == nil {
				return output.Failure(output.Usage, "Specify at least one VM property to update. See the command's --help.")
			}
		}
		columns, err := selectColumns(*fields, vmColumns)
		if err != nil {
			return err
		}
		if err := o.requireConfirmation(cmd, "VM "+operation, *dryRun, *yes); err != nil {
			return err
		}
		name, entry, err := o.selected()
		if err != nil {
			return err
		}
		client, err := management.NewInventoryClient(entry, *dryRun)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(cmd.Context(), *timeout)
		defer cancel()
		vm, err := client.Resolve(ctx, management.Instances, args[0], *exact)
		if err != nil {
			return err
		}
		id, state := vm.Text("uuid"), vm.Text("state")
		if state == "" {
			return output.Failure(output.API, "The VM response omitted its state.")
		}
		root := vm.Text("rootVolumeUuid")
		if hasConfirmation && (!strings.EqualFold(state, confirmedState) || !strings.EqualFold(root, confirmedRoot)) {
			return output.Failure(output.Conflict, "The VM state or root volume changed after PowerShell resolved the confirmation target.")
		}
		if update := actionOptions.Update; update.CpuNum != nil || update.MemorySize != nil || update.ReservedMemorySize != nil {
			if err := validateVMUpdateSizing(vm, update); err != nil {
				return err
			}
		}
		if (len(requested) > 0 || legacyDefaultGroup != "") && !editableVMState(state) {
			return output.Failure(output.Conflict, "VM update requires a Running, Stopped, or Paused VM.")
		}
		if legacyDefaultGroup != "" {
			target, err := resolveL3SettingTarget(ctx, client, legacyDefaultGroup, parentSwitch, true)
			if err != nil {
				return err
			}
			defaultL3 = &target
			defaultGroup, parentSwitch = target.row.Text("uuid"), target.row.Text("vSwitchUuid")
			if target.backingType != "" && !strings.EqualFold(vm.Text("zoneUuid"), target.row.Text("zoneUuid")) {
				return output.Failure(output.Conflict, "The VM and default basic L3 must share a verified Zone.")
			}
			if err := requireVMPortGroupNIC(ctx, client, id, defaultGroup); err != nil {
				return err
			}
			actionOptions.Update.DefaultL3NetworkUuid, requested["defaultL3NetworkUuid"] = &defaultGroup, defaultGroup
		} else if defaultGroup != "" {
			if err := verifyAttachedPortGroup(ctx, client, id, defaultGroup, parentSwitch); err != nil {
				return err
			}
		}
		verifyDefault := func() error {
			if defaultL3 == nil {
				return verifyAttachedPortGroup(ctx, client, id, defaultGroup, parentSwitch)
			}
			if _, err := defaultL3.readback(ctx, client); err != nil {
				return err
			}
			return requireVMPortGroupNIC(ctx, client, id, defaultGroup)
		}
		item := vmActionItem{UUID: id, Status: "skipped"}
		summary := fmt.Sprintf("VM %s in context %q is %q. %s skipped.", id, name, state, label)
		switch {
		case *dryRun:
			summary = fmt.Sprintf("Dry run for VM %s in context %q. Current state %q.", id, name, state)
			if len(requested) > 0 {
				item.Requested = requested
				for _, property := range []struct{ key, label, format string }{
					{"cpuNum", "vCPUs", "%d"}, {"memorySize", "memory (bytes)", "%d"}, {"reservedMemorySize", "reserved memory (bytes)", "%d"},
					{"platform", "platform", "%q"}, {"guestOsType", "guest OS type", "%q"},
					{"defaultL3NetworkUuid", "default L3 network UUID", "%s"},
				} {
					if value, set := requested[property.key]; set {
						summary += " Requested " + property.label + " = " + fmt.Sprintf(property.format, value) + "."
					}
				}
			}
		case strings.EqualFold(state, initialState) || operation == "update" && editableVMState(state):
			if !*yes {
				prompt := label
				if defaultGroup != "" {
					prompt = fmt.Sprintf("Set default port group %s on vSwitch %s for", defaultGroup, parentSwitch)
					if defaultL3 != nil && defaultL3.backingType != "" {
						prompt = "Set default " + defaultL3.description() + " for"
					}
				}
				confirmed, err := confirmVMAction(ctx, cmd, prompt, name, id)
				if err != nil {
					return err
				}
				if !confirmed {
					return o.printVMAction(cmd, operation, item, label+" canceled.", columns)
				}
				if legacyDefaultGroup != "" {
					if err := verifyDefault(); err != nil {
						return err
					}
				}
			}
			if err := contextFailure(ctx); err != nil {
				return err
			}
			switch operation {
			case "delete", "expunge", "recover":
				current, err := client.Get(ctx, management.Instances, id)
				if err != nil {
					return err
				}
				if !strings.EqualFold(current.Text("state"), state) ||
					(root != "" || hasConfirmation) && !strings.EqualFold(current.Text("rootVolumeUuid"), root) {
					return output.Failure(output.Conflict, "The VM state or root volume changed before submission.")
				}
				if operation == "recover" {
					actionOptions.RecoveryRootUUID = root
				}
			}
			outcome, err := client.RunVMAction(ctx, id, operation, actionOptions)
			if err == nil && defaultGroup != "" {
				if bindingErr := verifyDefault(); bindingErr != nil {
					outcome.Unknown = true
					err = &output.Error{
						Code: output.Describe(bindingErr).Code, Phase: "resource",
						Message: "VM update outcome is unknown. Read back the default L3 and NIC binding in the selected context before retrying.",
					}
				}
			}
			return o.reportVMAction(cmd, operation, label, name, item, columns, outcome, err)
		case operation == "update":
			return output.Failure(output.Conflict, "VM metadata update requires a Running, Stopped, or Paused VM.")
		case operation != "start" && !strings.EqualFold(state, completedState):
			return output.Failure(output.Conflict, fmt.Sprintf("VM state %q does not allow %s. Expected %q.", state, operation, initialState))
		}
		return o.printVMAction(cmd, operation, item, summary, columns)
	}
	return cmd
}

var vmPlatforms = []string{"Linux", "Windows", "Other", "Paravirtualization", "WindowsVirtio"}

func verifyAttachedPortGroup(ctx context.Context, client *management.InventoryClient, vmID, groupID, switchID string) error {
	if _, err := readVerifiedPortGroup(ctx, client, groupID, switchID); err != nil {
		return err
	}
	return requireVMPortGroupNIC(ctx, client, vmID, groupID)
}

func requireVMPortGroupNIC(ctx context.Context, client *management.InventoryClient, vmID, groupID string) error {
	nics, err := portGroupNICs(ctx, client, vmID, groupID)
	if err != nil {
		return err
	}
	if len(nics) == 0 {
		return output.Failure(output.Conflict, "The VM has no NIC on the selected default L3 network.")
	}
	return nil
}

func validateVMUpdateSizing(vm management.Inventory, update param.UpdateVmInstanceParamDetail) error {
	state := vm.Text("state")
	running := strings.EqualFold(state, "Running")
	if update.CpuNum != nil || update.MemorySize != nil {
		if !running && !strings.EqualFold(state, "Stopped") {
			return output.Failure(output.Conflict, "CPU or memory update requires a Running or Stopped VM.")
		}
	}

	if running && update.CpuNum != nil {
		currentCPU, known := vm["cpuNum"].(int64)
		if !known || currentCPU <= 0 {
			return output.Failure(output.API, "The VM response omitted a valid CPU count.")
		}
		if int64(*update.CpuNum) < currentCPU {
			return output.Failure(output.Conflict, "CPU count cannot decrease while the VM is Running.")
		}
	}

	memory, known := vm["memorySize"].(int64)
	checkCurrentMemory := running && update.MemorySize != nil || update.MemorySize == nil && update.ReservedMemorySize != nil
	if checkCurrentMemory && (!known || memory <= 0) {
		return output.Failure(output.API, "The VM response omitted a valid memory size.")
	}
	if update.MemorySize != nil {
		if running && *update.MemorySize < memory {
			return output.Failure(output.Conflict, "Memory cannot decrease while the VM is Running.")
		}
		memory = *update.MemorySize
	}
	if update.ReservedMemorySize != nil {
		if *update.ReservedMemorySize > memory {
			return output.Failure(output.Usage, "Reserved memory cannot exceed the VM memory size.")
		}
	} else if reserved, ok := vm["reservedMemorySize"].(int64); update.MemorySize != nil && ok && reserved > memory {
		return output.Failure(output.Usage, "Requested memory is below the current reservation. Provide a lower --reserved-memory value.")
	}
	return nil
}

func (o *options) updateCommand() *cobra.Command {
	return o.instanceActionGroup("update", "Update resource properties", "Update", "", "")
}

func (o *options) instanceActionGroup(operation, short, label, initialState, completedState string) *cobra.Command {
	root := &cobra.Command{Use: operation, Short: short}
	command := o.vmActionCommand(operation, label, initialState, completedState)
	command.Use = "instance <name-or-uuid>"
	root.AddCommand(command)
	if operation == "delete" {
		addResourceMutationFlags(root)
		root.AddCommand(o.dataVolumeAction("delete", false), o.snapshotAction("delete"), o.snapshotAction("delete-group"),
			o.backupCommand("delete-volume-backup"), o.backupCommand("delete-vm-backup"),
			o.portGroupResourceCommand("delete", false), o.portGroupResourceCommand("delete", true), o.ipRangeCommand(true, false))
		o.addNetworkServiceResources(root, operation)
		o.addLoadBalancerResources(root, operation)
		o.addIdentityResources(root, operation)
		o.addTopologyResources(root, operation)
		root.AddCommand(o.vSwitchAction(operation, false))
		root.AddCommand(o.imageMutation(operation))
		root.AddCommand(o.changeStorageCommand(primaryStorage, operation), o.changeStorageCommand(backupStorage, operation))
		root.AddCommand(o.changeHostCommand(operation), o.deleteAlarmCommand())
	}
	if operation == "update" {
		addActionPreviewFlags(root)
		root.AddCommand(o.portGroupResourceCommand("update", false), o.portGroupResourceCommand("update", true), o.vSwitchAction(operation, false))
		root.AddCommand(o.imageMutation(operation))
		root.AddCommand(o.changeStorageCommand(primaryStorage, operation), o.changeStorageCommand(backupStorage, operation))
		root.AddCommand(o.changeHostCommand(operation))
		root.AddCommand(o.updateStorageMetadataCommand("disk-offering", management.DiskOfferings),
			o.updateStorageMetadataCommand("instance-offering", management.InstanceOfferings),
			o.updateStorageMetadataCommand("volume", management.Volumes))
		o.addNetworkServiceResources(root, operation)
		o.addIdentityResources(root, operation)
		o.addTopologyResources(root, operation)
	}
	if operation == "expunge" {
		addResourceMutationFlags(root)
		root.AddCommand(o.dataVolumeAction("expunge", false), o.imageMutation(operation))
	}
	return root
}

func editableVMState(state string) bool {
	switch strings.ToLower(state) {
	case "running", "stopped", "paused":
		return true
	default:
		return false
	}
}

func (o *options) requireConfirmation(cmd *cobra.Command, operation string, dryRun, yes bool) error {
	if dryRun || yes {
		return nil
	}
	in, ok := cmd.InOrStdin().(*os.File)
	if !ok || !term.IsTerminal(int(in.Fd())) || o.errorFormat == "json" {
		return output.Failure(output.Usage, "Non-interactive "+operation+" requires --yes or --dry-run.")
	}
	return nil
}

func confirmVMAction(ctx context.Context, cmd *cobra.Command, label, contextName, id string) (bool, error) {
	return confirmResourceAction(ctx, cmd, label+" VM", contextName, id)
}

func confirmResourceAction(ctx context.Context, cmd *cobra.Command, label, contextName, id string) (bool, error) {
	if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "%s %s in context %q? [y/N]: ", label, id, contextName); err != nil {
		return false, output.Failure(output.Write, "Unable to write the confirmation prompt.")
	}
	answer := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
		answer <- strings.ToLower(strings.TrimSpace(line))
	}()
	select {
	case <-ctx.Done():
		return false, contextFailure(ctx)
	case choice := <-answer:
		return choice == "yes" || choice == "y", nil
	}
}

func (o *options) reportVMAction(cmd *cobra.Command, operation, label, contextName string, item vmActionItem, fields []string, outcome management.MutationOutcome, err error) error {
	if err != nil {
		item.Status = "failed"
		diagnostic := output.Describe(err)
		item.Error = &diagnostic
		if outcome.Unknown {
			item.Outcome = "unknown"
		}
		if o.format == "json" || o.format == "yaml" {
			if printErr := o.printVMAction(cmd, operation, item, "", fields); printErr != nil {
				return printErr
			}
		}
		return err
	}
	item.Status, item.Inventory = "succeeded", outcome.Inventory
	summary := fmt.Sprintf("%s operation succeeded for VM %s in context %q.", label, item.UUID, contextName)
	if operation != "delete" && operation != "expunge" {
		summary += " Use wait instance to verify its state."
	}
	return o.printVMAction(cmd, operation, item, summary, fields)
}

func (o *options) printVMAction(cmd *cobra.Command, operation string, item vmActionItem, summary string, fields []string) error {
	data := map[string]any{"operation": operation, "items": []vmActionItem{item}}
	return o.print(cmd, data, func(w io.Writer) error {
		if o.format == "name" {
			_, err := fmt.Fprintln(w, item.UUID)
			return err
		}
		if _, err := fmt.Fprintln(w, summary); err != nil {
			return err
		}
		if item.Inventory == nil {
			return nil
		}
		row, err := listRow(item.Inventory, management.Instances)
		if err != nil {
			return err
		}
		return printRows(w, fields, []management.Inventory{row})
	})
}

type observation struct {
	ResourceType string `json:"resourceType" yaml:"resourceType"`
	UUID         string `json:"uuid" yaml:"uuid"`
	Name         string `json:"name,omitempty" yaml:"name,omitempty"`
	State        string `json:"state,omitempty" yaml:"state,omitempty"`
	Status       string `json:"status,omitempty" yaml:"status,omitempty"`
}

func (o *options) waitCommand() *cobra.Command {
	root := &cobra.Command{Use: "wait", Short: "Wait for a resource state"}
	root.AddCommand(
		o.waitResource("instance", management.Instances, "VM", ""),
		o.waitResource("image", management.Images, "image", ""),
		o.waitResource("volume", management.Volumes, "volume", ""),
		o.waitResource("long-job", management.LongJobs, "background job", "Succeeded"),
	)
	return root
}

func (o *options) waitResource(kind, resource, label, defaultState string) *cobra.Command {
	cmd := &cobra.Command{Use: kind + " <name-or-uuid>", Short: "Wait for a " + label + " state", Args: cobra.ExactArgs(1)}
	if resource == management.LongJobs {
		cmd.Aliases = []string{"job", "longjob"}
	}
	flags := cmd.Flags()
	targetHelp := "Required state or status"
	if resource == management.Instances || resource == management.LongJobs {
		targetHelp = "Required state"
	}
	target := flags.String("for", defaultState, targetHelp)
	timeout := flags.Duration("timeout", 10*time.Minute, "Maximum time for lookup and polling")
	interval := flags.Duration("interval", 5*time.Second, "Polling interval")
	exact := flags.Bool("uuid-only", false, "Require an exact UUID")
	progress := flags.Bool("progress", false, "Print state changes to stderr")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		state := strings.TrimSpace(*target)
		if state == "" || *timeout <= 0 || *interval <= 0 {
			return output.Failure(output.Usage, "Wait requires --for and positive timeout and interval values.")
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
		row, err := client.Resolve(ctx, resource, args[0], *exact)
		if err != nil {
			return waitError(err, label)
		}
		id := row.Text("uuid")
		previous := ""
		for {
			value := observation{kind, id, row.Text("name"), row.Text("state"), row.Text("status")}
			actual := value.State
			acceptStatus := resource == management.Images || resource == management.Volumes
			if acceptStatus && (actual == "" || strings.EqualFold(state, value.Status)) {
				actual = value.Status
			}
			if actual == "" {
				return output.Failure(output.API, "The "+label+" response omitted its state.")
			}
			if *progress && actual != previous {
				if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "%s/%s: state=%q\n", kind, id, actual); err != nil {
					return output.Failure(output.Write, "Unable to write wait progress.")
				}
			}
			if strings.EqualFold(actual, state) {
				return o.print(cmd, value, func(w io.Writer) error {
					_, err := fmt.Fprintf(w, "%s/%s reached %q.\n", kind, id, actual)
					return err
				})
			}
			if resource == management.Instances && strings.EqualFold(actual, "Destroyed") {
				return output.Failure(output.Conflict, "The VM reached Destroyed before the requested state.")
			}
			if resource == management.LongJobs && terminalLongJob(actual) {
				if o.format == "json" || o.format == "yaml" {
					if err := o.print(cmd, value, nil); err != nil {
						return err
					}
				}
				return waitError(output.Failure(output.Conflict, "The background job reached "+actual+" before the requested state."), label)
			}
			previous = actual
			timer := time.NewTimer(*interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return waitError(contextFailure(ctx), label)
			case <-timer.C:
			}
			row, err = client.Get(ctx, resource, id)
			if err != nil {
				return waitError(err, label)
			}
		}
	}
	return cmd
}

func terminalLongJob(state string) bool {
	switch strings.ToLower(state) {
	case "succeeded", "failed", "canceled":
		return true
	default:
		return false
	}
}

func contextFailure(ctx context.Context) error {
	switch ctx.Err() {
	case context.DeadlineExceeded:
		return output.Failure(output.Timeout, "The request exceeded its deadline.")
	case context.Canceled:
		return output.Failure(output.Canceled, "The request was canceled.")
	}
	return nil
}

func waitError(err error, label string) error {
	value := output.Describe(err)
	if value.Code == output.Timeout {
		value.Message = "Timed out waiting for the " + label + " to reach the requested state."
	}
	return &output.Error{Code: value.Code, Message: value.Message, Phase: "resource"}
}
