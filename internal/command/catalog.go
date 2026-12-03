package command

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/terraform-zstack-modules/zsvirt-cli-go/internal/management"
)

// Keep the SDK wire names for scalar inventory fields. Each projection is
// limited to the fields exposed by this CLI.
var catalogCollections = []struct {
	command, description, collection, fields string
	aliases                                  []string
}{
	{"zones", "List zones", management.Zones, "name uuid state type isDefault description", nil},
	{"images", "List images", management.Images, "name uuid state status mediaType platform architecture format size actualSize description backupStorageStates", nil},
	{"instance-offerings", "List VM compute offerings", management.InstanceOfferings, "name uuid state type cpuNum cpuSpeed memorySize reservedMemorySize allocatorStrategy description", nil},
	{"disk-offerings", "List disk offerings", management.DiskOfferings, "name uuid state type diskSize allocatorStrategy description sortKey", nil},
	{"primary-storages", "List primary storage", management.PrimaryStorages, primaryStorageFields, nil},
	{"image-storages", "List image and backup storage", management.BackupStorages, backupStorageFields, []string{"image-storage", "backup-storage", "backup-storages"}},
	{"snapshots", "List volume snapshots", management.Snapshots, snapshotColumns, []string{"snapshot", "snap"}},
	{"l2-networks", "List Layer 2 network inventory", management.L2Networks, "name uuid type vlan virtualNetworkId physicalInterface zoneUuid", nil},
	{"l3-networks", "List Layer 3 network inventory", management.L3Networks, "name uuid type state l2NetworkUuid zoneUuid ipVersion dnsDomain dns system category enableIPAM", nil},
	{"ip-ranges", "List network IP ranges", management.IPRanges, ipRangeFields, []string{"ip-range", "iprange"}},
	{"accounts", "List accounts", management.Accounts, "name uuid type state description createDate", nil},
	{"account-groups", "List native account groups", management.AccountGroups, management.AccountGroupFields, nil},
	{"roles", "List identity roles", management.Roles, "name uuid type description createDate policies", nil},
	{"long-jobs", "List background jobs", management.LongJobs, longJobColumns, []string{"long-job", "jobs", "job"}},
	{"security-groups", "List security groups", management.SecurityGroups, "name uuid state ipVersion description attachedL3NetworkUuids", nil},
	{"vips", "List virtual IPs", management.VIPs, "name uuid l3NetworkUuid ip state gateway netmask prefixLen serviceProvider system useFor description ipRangeUuid", nil},
	{"eips", "List elastic IPs", management.EIPs, "name uuid vmNicUuid vipUuid state vipIp guestIp description", nil},
	{"load-balancers", "List load balancers", management.LoadBalancers, "name uuid vipUuid serverGroupUuid state type description", nil},
	{"load-balancer-listeners", "List load balancer listeners", management.LoadBalancerPorts, "name uuid loadBalancerUuid loadBalancerPort instancePort protocol serverGroupUuid description", nil},
	{"load-balancer-server-groups", "List load balancer server groups", management.LoadBalancerGroups, "name uuid loadBalancerUuid description", nil},
	{"port-forwarding-rules", "List port forwarding rules", management.PortForwardingRules, "name uuid vipUuid vmNicUuid state protocolType vipPortStart vipPortEnd privatePortStart privatePortEnd description allowedCidr", nil},
	{"security-group-rules", "List security group rules", management.SecurityGroupRules, "name uuid securityGroupUuid type ipVersion state protocol priority action srcIpRange dstIpRange srcPortRange dstPortRange remoteSecurityGroupUuid allowedCidr startPort endPort description", nil},
	{"snapshot-groups", "List volume snapshot groups", management.SnapshotGroups, snapshotGroupColumns, nil},
	{"volume-backups", "List volume backups", management.VolumeBackups, backupColumns, nil},
	{"cdroms", "List VM CD-ROM devices", management.CDROMs, cdromColumns, []string{"cdrom", "cd-roms"}},
	{"virtual-router-offerings", "List virtual router offerings", "v1/instance-offerings/virtual-routers", "name uuid zoneUuid imageUuid managementNetworkUuid publicNetworkUuid state isDefault cpuNum cpuSpeed memorySize description", nil},
	{"virtual-routers", "List virtual routers", management.VirtualRouters, virtualRouterColumns, nil},
	{"vrouter-route-tables", "List virtual-router routing tables", management.VRouterRouteTables, vrouterRouteTableColumns, nil},
	{"vrouter-route-entries", "List virtual-router route entries", management.VRouterRouteEntries, "uuid routeTableUuid destination target distance type description", nil},
	{"alarms", "List monitoring alarms", management.Alarms, alarmFields, nil},
	{"management-nodes", "List management nodes", "v1/management-nodes", "name uuid hostName joinDate heartBeat", nil},
	{"audits", "List audit record metadata", management.Audits, "id apiName createTime duration operator operatorAccountUuid requestUuid resourceUuid resourceType resourceName success", nil},
	{"events", "List event record metadata", management.Events, "id namespace name createTime emergencyLevel resourceId dataUuid readStatus", nil},
	{"global-configs", "List global configuration metadata", management.GlobalConfigs, "id name category description", []string{"global-config", "configs", "config"}},
	{"tags", "List resource tag patterns", management.TagPatterns, "name uuid type color createDate", []string{"tag"}},
	{"user-tags", "List user tag bindings", management.UserTags, "tag uuid resourceUuid resourceType tagPatternUuid type createDate", nil},
}

func (o *options) addCatalogCommands(get *cobra.Command) {
	for _, resource := range catalogCollections {
		command := o.listCommand(resource.command, resource.description, resource.collection, strings.Fields(resource.fields))
		command.Aliases = resource.aliases
		get.AddCommand(command)
	}
}
