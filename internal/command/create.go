package command

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

func (o *options) createCommand() *cobra.Command {
	root := &cobra.Command{Use: "create", Short: "Create resources"}
	addResourceMutationFlags(root)
	cmd := &cobra.Command{
		Use:         "instance [name]",
		Short:       "Create one VM with an exact UUID",
		Args:        cobra.MaximumNArgs(1),
		Annotations: map[string]string{"vm-action": "create"},
	}
	flags := cmd.Flags()
	var input vmCreationSpec
	file := flags.StringP("file", "f", "", "YAML or JSON VM specification")
	flags.StringVar(&input.ID, "resource-uuid", "", "Exact UUID for the new VM")
	flags.StringVar(&input.Image, "image", "", "Image name or UUID")
	flags.StringVar(&input.Offering, "instance-offering", "", "Compute offering name or UUID")
	input.CPU = flags.Int("cpu", 0, "Number of vCPUs for explicit sizing")
	input.Memory = flags.String("memory", "", "Memory in bytes or binary units, for example 2GiB")
	input.RootSize = flags.String("root-disk-size", "", "Root disk capacity in bytes or binary units, for example 20GiB")
	flags.StringVar(&input.RootOffering, "root-disk-offering", "", "Exact root disk offering UUID")
	flags.StringSliceVar(&input.DataSizes, "data-disk-size", nil, "Data disk sizes in bytes or binary units (repeatable)")
	flags.StringSliceVar(&input.DataOfferings, "data-disk-offering", nil, "Exact data disk offering UUIDs (repeatable)")
	flags.StringSliceVar(&input.DataTemplates, "data-disk-template", nil, "Exact data volume template UUIDs (repeatable)")
	flags.StringSliceVar(&input.PortGroups, "port-group", nil, "Native port group names or UUIDs")
	legacyGroups := flags.StringSlice("l3-network", nil, "Basic L3 or native port group names or UUIDs")
	flags.StringVar(&input.DefaultPortGroup, "default-port-group", "", "Default from the requested native port groups")
	legacyDefault := flags.String("default-l3-network", "", "Default from the requested L3 networks")
	flags.BoolVar(&input.NoNetwork, "no-network", false, "Create without a network adapter")
	flags.StringVar(&input.Zone, "zone", "", "Destination Zone name or UUID")
	flags.StringVar(&input.Cluster, "cluster", "", "Destination cluster name or UUID")
	flags.StringVar(&input.Host, "host", "", "Destination host name or UUID")
	flags.StringVar(&input.PrimaryStorage, "primary-storage", "", "Root primary storage name or UUID")
	input.Description = flags.StringP("description", "d", "", "VM description")
	flags.StringVar(&input.Strategy, "strategy", "InstantStart", "VM creation strategy (InstantStart or CreateStopped)")
	flags.StringVar(&input.Type, "type", "", "VM type (UserVm or ApplianceVm)")
	flags.StringSliceVar(&input.Tags, "tag", nil, "Existing tag UUIDs")
	flags.StringSliceVar(&input.SystemTags, "system-tag", nil, "VM system tags")
	flags.StringSliceVar(&input.UserTags, "user-tag", nil, "VM user tags")
	timeout := flags.Duration("request-timeout", 2*time.Minute, "Deadline for lookup, creation and API job polling")
	exact := flags.Bool("uuid-only", false, "Use exact UUIDs with a fixed JSON creation result")
	dryRun := flags.Bool("dry-run", false, "Preview one creation without sending a write request")
	yes := flags.BoolP("yes", "y", false, "Confirm VM creation")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		if *timeout <= 0 || flags.Changed("file") && *file == "" {
			return output.Failure(output.Usage, "Specify a valid file path and positive request timeout.")
		}
		if err := o.requireExactCreation(*exact, *dryRun, *yes); err != nil {
			return err
		}
		var spec vmCreationSpec
		if *file != "" {
			var err error
			spec, err = readVMCreationSpec(*file)
			if err != nil {
				return err
			}
		}
		spec.applyFlags(cmd, input)
		useL3Networks := spec.L3Networks != nil && !flags.Changed("port-group")
		useDefaultL3 := spec.DefaultL3Network != "" && !flags.Changed("default-port-group")
		if flags.Changed("l3-network") {
			if flags.Changed("port-group") {
				return output.Failure(output.Usage, "Choose one of --port-group and --l3-network.")
			}
			spec.PortGroups = *legacyGroups
			useL3Networks = true
		}
		if flags.Changed("default-l3-network") {
			if flags.Changed("default-port-group") {
				return output.Failure(output.Usage, "Choose one of --default-port-group and --default-l3-network.")
			}
			spec.DefaultPortGroup = *legacyDefault
			useDefaultL3 = true
		}
		if len(args) != 0 {
			spec.Name = args[0]
		}
		if *exact && (!management.IsUUID(spec.ID) || spec.Strategy == "") {
			return output.Failure(output.Usage, "Exact UUID mode requires a supplied resource UUID and an explicit creation strategy.")
		}
		if spec.Strategy == "" && !flags.Changed("strategy") {
			spec.Strategy = input.Strategy
		}
		if spec.ID == "" && *file != "" && !flags.Changed("resource-uuid") {
			var err error
			spec.ID, err = newResourceUUID()
			if err != nil {
				return err
			}
		}
		if strings.TrimSpace(spec.Name) == "" {
			return output.Failure(output.Usage, "Specify a VM name as an argument or in the file.")
		}
		if !management.IsUUID(spec.ID) || !validVMCreationSelector(spec.Image, *exact) ||
			(spec.Offering != "" || flags.Changed("instance-offering")) && !validVMCreationSelector(spec.Offering, *exact) {
			return output.Failure(output.Usage, "Provide a new VM UUID and valid selectors for --image and any --instance-offering.")
		}
		cpuSet, memorySet := spec.CPU != nil, spec.Memory != nil
		if spec.Offering == "" && (!cpuSet || !memorySet) {
			return output.Failure(output.Usage, "Provide --instance-offering or both --cpu and --memory.")
		}
		if cpuSet && (*spec.CPU <= 0 || *spec.CPU > math.MaxInt32) {
			return output.Failure(output.Usage, "CPU count must be a positive 32-bit integer.")
		}
		var memoryBytes, rootBytes int64
		if memorySet {
			var err error
			memoryBytes, err = parseVolumeSize(*spec.Memory)
			if err != nil {
				return output.Failure(output.Usage, "Expected a positive memory size in bytes or with an integer binary suffix.")
			}
		}
		if spec.RootSize != nil {
			var err error
			rootBytes, err = parseVolumeSize(*spec.RootSize)
			if err != nil {
				return err
			}
		}
		if (spec.RootOffering != "" || flags.Changed("root-disk-offering")) && !management.IsUUID(spec.RootOffering) {
			return output.Failure(output.Usage, "Expected an exact root disk offering UUID.")
		}
		if flags.Changed("data-disk-offering") && len(spec.DataOfferings) == 0 || flags.Changed("data-disk-size") && len(spec.DataSizes) == 0 {
			return output.Failure(output.Usage, "Expected a data disk size or offering UUID for each selected option.")
		}
		for _, id := range spec.DataOfferings {
			if !management.IsUUID(id) {
				return output.Failure(output.Usage, "Expected exact data disk offering UUIDs.")
			}
		}
		if flags.Changed("data-disk-template") && len(spec.DataTemplates) == 0 {
			return output.Failure(output.Usage, "Provide at least one data volume template UUID.")
		}
		for _, id := range spec.DataTemplates {
			if !management.IsUUID(id) {
				return output.Failure(output.Usage, "Expected exact data volume template UUIDs.")
			}
		}
		dataBytes := make([]int64, 0, len(spec.DataSizes))
		for _, size := range spec.DataSizes {
			bytes, err := parseVolumeSize(size)
			if err != nil {
				return err
			}
			dataBytes = append(dataBytes, bytes)
		}
		switch {
		case spec.NoNetwork && (len(spec.PortGroups) != 0 || spec.DefaultPortGroup != "" || flags.Changed("port-group") ||
			flags.Changed("default-port-group") || flags.Changed("l3-network") || flags.Changed("default-l3-network")):
			return output.Failure(output.Usage, "Choose either --no-network or native port groups.")
		case spec.NoNetwork && (spec.Cluster == "" && spec.Host == "" || spec.PrimaryStorage == ""):
			return output.Failure(output.Usage, "--no-network requires --primary-storage and either --cluster or --host.")
		case !spec.NoNetwork && len(spec.PortGroups) == 0:
			return output.Failure(output.Usage, "Provide at least one --port-group UUID or select --no-network.")
		}
		if spec.Strategy != "InstantStart" && spec.Strategy != "CreateStopped" {
			return output.Failure(output.Usage, "Expected --strategy InstantStart or CreateStopped.")
		}
		seen := make(map[string]bool, len(spec.PortGroups))
		allGroupsExact := true
		for _, group := range spec.PortGroups {
			key := group
			if management.IsUUID(group) {
				key = strings.ToLower(group)
			} else {
				allGroupsExact = false
			}
			if !validVMCreationSelector(group, *exact) || seen[key] {
				return output.Failure(output.Usage, "Provide valid and distinct port group selectors.")
			}
			seen[key] = true
		}
		for _, selector := range []struct{ flag, id string }{
			{"zone", spec.Zone}, {"cluster", spec.Cluster}, {"host", spec.Host}, {"primary-storage", spec.PrimaryStorage},
		} {
			if (selector.id != "" || flags.Changed(selector.flag)) && !validVMCreationSelector(selector.id, *exact) {
				return output.Failure(output.Usage, "Invalid resource selector for --"+selector.flag+".")
			}
		}
		if (spec.DefaultPortGroup != "" || flags.Changed("default-port-group") || flags.Changed("default-l3-network")) &&
			(!validVMCreationSelector(spec.DefaultPortGroup, *exact) ||
				allGroupsExact && management.IsUUID(spec.DefaultPortGroup) && !seen[strings.ToLower(spec.DefaultPortGroup)]) {
			return output.Failure(output.Usage, "--default-port-group must identify one of the requested port groups.")
		}
		if (spec.Type != "" || flags.Changed("type")) && spec.Type != "UserVm" && spec.Type != "ApplianceVm" {
			return output.Failure(output.Usage, "Expected VM type UserVm or ApplianceVm.")
		}
		for _, tag := range spec.Tags {
			if !management.IsUUID(tag) {
				return output.Failure(output.Usage, "Use exact UUIDs for existing tags.")
			}
		}
		for _, tags := range [][]string{spec.SystemTags, spec.UserTags, spec.RootVolumeTags, spec.DataVolumeTags} {
			for _, tag := range tags {
				if strings.TrimSpace(tag) == "" {
					return output.Failure(output.Usage, "A VM or disk tag cannot be blank.")
				}
			}
		}
		if len(spec.DataVolumeTags) != 0 && len(spec.DataOfferings)+len(spec.DataSizes)+len(spec.DataTemplates) == 0 {
			return output.Failure(output.Usage, "Data volume system tags require at least one data disk.")
		}
		if err := o.requireConfirmation(cmd, "VM create", *dryRun, *yes); err != nil {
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
		if _, err := client.Get(ctx, management.Instances, spec.ID); err == nil {
			return output.Failure(output.Conflict, "A VM already uses the requested UUID. Read it back before retrying.")
		} else if output.Describe(err).Code != output.NotFound {
			return err
		}
		namedSelectors, err := spec.resolveNames(ctx, client, useL3Networks, useDefaultL3)
		if err != nil {
			return err
		}
		selectedImage, err := client.Get(ctx, management.Images, spec.Image)
		if err != nil {
			return err
		}
		request := param.CreateVmInstanceParam{
			BaseParam: param.BaseParam{SystemTags: spec.SystemTags, UserTags: spec.UserTags},
			Params: param.CreateVmInstanceParamDetail{
				Name: spec.Name, ResourceUuid: &spec.ID, ImageUuid: &spec.Image, Strategy: &spec.Strategy,
				Type: pointerIfSet(spec.Type), Description: spec.Description, TagUuids: spec.Tags,
			},
		}
		disks, err := planVMCreationDisks(ctx, client, selectedImage,
			vmCreationDisk{size: rootBytes, offering: spec.RootOffering}, spec.DataOfferings, dataBytes, spec.DataTemplates)
		if err != nil {
			return err
		}
		if disks.root.offering != "" || len(disks.data) != 0 || len(spec.RootVolumeTags) != 0 {
			request.Params.DiskAOs = disks.nativeDisks()
			request.Params.DiskAOs[0].SystemTags = spec.RootVolumeTags
			for i := 1; i < len(request.Params.DiskAOs); i++ {
				request.Params.DiskAOs[i].SystemTags = spec.DataVolumeTags
			}
		} else if rootBytes != 0 {
			request.Params.RootDiskSize = &rootBytes
		}
		var expectedCPU int64
		if cpuSet {
			expectedCPU = int64(*spec.CPU)
		}
		expectedMemory := memoryBytes
		if spec.Offering != "" {
			selected, err := client.Get(ctx, management.InstanceOfferings, spec.Offering)
			if err != nil {
				return err
			}
			request.Params.InstanceOfferingUuid = &spec.Offering
			if cpuSet || memorySet {
				// The service uses the selected offering's CPU and memory over explicit values.
				expectedCPU, _ = selected["cpuNum"].(int64)
				expectedMemory, _ = selected["memorySize"].(int64)
				if expectedCPU <= 0 || expectedMemory <= 0 {
					return output.Failure(output.API, "The compute offering does not report CPU and memory capacity.")
				}
			}
		}
		if cpuSet {
			request.Params.CpuNum = spec.CPU
		}
		if memorySet {
			request.Params.MemorySize = &memoryBytes
		}
		placement, err := planVMCreationPlacement(ctx, client, vmCreationPlacement{zone: spec.Zone, cluster: spec.Cluster, host: spec.Host, storage: spec.PrimaryStorage})
		if err != nil {
			return err
		}
		request.Params.ZoneUuid = pointerIfSet(spec.Zone)
		request.Params.ClusterUuid = pointerIfSet(placement.cluster)
		request.Params.HostUuid = pointerIfSet(placement.host)
		request.Params.PrimaryStorageUuidForRootVolume = pointerIfSet(placement.storage)
		var basicNetworks []l3SettingTarget
		verifyDefaultL3 := spec.DefaultPortGroup
		if !spec.NoNetwork {
			resolvedGroups, basics, err := resolveVMCreationNetworks(ctx, client, spec.PortGroups, &placement, useL3Networks)
			if err != nil {
				return err
			}
			basicNetworks = basics
			if len(basicNetworks) != 0 {
				request.Params.ZoneUuid = pointerIfSet(placement.zone)
			}
			request.Params.L3NetworkUuids = resolvedGroups
			if spec.DefaultPortGroup != "" {
				index := slices.IndexFunc(resolvedGroups, func(id string) bool { return strings.EqualFold(id, spec.DefaultPortGroup) })
				if index < 0 {
					return output.Failure(output.Conflict, "The selected default network did not resolve within the requested networks.")
				}
				if !useDefaultL3 && slices.ContainsFunc(basicNetworks, func(target l3SettingTarget) bool {
					return strings.EqualFold(target.row.Text("uuid"), resolvedGroups[index])
				}) {
					return output.Failure(output.Usage, "--default-port-group requires a native port group. Use --default-l3-network for a basic L3.")
				}
				request.Params.DefaultL3NetworkUuid = &resolvedGroups[index]
			} else if len(resolvedGroups) > 1 {
				request.Params.DefaultL3NetworkUuid = &resolvedGroups[0]
			}
			if len(basicNetworks) != 0 && verifyDefaultL3 == "" {
				verifyDefaultL3 = resolvedGroups[0]
			}
		}
		item := vmActionItem{UUID: spec.ID, Status: "skipped"}
		columns, _ := selectColumns(nil, vmColumns)
		checkSizing := expectedCPU != 0 || disks.root.size != 0 || len(disks.data) != 0
		checkPlacement := placement != (vmCreationPlacement{}) || spec.DefaultPortGroup != ""
		if *dryRun {
			summary := fmt.Sprintf("Dry run for new VM %s in context %q using strategy %s.", spec.ID, name, spec.Strategy)
			if !*exact && (checkSizing || checkPlacement || *file != "" || spec.Type != "" || namedSelectors) {
				item.Inventory = management.Inventory{"uuid": spec.ID, "name": spec.Name}
				if namedSelectors {
					item.Inventory["imageUuid"] = spec.Image
					if spec.Offering != "" {
						item.Inventory["instanceOfferingUuid"] = spec.Offering
					}
					if len(spec.PortGroups) != 0 {
						item.Inventory["l3NetworkUuids"] = request.Params.L3NetworkUuids
					}
					summary += fmt.Sprintf(" Image %s.", spec.Image)
					if spec.Offering != "" {
						summary += fmt.Sprintf(" Compute offering %s.", spec.Offering)
					}
					if len(request.Params.L3NetworkUuids) != 0 {
						summary += fmt.Sprintf(" Port groups %v.", request.Params.L3NetworkUuids)
					}
				}
				if len(basicNetworks) != 0 {
					item.Inventory["l3NetworkUuids"] = request.Params.L3NetworkUuids
					item.Inventory["defaultL3NetworkUuid"] = verifyDefaultL3
				}
				if spec.Type != "" {
					item.Inventory["type"] = spec.Type
				}
				for _, location := range []struct{ field, label, id string }{
					{"zoneUuid", "Zone", placement.zone}, {"clusterUuid", "cluster", placement.cluster},
					{"hostUuid", "host", placement.host}, {"primaryStorageUuidForRootVolume", "root storage", placement.storage},
					{"defaultL3NetworkUuid", "default port group", spec.DefaultPortGroup},
				} {
					if location.id != "" {
						item.Inventory[location.field] = location.id
						summary += fmt.Sprintf(" %s %s.", location.label, location.id)
					}
				}
				if expectedCPU != 0 {
					item.Inventory["cpuNum"], item.Inventory["memorySize"] = expectedCPU, expectedMemory
					summary += fmt.Sprintf(" Effective size is %d vCPU and %d bytes of memory.", expectedCPU, expectedMemory)
				}
				if disks.root.size != 0 {
					item.Inventory["rootDiskSize"] = disks.root.size
					summary += fmt.Sprintf(" Root disk size is %d bytes.", disks.root.size)
				}
				if len(disks.data) != 0 {
					sizes := make([]int64, 0, len(disks.data))
					for _, disk := range disks.data {
						sizes = append(sizes, disk.size)
					}
					item.Inventory["dataDiskSizes"] = sizes
					summary += fmt.Sprintf(" Data disk sizes in bytes are %v.", sizes)
				}
				if len(spec.DataTemplates) != 0 {
					item.Inventory["dataDiskTemplates"] = spec.DataTemplates
					summary += fmt.Sprintf(" Data volume templates %v.", spec.DataTemplates)
				}
			}
			return o.printVMAction(cmd, "create", item, summary, columns)
		}
		if !*yes {
			confirmed, err := confirmVMAction(ctx, cmd, "Create", name, spec.ID)
			if err != nil {
				return err
			}
			if !confirmed {
				return o.printVMAction(cmd, "create", item, "Creation canceled.", columns)
			}
			if err := placement.recheckBasicNetworks(ctx, client, basicNetworks); err != nil {
				return err
			}
		}
		if err := contextFailure(ctx); err != nil {
			return err
		}
		outcome, err := client.CreateVM(ctx, request)
		checkMetadata := *exact || *file != "" || namedSelectors
		if err == nil && (checkSizing || checkPlacement || spec.Type != "" || checkMetadata) {
			var observed management.Inventory
			observed, err = verifyVMCreation(ctx, client, spec.ID, expectedCPU, expectedMemory, disks, placement, verifyDefaultL3)
			if err == nil {
				err = verifyVMBasicNetworks(ctx, client, observed, basicNetworks)
			}
			if err == nil && (spec.Type != "" && observed.Text("type") != spec.Type ||
				checkMetadata && (observed.Text("name") != spec.Name ||
					spec.Description != nil && observed.Text("description") != *spec.Description)) {
				err = output.Failure(output.Conflict, "The created VM differs from the requested metadata.")
			}
			if err == nil && namedSelectors && (!strings.EqualFold(observed.Text("imageUuid"), spec.Image) ||
				spec.Offering != "" && !strings.EqualFold(observed.Text("instanceOfferingUuid"), spec.Offering)) {
				err = output.Failure(output.Conflict, "The created VM does not identify the chosen image or compute offering.")
			}
			if err != nil {
				outcome.Unknown = true
				err = &output.Error{Code: output.Describe(err).Code, Phase: "resource",
					Message: "Could not verify the new VM's requested metadata, size or placement. Read back the same UUID before retrying."}
			} else {
				outcome.Inventory = observed
			}
		}
		return o.reportVMAction(cmd, "create", "Create", name, item, columns, outcome, err)
	}
	root.AddCommand(cmd, o.dataVolumeAction("create", false), o.portGroupResourceCommand("create", false),
		o.portGroupResourceCommand("create", true), o.createVLANNetworkCommand())
	o.addNetworkServiceResources(root, "create")
	o.addLoadBalancerResources(root, "create")
	o.addIdentityResources(root, "create")
	o.addTopologyResources(root, "create")
	root.AddCommand(o.createOfferingCommand("disk-offering", management.DiskOfferings),
		o.createOfferingCommand("instance-offering", management.InstanceOfferings), o.createImageCommand())
	root.AddCommand(o.vSwitchAction("create", false), o.createAlarmCommand())
	return root
}

