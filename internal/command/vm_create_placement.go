package command

import (
	"context"
	"slices"
	"strings"

	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/output"
)

type vmCreationPlacement struct {
	zone, cluster, host, storage string
}

func planVMCreationPlacement(ctx context.Context, client *management.InventoryClient, p vmCreationPlacement) (vmCreationPlacement, error) {
	if p.zone != "" {
		zone, err := client.Get(ctx, management.Zones, p.zone)
		if err != nil {
			return p, err
		}
		if !strings.EqualFold(zone.Text("state"), "Enabled") {
			return p, output.Failure(output.Conflict, "The destination Zone must be enabled.")
		}
	}
	if p.host != "" {
		host, err := client.Get(ctx, management.Hosts, p.host)
		if err != nil {
			return p, err
		}
		cluster := host.Text("clusterUuid")
		if !management.IsUUID(cluster) || p.cluster != "" && !strings.EqualFold(p.cluster, cluster) {
			return p, output.Failure(output.Conflict, "The destination host must belong to the selected cluster.")
		}
		if !strings.EqualFold(host.Text("state"), "Enabled") || !strings.EqualFold(host.Text("status"), "Connected") {
			return p, output.Failure(output.Conflict, "The destination host must be enabled and connected.")
		}
		p.cluster = cluster
		if zone := host.Text("zoneUuid"); zone != "" {
			if err := p.matchZone(zone); err != nil {
				return p, err
			}
		}
	}
	if p.cluster != "" {
		cluster, err := client.Get(ctx, management.Clusters, p.cluster)
		if err != nil {
			return p, err
		}
		if !strings.EqualFold(cluster.Text("state"), "Enabled") {
			return p, output.Failure(output.Conflict, "The destination cluster must be enabled.")
		}
		if err := p.matchZone(cluster.Text("zoneUuid")); err != nil {
			return p, err
		}
	}
	if p.storage != "" {
		storage, err := client.Get(ctx, management.PrimaryStorages, p.storage)
		if err != nil {
			return p, err
		}
		if !strings.EqualFold(storage.Text("state"), "Enabled") || !strings.EqualFold(storage.Text("status"), "Connected") {
			return p, output.Failure(output.Conflict, "Root primary storage must be enabled and connected.")
		}
		if err := p.matchZone(storage.Text("zoneUuid")); err != nil {
			return p, err
		}
		clusters, err := storageAttachments(storage, primaryStorage)
		if err != nil {
			return p, err
		}
		if len(clusters) == 0 || p.cluster != "" && !slices.Contains(clusters, strings.ToLower(p.cluster)) {
			return p, output.Failure(output.Conflict, "Root primary storage must be attached to the destination cluster.")
		}
	}
	return p, nil
}

func (p *vmCreationPlacement) matchZone(zone string) error {
	if !management.IsUUID(zone) || p.zone != "" && !strings.EqualFold(zone, p.zone) {
		return output.Failure(output.Conflict, "Placement resources must share a verified Zone.")
	}
	p.zone = zone
	return nil
}

func (p vmCreationPlacement) verifyNetwork(ctx context.Context, client *management.InventoryClient, group, vSwitch management.Inventory) error {
	if p.zone == "" {
		return nil
	}
	if !strings.EqualFold(p.zone, group.Text("zoneUuid")) || !strings.EqualFold(p.zone, vSwitch.Text("zoneUuid")) {
		return output.Failure(output.Conflict, "The selected port groups and vSwitches must be in the destination Zone.")
	}
	if err := client.CheckPortGroupParent(ctx, group, vSwitch.Text("uuid")); err != nil {
		return err
	}
	if p.cluster != "" {
		clusters, err := networkUUIDList(vSwitch["attachedClusterUuids"])
		if err != nil {
			return err
		}
		if !slices.Contains(clusters, strings.ToLower(p.cluster)) {
			return output.Failure(output.Conflict, "The port group's vSwitch is not attached to the destination cluster.")
		}
	}
	return nil
}

func (p vmCreationPlacement) verifyBasicNetwork(ctx context.Context, client *management.InventoryClient, l3 management.Inventory) error {
	if !management.IsUUID(p.zone) || !strings.EqualFold(p.zone, l3.Text("zoneUuid")) {
		return output.Failure(output.Conflict, "The basic L3 network must be in the verified VM Zone.")
	}
	if strings.EqualFold(l3.Text("state"), "Disabled") {
		return output.Failure(output.Conflict, "The selected L3 network is disabled.")
	}
	backing, err := readBasicL3Backing(ctx, client, l3)
	if err != nil {
		return err
	}
	clusters, err := networkUUIDList(backing["attachedClusterUuids"])
	if err != nil {
		return err
	}
	if len(clusters) == 0 || p.cluster != "" && !slices.Contains(clusters, strings.ToLower(p.cluster)) {
		return output.Failure(output.Conflict, "The underlying L2 is not attached to the VM's destination cluster.")
	}
	return nil
}

func (p vmCreationPlacement) recheckBasicNetworks(ctx context.Context, client *management.InventoryClient, targets []l3SettingTarget) error {
	for _, target := range targets {
		row, err := target.readback(ctx, client)
		if err != nil {
			return err
		}
		if err := p.verifyBasicNetwork(ctx, client, row); err != nil {
			return err
		}
	}
	return nil
}

func verifyVMBasicNetworks(ctx context.Context, client *management.InventoryClient, vm management.Inventory, targets []l3SettingTarget) error {
	if len(targets) == 0 {
		return nil
	}
	placement := vmCreationPlacement{zone: vm.Text("zoneUuid"), cluster: vm.Text("clusterUuid")}
	if !management.IsUUID(placement.cluster) {
		return output.Failure(output.Conflict, "The created VM has no verified cluster for its basic L3 networks.")
	}
	if err := placement.recheckBasicNetworks(ctx, client, targets); err != nil {
		return err
	}
	for _, target := range targets {
		nics, err := portGroupNICs(ctx, client, vm.Text("uuid"), target.row.Text("uuid"))
		if err != nil {
			return err
		}
		if len(nics) == 0 {
			return output.Failure(output.Conflict, "The created VM has no NIC on a requested basic L3 network.")
		}
	}
	return nil
}

func (p vmCreationPlacement) verifyVM(vm management.Inventory) error {
	host := vm.Text("hostUuid")
	if host == "" && strings.EqualFold(vm.Text("state"), "Stopped") {
		host = vm.Text("lastHostUuid")
	}
	if p.zone != "" && !strings.EqualFold(p.zone, vm.Text("zoneUuid")) ||
		p.cluster != "" && !strings.EqualFold(p.cluster, vm.Text("clusterUuid")) ||
		p.host != "" && !strings.EqualFold(p.host, host) {
		return output.Failure(output.Conflict, "The created VM differs from the requested Zone, cluster or host placement.")
	}
	return nil
}
