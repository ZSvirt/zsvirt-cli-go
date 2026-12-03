package command

import (
	"context"
	"slices"
	"strings"

	"github.com/terraform-zstack-modules/zsphere-sdk-go/pkg/param"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type vmCreationDisk struct {
	size     int64
	offering string
	template string
}

type vmCreationDisks struct {
	root vmCreationDisk
	data []vmCreationDisk
}

func planVMCreationDisks(ctx context.Context, client *management.InventoryClient, image management.Inventory, root vmCreationDisk,
	dataOfferings []string, dataSizes []int64, dataTemplates []string) (vmCreationDisks, error) {
	plan := vmCreationDisks{root: root}
	offerings := make(map[string]vmCreationDisk)
	readOffering := func(id string) (vmCreationDisk, error) {
		key := strings.ToLower(id)
		if disk, ok := offerings[key]; ok {
			return disk, nil
		}
		row, err := client.Get(ctx, management.DiskOfferings, id)
		if err != nil {
			return vmCreationDisk{}, err
		}
		if row.Text("state") != "Enabled" {
			return vmCreationDisk{}, output.Failure(output.Conflict, "The selected disk offering must be enabled.")
		}
		size, _ := row["diskSize"].(int64)
		if size <= 0 {
			return vmCreationDisk{}, output.Failure(output.API, "The disk offering does not report a usable size.")
		}
		disk := vmCreationDisk{size: size, offering: key}
		offerings[key] = disk
		return disk, nil
	}
	if root.offering != "" {
		disk, err := readOffering(root.offering)
		if err != nil {
			return plan, err
		}
		plan.root = disk
	}
	switch image.Text("mediaType") {
	case "ISO":
		if plan.root.size == 0 {
			return plan, output.Failure(output.Usage, "An ISO image requires --root-disk-size or --root-disk-offering.")
		}
	case "RootVolumeTemplate":
		if plan.root.size != 0 {
			imageSize, _ := image["size"].(int64)
			if imageSize <= 0 {
				return plan, output.Failure(output.API, "The template does not report its root disk capacity.")
			}
			if plan.root.size < imageSize {
				return plan, output.Failure(output.Conflict, "The requested root disk is smaller than the image template.")
			}
		}
	}
	for _, id := range dataOfferings {
		disk, err := readOffering(id)
		if err != nil {
			return plan, err
		}
		plan.data = append(plan.data, disk)
	}
	for _, size := range dataSizes {
		plan.data = append(plan.data, vmCreationDisk{size: size})
	}
	templates := make(map[string]vmCreationDisk, len(dataTemplates))
	for _, id := range dataTemplates {
		key := strings.ToLower(id)
		disk, exists := templates[key]
		if !exists {
			row, err := client.Get(ctx, management.Images, id)
			if err != nil {
				return plan, err
			}
			if row.Text("mediaType") != "DataVolumeTemplate" || row.Text("state") != "Enabled" || row.Text("status") != "Ready" {
				return plan, output.Failure(output.Conflict, "A data disk template must be an enabled, ready data volume template.")
			}
			size, _ := row["size"].(int64)
			if size <= 0 {
				return plan, output.Failure(output.API, "The data volume template does not report a usable size.")
			}
			copies, err := readImageReplicaStates(row)
			if err != nil {
				return plan, err
			}
			ready := false
			for _, status := range copies {
				ready = ready || status == "Ready"
			}
			if !ready {
				return plan, output.Failure(output.Conflict, "The data volume template has no ready backup storage copy.")
			}
			disk = vmCreationDisk{size: size, template: key}
			templates[key] = disk
		}
		plan.data = append(plan.data, disk)
	}
	return plan, nil
}

func (plan vmCreationDisks) nativeDisks() []param.DiskAOParam {
	root := param.DiskAOParam{Boot: true, Size: plan.root.size}
	if plan.root.offering != "" {
		root.DiskOfferingUuid = &plan.root.offering
	}
	disks := []param.DiskAOParam{root}
	for _, disk := range plan.data {
		if disk.template != "" {
			disks = append(disks, param.DiskAOParam{TemplateUuid: &disk.template})
		} else if disk.offering != "" {
			disks = append(disks, param.DiskAOParam{DiskOfferingUuid: &disk.offering})
		} else {
			disks = append(disks, param.DiskAOParam{Size: disk.size})
		}
	}
	return disks
}

func verifyVMCreationDisks(ctx context.Context, client *management.InventoryClient, vm management.Inventory, plan vmCreationDisks, storage string) error {
	verifyRoot := func(root management.Inventory) error {
		if plan.root.size != 0 && (root.Text("type") != "Root" || root["size"] != plan.root.size ||
			!strings.EqualFold(root.Text("vmInstanceUuid"), vm.Text("uuid")) ||
			plan.root.offering != "" && !strings.EqualFold(root.Text("diskOfferingUuid"), plan.root.offering)) {
			return output.Failure(output.Conflict, "The root volume owner, size or offering did not match the created VM.")
		}
		if storage != "" && (root.Text("type") != "Root" || !strings.EqualFold(root.Text("vmInstanceUuid"), vm.Text("uuid")) ||
			!strings.EqualFold(root.Text("primaryStorageUuid"), storage)) {
			return output.Failure(output.Conflict, "The root volume owner or primary storage differs from the request.")
		}
		return nil
	}
	if len(plan.data) == 0 {
		if plan.root.size == 0 && storage == "" {
			return nil
		}
		rootID := vm.Text("rootVolumeUuid")
		if !management.IsUUID(rootID) {
			return output.Failure(output.API, "The VM response omitted its root volume UUID.")
		}
		root, err := client.Get(ctx, management.Volumes, rootID)
		if err != nil {
			return err
		}
		return verifyRoot(root)
	}
	volumes, err := placementVolumes(ctx, client, vm)
	if err != nil {
		return err
	}
	if len(volumes) != 1+len(plan.data) {
		return output.Failure(output.Conflict, "The new VM's data disk count does not match the request.")
	}
	sizes := make(map[int64]int)
	sources := make(map[vmCreationDisk]int)
	verifyTemplates := slices.ContainsFunc(plan.data, func(disk vmCreationDisk) bool { return disk.template != "" })
	for _, volume := range volumes {
		if volume.Text("type") == "Root" {
			if err := verifyRoot(volume); err != nil {
				return err
			}
			continue
		}
		size, _ := volume["size"].(int64)
		if template := strings.ToLower(volume.Text("rootImageUuid")); verifyTemplates && template != "" {
			sources[vmCreationDisk{size: size, template: template}]++
			continue
		}
		sizes[size]++
		sources[vmCreationDisk{size: size, offering: strings.ToLower(volume.Text("diskOfferingUuid"))}]++
	}
	// Capacity counts include both ways of specifying a data disk. Check offering
	// counts separately so an explicitly sized disk cannot substitute for an offering.
	for _, disk := range plan.data {
		if disk.template != "" {
			if sources[disk] == 0 {
				return output.Failure(output.Conflict, "A data disk's source template or size did not match the request.")
			}
			sources[disk]--
			continue
		}
		if sizes[disk.size] == 0 || disk.offering != "" && sources[disk] == 0 {
			return output.Failure(output.Conflict, "A data disk size or offering did not match the request.")
		}
		sizes[disk.size]--
		if disk.offering != "" {
			sources[disk]--
		}
	}
	return nil
}