func (o *options) requireExactCreation(exact, dryRun, yes bool) error {
	if exact && (o.format != "json" || !dryRun && !yes) {
		return output.Failure(output.Usage, "Exact UUID creation requires -o json and either --yes or --dry-run.")
	}
	return nil
}

func verifyVMCreation(ctx context.Context, client *management.InventoryClient, id string, cpu, memory int64, disks vmCreationDisks, placement vmCreationPlacement, defaultGroup string) (management.Inventory, error) {
	vm, err := client.Get(ctx, management.Instances, id)
	if err != nil {
		return nil, err
	}
	if cpu != 0 && (vm["cpuNum"] != cpu || vm["memorySize"] != memory) {
		return nil, output.Failure(output.Conflict, "The VM CPU or memory does not match its requested size.")
	}
	if err := placement.verifyVM(vm); err != nil {
		return nil, err
	}
	if err := verifyVMCreationDisks(ctx, client, vm, disks, placement.storage); err != nil {
		return nil, err
	}
	if defaultGroup != "" {
		if !strings.EqualFold(vm.Text("defaultL3NetworkUuid"), defaultGroup) {
			return nil, output.Failure(output.Conflict, "The VM's default port group differs from the request.")
		}
		nics, err := portGroupNICs(ctx, client, id, defaultGroup)
		if err != nil {
			return nil, err
		}
		if len(nics) == 0 {
			return nil, output.Failure(output.Conflict, "The new VM has no NIC on the requested default port group.")
		}
	}
	return vm, nil
}

func requireUnusedResource(ctx context.Context, client *management.InventoryClient, resource, id string) error {
	_, err := client.Get(ctx, resource, id)
	if err == nil {
		return output.Failure(output.Conflict, "A resource already uses the requested UUID.")
	}
	if output.Describe(err).Code == output.NotFound {
		return nil
	}
	return err
}

func newResourceUUID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", output.Failure(output.General, "Unable to generate a resource UUID.")
	}
	return hex.EncodeToString(raw[:]), nil
}

func resolveVMCreationNetworks(ctx context.Context, client *management.InventoryClient, groups []string, placement *vmCreationPlacement, legacy bool) ([]string, []l3SettingTarget, error) {
	basic := make(map[string]l3SettingTarget)
	if legacy {
		groups = slices.Clone(groups)
		for i, selector := range groups {
			row, err := client.Resolve(ctx, management.L3Networks, selector, false)
			if err != nil {
				return nil, nil, err
			}
			groups[i] = row.Text("uuid")
			switch row.Text("type") {
			case management.BasicL3NetworkType:
				backing, err := readBasicL3Backing(ctx, client, row)
				if err != nil {
					return nil, nil, err
				}
				if err := placement.matchZone(row.Text("zoneUuid")); err != nil {
					return nil, nil, err
				}
				basic[strings.ToLower(row.Text("uuid"))] = l3SettingTarget{row: row, backingType: backing.Text("type")}
			case "portGroup":
			default:
				return nil, nil, output.Failure(output.Conflict, "A requested L3 network type is unsupported for VM creation.")
			}
		}
	}
	parents, selected := make(map[string]management.Inventory), make(map[string]bool)
	resolved := make([]string, 0, len(groups))
	var targets []l3SettingTarget
	for _, selector := range groups {
		key := strings.ToLower(selector)
		if target, ok := basic[key]; ok {
			if selected[key] {
				return nil, nil, output.Failure(output.Usage, "Select distinct L3 networks.")
			}
			if err := placement.verifyBasicNetwork(ctx, client, target.row); err != nil {
				return nil, nil, err
			}
			selected[key] = true
			resolved = append(resolved, target.row.Text("uuid"))
			targets = append(targets, target)
			continue
		}
		portGroup, err := client.Resolve(ctx, management.PortGroups, selector, false)
		if err != nil {
			return nil, nil, err
		}
		id, parent := portGroup.Text("uuid"), portGroup.Text("vSwitchUuid")
		if !management.IsUUID(parent) {
			return nil, nil, output.Failure(output.Conflict, "The selected port group has no verifiable parent vSwitch.")
		}
		if key := strings.ToLower(id); selected[key] {
			return nil, nil, output.Failure(output.Usage, "Port groups must identify distinct networks.")
		} else {
			selected[key] = true
		}
		key = strings.ToLower(parent)
		if parents[key] == nil {
			vSwitch, err := client.Get(ctx, management.VSwitches, parent)
			if err != nil {
				return nil, nil, err
			}
			parents[key] = vSwitch
		}
		if err := placement.verifyNetwork(ctx, client, portGroup, parents[key]); err != nil {
			return nil, nil, err
		}
		resolved = append(resolved, id)
	}
	return resolved, targets, nil
}
