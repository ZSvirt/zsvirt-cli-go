# ZSVirt CLI user guide

[English](usage-en.md) · [简体中文](usage-zh.md) · [Documentation index](README.md)

## Connect and inspect

Select the executable and verify your installation using the [project README](../README.md). From source, an independent build with the pinned SDK supports offline commands. Online use needs an SDK build with `WithAPITransport` and VM start also needs the submission receipt interface. An ignored local Go workspace can exercise these features with a suitable SDK checkout.

The default configuration is `~/.zsvirt-cli/config.yaml`. Set `ZSVIRT_CONFIG` for an isolated file. Use `--context` for a single invocation and `config use-context` to change the default. Provide a password or access key secret through stdin. Replace the hostname and set `ACCESS_KEY_ID` from an authorized source before using the example.

```sh
zsvirt login https://manager.example.test --context-name lab --no-switch --username operator --password-stdin --save-password=false
zsvirt login https://manager.example.test --context-name lab-key --no-switch --access-key-id "$ACCESS_KEY_ID" --access-key-secret-stdin
zsvirt config get-contexts -o json
zsvirt --context lab doctor -o json --error-format json
```

The stdin input ends at EOF. `doctor --offline` checks local settings. Online diagnostics require a usable session or key and permission to query zones. Use the platform trust store for HTTPS or set `ZSVIRT_CA_FILE` to a trusted PEM CA bundle. A bare host defaults to HTTP port 8080. An explicit URL follows its scheme and port.

Set `ZSVIRT_API_TIMEZONE` for an AK/SK command when the management API requires a specific time zone in the signed `Date` header. Use an IANA name such as `Asia/Shanghai` or `Europe/Berlin`. `UTC` sends the standard `GMT` representation. An invalid value fails before a keyed request. The setting applies to the CLI process and the local time zone is used by default.

```sh
ZSVIRT_API_TIMEZONE=UTC zsvirt --context lab get zones -o json
```

## Query resources

Read operations require the appropriate resource permissions. JSON queries return rows by default. `--limit` sets page size, `--all-pages` walks pages with UUID order by default, and `--fields` selects output fields. `memorySizeBytes` is an integer when reported, including zero, or `null` when absent. Use a resource UUID for exact detail reads.

`--group-by` reads the full matching inventory, then keeps the first row for each distinct value of an output field. Rows follow the requested sort, with resource identity as the default. The group field can be omitted from `--fields`. Apply `--start` and ordinary `--limit` to the grouped rows. With `--all-pages`, `--limit` controls the source page size. `--count` and `--reply-with-count` report the full number of groups.

With `-o table`, use `--fields` to choose columns for VM clone and migration, volume attach, detach, resize and recovery, snapshot creation and reversion, or ISO changes. `operationStatus` is the command result, and `status` is the resource status where available. Previews show known identities and leave unavailable fields blank. Scripted JSON and YAML use the full result schema.

Metadata updates also support table column selection for topology, hosts, offerings, volumes, native vSwitches, network services and identity resources. Selected metadata shows the proposed value in a preview and the verified inventory after a successful update.

```sh
zsvirt --context lab get hosts --limit 10 -o json --error-format json
zsvirt --context lab get instances --all-pages --fields uuid,name,state,memorySizeBytes -o json --error-format json
zsvirt --context lab get instances --group-by state --reply-with-count --fields state,uuid -o json
zsvirt --context lab describe instance "$VM_UUID" --uuid-only -o json --error-format json
zsvirt --context lab get l2-networks -q "zoneUuid=$ZONE_UUID" --fields uuid,name,type,virtualNetworkId -o json
zsvirt --context lab get l3-networks -q "l2NetworkUuid=$L2_UUID" --fields uuid,name,type,l2NetworkUuid -o json
zsvirt --context lab get port-groups --vswitch "$VSWITCH_UUID" -o json --error-format json
zsvirt --context lab describe nic "$NIC_UUID" -o json --error-format json
zsvirt --context lab update cluster "$CLUSTER_UUID" --description 'Example cluster' --dry-run --fields uuid,zoneUuid,description,operationStatus
zsvirt --context lab update volume "$VOLUME_UUID" --description 'Example volume' --dry-run --fields uuid,vmInstanceUuid,description,operationStatus
```

The Layer 2 and Layer 3 commands list the generic network inventory, including native resources present in those collections. `virtualNetworkId` preserves the server's reported ID and is `null` when unavailable. The compatibility `vlan` field uses the reported VLAN where present and falls back to the virtual network ID or zero. Use `get vswitches` and `get port-groups` for native switch and port-group properties.

The NIC binding shows the L3 UUID, native port group, underlying L2 UUID and parent vSwitch when available. `resolved` indicates a complete readable binding. Other values are `unbound`, `not_port_group`, `restricted`, `not_found` and `incomplete`. Use parent and child UUIDs when names repeat.

The catalog includes zones, images, compute and disk offerings, primary and image storage, snapshots, IP ranges, accounts, identity roles, background jobs, security groups, VIPs, EIPs and load balancers. Additional inventories cover CD-ROMs, snapshot groups, volume backups, listeners and server groups, forwarding and security rules, virtual routers and their offerings, alarms, and management nodes. A background job row exposes its UUID and state while omitting its request data. Identity roles come from the ZSVirt identity API.

Use `--pagination` on VM, NIC, disk, CD-ROM, long-job, snapshot, snapshot-group and volume-backup lists to include the total. JSON and YAML return an object with `items` and `total`.

```sh
zsvirt --context lab get images --all-pages --fields uuid,name,mediaType,status -o json --error-format json
zsvirt --context lab get snapshots -q "volumeUuid=$VOLUME_UUID" --pagination --fields uuid,volumeUuid,state,status -o json --error-format json
zsvirt --context lab get ip-ranges -q "l3NetworkUuid=$PORT_GROUP_UUID" -o json --error-format json
zsvirt --context lab get long-jobs --fields uuid,state,jobName,targetResourceUuid -o json --error-format json
```

## Start one VM and observe its state

Command groups such as `instance`, `update`, `security-group` and `eip` accept supported `--dry-run` and `--fields` options either after the group name or after the subcommand. For example, `instance --dry-run start` and `instance start --dry-run` select the same preview. On `instance` actions, `--yes` can also appear in either position.

Confirm that the selected account can start the VM and that the target is an authorized, stopped VM. Use the exact UUID, preview, confirm once, then observe state.

```sh
zsvirt --context lab instance start "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance start "$VM_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Running -o json --error-format json
```

Start success confirms the API operation. The separate wait command confirms the observed VM management state. Guest readiness needs a separate observation. If the API response is lost or a wait times out, reread the same UUID in the same context before deciding whether to retry. Diagnostics can identify the submission, task, or resource phase. For a temporary test, use the authorized management interface to restore the initial state and reread it before cleanup.

## Stop, restart, pause and resume

Use the same UUID selection, preview and confirmation for these operations. The linked lifecycle receipt interfaces are required.

| Command | Initial state | State to observe |
| --- | --- | --- |
| `instance stop` | Running | Stopped |
| `instance restart` | Running | Running |
| `instance pause` | Running | Paused |
| `instance resume` | Paused | Running |

Stop requests a graceful shutdown with `--stop-ha=true` by default. Check HA policy and state after the operation. Restart's API job must complete before reading back Running. A Running observation alone cannot establish that a reboot occurred.

```sh
zsvirt --context lab instance stop "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance stop "$VM_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Stopped -o json --error-format json
```

## Provision and remove one VM

With `create`, `delete` and `expunge`, `--dry-run` can appear before or after the subcommand. These groups accept `-v` or `--verbose` for compatibility with existing scripts and use the selected output format as usual.

`create instance` accepts one new VM UUID, one image and one or more native port groups. Select an image, compute offering or port group by exact name or UUID. Supply `--instance-offering` or both `--cpu` and `--memory`. If you provide a compute offering and explicit sizing, the service applies the offering's CPU and memory. Use `--default-port-group` to select a default from the requested port groups. With several groups and no explicit default, the first is the default. The selected context needs read access to these resources and the parent vSwitch, plus VM creation permission. Preview performs these reads and checks that the VM UUID is free. `InstantStart` is the default. Use `CreateStopped` to stage a VM for inspection. Keep the same UUID for readback if creation times out.

```sh
zsvirt --context lab create --dry-run instance example-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID" --strategy CreateStopped
zsvirt --context lab create instance example-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID" --strategy CreateStopped --yes
zsvirt --context lab wait instance "$VM_UUID" --uuid-only --for Stopped
zsvirt --context lab update instance "$VM_UUID" --uuid-only --description 'Example VM' --dry-run
```

For scripts, add `--uuid-only -o json` with a supplied resource UUID, exact UUIDs for every selector, an explicit strategy, and `--dry-run` or `--yes`. The response contains `operation: create` and one entry in `items`. Preview returns the UUID and `skipped`. A verified creation returns `succeeded` with the VM inventory. `--l3-network` and `--default-l3-network` accept basic L3 networks and native port groups. For a basic L3, the CLI checks its Zone and backing L2's cluster membership, then reads back the NIC on the created VM.

```sh
zsvirt --context lab create instance example-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --l3-network "$PORT_GROUP_UUID" --strategy CreateStopped --uuid-only --dry-run -o json --error-format json
```

Use `--zone`, `--cluster`, `--host` and `--primary-storage` to constrain placement by exact name or UUID. A selected host supplies its cluster. The selected resources must share a Zone, and the root primary storage and requested vSwitches must be attached to the selected cluster. The host and primary storage must be connected and enabled. The CLI rereads the VM and root volume to check the requested placement. If a name matches several resources, supply the exact UUID.

Use `--no-network` with `--primary-storage` and either `--cluster` or `--host` to create a VM without a network adapter. This mode is mutually exclusive with `--port-group`.

```sh
zsvirt --context lab create instance isolated-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab create instance isolated-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --yes
zsvirt --context lab create instance placed-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID,$SECOND_PORT_GROUP_UUID" --default-port-group "$SECOND_PORT_GROUP_UUID" --zone "$ZONE_UUID" --host "$HOST_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
```

Use `--root-disk-size` or `--root-disk-offering` to configure the root disk. An ISO requires one of these options. When both are given, the root offering determines the size. With a root volume template, that size must be at least the template capacity. Add data disks with `--data-disk-size` and `--data-disk-offering`. Repeat either option or pass a comma-separated list. Each entry provisions one disk, including repeated offerings.

Memory and disk sizes accept whole bytes or integer binary units. Preview shows the effective capacities. After creation, the CLI rereads the requested dimensions and checks the ownership, sizes and selected offerings of the requested disks. Inspect the same VM UUID before retrying an unverified outcome.

```sh
zsvirt --context lab create instance sized-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --cpu 2 --memory 2GiB --root-disk-size 20GiB --data-disk-size 10GiB,12GiB --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
```

Use `--data-disk-template` to create populated data disks alongside the root image. Each template must be an enabled, ready `DataVolumeTemplate` with a ready backup storage copy. Repeat the flag or supply a comma-separated list. After creation, the CLI checks the new disks against the expected capacity and source template UUID. Use `dataDiskTemplates` in a YAML or JSON specification for the same input.

```sh
zsvirt --context lab create instance templated-vm --resource-uuid "$VM_UUID" --image "$IMAGE_UUID" --data-disk-template "$DATA_TEMPLATE_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab get disks --vm "$VM_UUID" --fields uuid,rootImageUuid,sizeBytes -o json
```

Use `-f` to read a single YAML or JSON specification. Both a flat document and an `Instance` document with `metadata` and `spec` are supported. Explicit flags and an optional positional name override file values. Use `l3Networks` and `defaultL3Network` for basic L3 networks or native port groups. `portGroups` and `defaultPortGroup` select native port groups. A preview with a named selector shows the resolved UUIDs.

Replace the UUID placeholders before using this `vm.yaml`. If you omit the resource UUID from the file and command, a fresh one is generated each time. Supply `metadata.uuid`, `resourceUuid` or `--resource-uuid` to keep the same identity across preview, creation and readback.

```yaml
kind: Instance
apiVersion: v1
metadata:
  name: example-vm
  uuid: "VM_UUID"
spec:
  image: "IMAGE_UUID"
  cpuNum: 2
  memorySize: 2GiB
  noNetwork: true
  cluster: "CLUSTER_UUID"
  primaryStorage: "PRIMARY_STORAGE_UUID"
  strategy: CreateStopped
```

```sh
zsvirt --context lab create instance -f vm.yaml --dry-run
zsvirt --context lab create instance -f vm.yaml --yes
```

The file can specify `tagUuids`, `systemTags`, and `userTags` for the VM. `rootVolumeSystemTags` and `dataVolumeSystemTags` apply to the root disk and each requested data disk, respectively.

`update instance` and `instance update` accept `--name`, `--description`, `--cpu`, `--memory`, `--reserved-memory`, `--platform`, and `--guest-os-type`. An explicit empty description clears it. Memory accepts whole bytes or integer binary units. Use `--reserved-memory 0` to clear the reservation. The reservation must fit in the resulting memory.

A stopped VM can increase or decrease CPU and memory. A running VM can only increase them, and the service requires CPU or memory hot plug for that change. Preview checks the current inventory and shows the requested sizes. The CLI rereads the exact VM UUID after the task completes and verifies each requested property.

```sh
zsvirt --context lab update instance "$VM_UUID" --uuid-only --cpu 4 --memory 4GiB --reserved-memory 256MiB --dry-run
zsvirt --context lab instance update "$VM_UUID" --uuid-only --cpu 4 --memory 4GiB --reserved-memory 256MiB --yes -o json --error-format json
zsvirt --context lab describe instance "$VM_UUID" --uuid-only -o json
```

Choose the platform and guest OS type that match the VM's installed system and virtual hardware.

```sh
zsvirt --context lab update instance "$VM_UUID" --uuid-only --platform Linux --guest-os-type 'Linux (64-bit)' --dry-run
```

Use `--default-port-group` and `--vswitch` with exact UUIDs to select a port group already attached to the VM. The CLI checks the parent switch, the underlying L2 network, and the VM's NIC binding before and after the update.

Scripts using `--default-l3-network` can select an attached basic L3 or native port group by unique name or UUID. The CLI verifies the matching VM NIC and the network's backing L2. It also checks the Zone for a basic L3 and the parent vSwitch for a port group. Use a UUID with `--uuid-only`.

For power state changes, use `instance start` or `instance stop`, then read the target state with `wait instance`. The reference CLI's `update instance --state` writes the management state record directly.

```sh
zsvirt --context lab update instance "$VM_UUID" --uuid-only --default-port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab update instance "$VM_UUID" --default-l3-network "$PORT_GROUP_UUID" --dry-run
```

`delete instance` requires a stopped VM. The server's deletion policy determines if the VM becomes `Destroyed` or is removed immediately. Use `instance recover` for a VM still recorded as `Destroyed`. It reads back `Stopped` and checks the original root volume UUID when available. `expunge instance` permanently removes a destroyed VM and checks that it is no longer returned for that UUID. Each command rechecks the VM's state and any known root volume immediately before submission. Preview each operation and verify your retention needs before confirming.

Set `--interval` on `delete instance` or `expunge instance` to continue polling the exact VM after the API task completes. The original `--request-timeout` covers submission, the task and readback. A readback timeout reports an unknown outcome. Query the same VM UUID before retrying.

## Clone or migrate a VM

`instance clone` creates one VM with a name that is unused in the selected context. The service allocates the clone UUID. Use `--full` to include data disks and `--strategy CreateStopped` to keep the clone stopped. The default strategy starts the clone. On an unknown outcome, query the exact clone name in the same context before retrying.

The service can retain a snapshot of the source root disk after a default clone and a source VM snapshot group after a full clone. Check the source disk or VM UUID and the retention requirements before removing these snapshots.

Host migration checks the destination against the server's candidates and reads back the host of the running VM. A VM with its root disk on `LocalStorage` must run Linux, have only the root disk attached, and have no mounted ISOs. Both preview and execution check these requirements.

Storage migration defaults to including data volumes and snapshots. Before submission, the CLI rechecks the selected VM, eligible destination, attached disks, and included snapshots. Its readback checks volume UUIDs and destinations and the locations of included snapshots. Migrations with `--with-snapshots=false` can discard existing snapshots. A stopped VM can use a destination host for local storage placement. The CLI checks the disk's local storage binding in that case. For shared storage on a stopped VM, the host selects a candidate for the operation and the VM remains stopped.

```sh
zsvirt --context lab instance clone "$VM_UUID" --uuid-only --name example-clone --strategy CreateStopped --full --dry-run
zsvirt --context lab instance migrate "$VM_UUID" --uuid-only --host "$HOST_UUID" --dry-run -o table --fields sourceUuid,destinationHostUuid,operationStatus
zsvirt --context lab instance migrate-storage "$VM_UUID" --uuid-only --primary-storage "$STORAGE_UUID" --with-data-volumes=true --with-snapshots=true --dry-run
```

Use `--yes` after reviewing the result. Check the VM and its disks separately before retrying any operation whose result is unknown. Validate guest data as a separate step.

## Manage zones and clusters

Create a cluster under an existing zone. Supply the exact zone UUID when updating or deleting a cluster to pin that parent. Review the previous default before using `--default`. The CLI rechecks the current default before submission and verifies that the selected zone is the sole default after the change. Permissive deletion rechecks host, VM, storage and network dependencies before submission. Review each preview before confirming with `--yes`.

```sh
zsvirt --context lab create zone example-zone --resource-uuid "$ZONE_UUID" --dry-run
zsvirt --context lab create cluster example-cluster --zone "$ZONE_UUID" --resource-uuid "$CLUSTER_UUID" --hypervisor KVM --dry-run
zsvirt --context lab update zone "$ZONE_UUID" --default --dry-run
zsvirt --context lab update cluster "$CLUSTER_UUID" --zone "$ZONE_UUID" --description 'Example cluster' --dry-run
zsvirt --context lab delete cluster "$CLUSTER_UUID" --zone "$ZONE_UUID" --dry-run
zsvirt --context lab delete zone "$ZONE_UUID" --dry-run
```

## Add, update or remove a KVM host

```sh
zsvirt host add-kvm example-host --cluster "$CLUSTER_UUID" --management-ip "$HOST_ADDRESS" --password-file "$SSH_PASSWORD_FILE" --resource-uuid "$HOST_UUID" --uuid-only --dry-run
zsvirt host add-kvm example-host --cluster "$CLUSTER_UUID" --management-ip "$HOST_ADDRESS" --password-stdin --resource-uuid "$HOST_UUID" --uuid-only --dry-run --fields uuid,clusterUuid,operationStatus
zsvirt get hosts -q "uuid=$HOST_UUID" --fields uuid,clusterUuid,zoneUuid,state,status -o json
zsvirt update host "$HOST_UUID" --cluster "$CLUSTER_UUID" --description "Example KVM host" --uuid-only --dry-run
zsvirt delete host "$HOST_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
```

Add the host to a KVM cluster. The management address accepts IPv4 or a hostname, and the SSH password comes from a file or stdin. A write with `--password-stdin` requires `--yes`. Review the host and cluster UUIDs, then replace `--dry-run` with `--yes` when ready. Update can also change the name or management address. Delete rechecks cluster and zone placement and checks for VM and local storage references immediately before submission. After deletion, it verifies that the host is absent and its cluster remains. The operation result omits SSH credentials and the management address.

## Manage a native vSwitch

Create the vSwitch in an existing zone and choose LinuxBridge, OvsDpdk or MacVlan. Use `--distributed=false` for a standard switch. A physical interface needs the corresponding uplink bonding system tag. Choose the VLAN when you create a port group.

Pass one `--system-tag uplink::bonding::<mode>::<hash-policy>` with `--physical-interface`. For `active-backup`, the effective hash policy is `null`. For `802.3ad`, use `layer2`, `layer2+3` or `layer3+4`. Use `--user-tag` for literal tags and `--tag` for existing tag pattern UUIDs. Preview shows the proposed switch UUID, tag count and effective bonding settings. After submission, the CLI verifies each requested binding on the new switch. If the outcome is unknown, query the same switch and its tags before retrying.

`describe vswitch` takes the exact UUID and checks both the native switch and generic L2 records. It shows each port group's backing L2 and whether the backing L2 has the same cluster list as the switch. An uplink status of `configured` reports the stored bonding mode and hash policy. `unconfigured` means the switch has neither an interface nor a bonding tag. `missing` means an interface exists with no visible bonding tag. `restricted` means the selected identity lacks permission to read the tag. Use `get user-tags --resource` to check user tag and tag pattern bindings on the same UUID.

Use a cluster from the same zone. The service propagates the association to backing L2 port groups. The CLI checks both inventories, blocks detach when a VM NIC or host kernel interface still uses the target cluster, and checks for remaining hosts and port groups before deletion. Review each preview before confirming with `--yes`.

```sh
zsvirt --context lab create vswitch example-switch --zone "$ZONE_UUID" --resource-uuid "$VSWITCH_UUID" --dry-run
zsvirt --context lab create vswitch example-switch --zone "$ZONE_UUID" --resource-uuid "$VSWITCH_UUID" --physical-interface example-bond --system-tag uplink::bonding::802.3ad::layer2+3 --user-tag example-owner --dry-run -o json
zsvirt --context lab describe vswitch "$VSWITCH_UUID" -o json
zsvirt --context lab get user-tags --resource "$VSWITCH_UUID" --all-pages -o json
zsvirt --context lab update vswitch "$VSWITCH_UUID" --description 'Example switch' --dry-run
zsvirt --context lab vswitch attach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab vswitch detach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab vswitch detach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run --fields clusterUuid,attachedClusterUuids,operationStatus
zsvirt --context lab delete vswitch "$VSWITCH_UUID" --dry-run
```

Cluster binding commands accept `--fields` with table output. `attachedClusterUuids` shows the current membership during a preview and the confirmed membership after a change.

Existing L2 scripts can use `update l2-network`, `delete l2-network`, `l2-network attach-cluster` and `l2-network detach-cluster` with a native vSwitch. A name must be unique in the Layer 2 inventory. The CLI then checks the native switch and its matching L2 record before applying the same scope, confirmation and readback checks as the vSwitch commands.

```sh
zsvirt --context lab update l2-network "$VSWITCH_UUID" --description 'Example switch' --dry-run
zsvirt --context lab l2-network attach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab l2-network detach-cluster "$VSWITCH_UUID" --cluster "$CLUSTER_UUID" --dry-run
zsvirt --context lab delete l2-network "$VSWITCH_UUID" --dry-run
```

## Manage a standalone L2 VLAN

`create l2-network` works on deployments that advertise `L2VlanNetwork`. Supply the zone, physical interface and a VLAN from 1 through 4094. The command accepts user tags, tag patterns and system tags. This server API has no fields for `--isolated` or `--pvlan`. Use `create port-group` to create a VLAN under a native vSwitch.

`update l2-network` and `delete l2-network` select a standalone VLAN by UUID or unique L2 name. The CLI checks both the generic L2 and VLAN inventory records. Deletion requires an empty cluster and host attachment list and no dependent L3 network or host kernel interface. Use an unused `NEW_L2_UUID` for creation previews and an existing `VLAN_L2_UUID` for update and delete previews.

`l2-network attach-cluster` and `l2-network detach-cluster` select a VLAN and cluster by UUID or unique name. Both must belong to the same zone. Omit `--l2-provider-type` to let the server choose, or explicitly select `LinuxBridge`. Detach checks for VM NICs and host kernel interfaces using the VLAN in the selected cluster because the server cascades the change. The CLI reads both L2 views and the cluster to verify the requested membership and preserve other associations. An action that already matches the requested membership returns `skipped`. If the outcome is unknown, read back the same VLAN UUID and its cluster membership.

```sh
zsvirt --context lab create l2-network example-vlan --zone "$ZONE_UUID" --physical-interface example-uplink --vlan 120 --resource-uuid "$NEW_L2_UUID" --dry-run
zsvirt --context lab update l2-network "$VLAN_L2_UUID" --description 'Example VLAN' --dry-run
zsvirt --context lab l2-network attach-cluster "$VLAN_L2_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
zsvirt --context lab l2-network detach-cluster "$VLAN_L2_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run --fields vlan,clusterUuid,attachedClusterUuids,operationStatus
zsvirt --context lab delete l2-network "$VLAN_L2_UUID" --dry-run
```

## Create, update and delete a native port group

Use `--vswitch` to select the exact parent. Supply a VLAN and optionally select ACCESS or TRUNK, or use `--l2-network` with an existing native backing L2 UUID or unique name. The backing network must belong to the selected vSwitch. When reusing an L2 network, the CLI reads its VLAN, mode and ranges. Any VLAN flags you supply must match. Use `--resource-uuid` when a script must retain the proposed identity across retries. Readback verifies the port group and the backing L2 network under the same vSwitch. Updating metadata preserves the existing network relationships and VLAN settings. Permissive deletion first checks for VM NICs, host kernel interfaces and VIPs. The server may retain or remove the backing L2 network according to its relationships.

Use `--tag`, `--user-tag` or `--system-tag` to set tags on the new port group. Preview shows its UUID and the requested tag count. The CLI verifies user tags and tag pattern bindings on the new UUID. System tags may be consumed by the server during creation. If tag verification fails after submission, query the same port group UUID and its tags before retrying.

`--system` selects the `System` category. Creating a system port group requires `--l2-network` because the server uses the specified L2 network to synchronize management services on attached hosts. To reclassify a system port group, specify `--system=false` together with `--category Private` or `--category Public`. The CLI verifies both values on readback. Use `describe port-group` to inspect the current classification.

```sh
zsvirt --context lab create port-group example-group --vswitch "$VSWITCH_UUID" --resource-uuid "$PORT_GROUP_UUID" --vlan 120 --dry-run
zsvirt --context lab create port-group example-reuse-l2 --vswitch "$VSWITCH_UUID" --l2-network "$L2_NETWORK_UUID" --resource-uuid "$PORT_GROUP_UUID" --dry-run -o json
zsvirt --context lab create port-group example-group --vswitch "$VSWITCH_UUID" --resource-uuid "$PORT_GROUP_UUID" --vlan 120 --user-tag example-label --dry-run -o json
zsvirt --context lab create port-group example-system --vswitch "$VSWITCH_UUID" --l2-network "$L2_NETWORK_UUID" --system --dry-run
zsvirt --context lab update port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --description 'Example port group' --dry-run
zsvirt --context lab update port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --system=false --category Public --dry-run --fields system,category,operationStatus
zsvirt --context lab delete port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
```

Migrated scripts can use `create l3-network`, `update l3-network` and `delete l3-network` for native port groups. Creation requires `--l2-network` with a native backing L2 UUID or unique L2 name. When the selected L2 is a native port group, the CLI infers `portGroup` if you omit `--type`. Update and delete accept a port group UUID or unique L3 name. The CLI verifies the port group, backing L2 and parent vSwitch relationship. Pass `--vswitch` to check the expected parent UUID. Deletion uses the same dependency checks as the native command.

```sh
zsvirt --context lab create l3-network example-reuse-l2 --l2-network "$L2_NETWORK_UUID" --type portGroup --dry-run
zsvirt --context lab update l3-network "$PORT_GROUP_UUID" --description 'Example port group' --dry-run
zsvirt --context lab delete l3-network "$PORT_GROUP_UUID" --dry-run
```

## Manage a basic L3 network

Use the same compatibility commands to manage `L3BasicNetwork`. For creation, select an existing standalone VLAN or untagged L2 with `--l2-network`. The CLI verifies that the network type is registered and reads the zone from the L2 record. Pass `--type=L3BasicNetwork` to require that type, or omit it to infer the type from the backing L2. The `--vswitch` and VLAN flags apply to native port groups. Basic L3 supports `--ip-version`, `--enable-ipam`, network classification and tags.

Update and delete accept a UUID or unique L3 name and verify the backing L2 and zone. Deletion checks the system classification, VM NICs, VIPs and host kernel interfaces. If the outcome is unknown, read back the same UUID and its L2 relationship before retrying.

```sh
zsvirt --context lab create l3-network example-basic --l2-network "$VLAN_L2_UUID" --type L3BasicNetwork --resource-uuid "$NEW_L3_UUID" --dry-run
zsvirt --context lab update l3-network "$BASIC_L3_UUID" --description 'Example basic L3' --dry-run
zsvirt --context lab delete l3-network "$BASIC_L3_UUID" --dry-run
```

## Change DNS, routes or IP ranges on a basic L3 network

`l3-network add-dns`, `remove-dns`, `add-host-route`, `remove-host-route`, and `add-ip-range` select a basic L3 by UUID or unique name. DNS accepts IPv4 and IPv6. Host routes take an IPv4 prefix and next hop. IP ranges accept IPv4 or IPv6 intervals and CIDRs, and their tags apply to the owning L3. The CLI verifies the backing L2 and zone. After an unknown outcome, read back the relevant settings for the same L3 UUID.

`delete ip-range` accepts a range UUID or unique name. Limit the lookup to an L3 with `--l3-network`, or let the CLI read the owner from the selected range. For duplicate names, specify the owning L3 or the exact range UUID. Deletion checks allocated addresses and confirms that the range is gone and the owning network remains readable.

```sh
zsvirt --context lab l3-network add-dns "$BASIC_L3_UUID" --dns 2001:db8::53 --dry-run
zsvirt --context lab l3-network add-host-route "$BASIC_L3_UUID" --prefix 198.51.100.0/24 --nexthop 192.0.2.1 --dry-run
zsvirt --context lab l3-network add-ip-range "$BASIC_L3_UUID" --name example-range --cidr 192.0.2.0/24 --dry-run
zsvirt --context lab delete ip-range "$RANGE_UUID" --l3-network "$BASIC_L3_UUID" --dry-run
```

## Change a port group's DNS, routes or IP ranges

Pass the exact port group and parent vSwitch UUIDs when using the `port-group` commands. DNS accepts IPv4 and IPv6 addresses. Host routes take an IPv4 prefix and next hop. Inspect DNS and routes with `describe port-group`. To change the next hop of an existing prefix, remove that prefix and then add the new route.

Existing scripts can use `l3-network add-dns`, `remove-dns`, `add-host-route`, `remove-host-route`, and `add-ip-range` with an exact UUID or a unique L3 network name. The selected network must be a native port group. The CLI verifies its vSwitch and backing L2. Supply `--vswitch` when the script has an expected parent UUID.

Use `--fields` to select table columns for DNS, route, IP range and port group metadata changes. `operationStatus` reports the result. For IP ranges, `uuid` identifies the range and `portGroupUuid` identifies its owner. A split IPv4 CIDR returns one row per confirmed range. A preview shows the requested scope and any UUID already assigned locally.

IPv4 range creation accepts a CIDR or a start address, end address and netmask. An explicit normal range requires an in-subnet gateway outside its allocation interval. When a gateway splits an IPv4 CIDR into two intervals, the service allocates two UUIDs and the CLI reads both back.

For IPv6, select `--address-mode Stateful-DHCP`, `Stateless-DHCP` or `SLAAC`. Stateful DHCP accepts prefix lengths 8 through 126. Stateless DHCP and SLAAC require `/64`. A CIDR supplies its prefix length and the service derives the gateway for a normal range. An explicit IPv6 interval uses `--start-ip`, `--end-ip`, `--gateway` and `--prefix-len` with type `Normal`. The CLI reads back the parent, address mode, prefix and interval. After an unknown result, query the range name and its parent before retrying. Deletion checks for allocated addresses and verifies that the range is gone while its parent remains readable.

```sh
zsvirt --context lab describe port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" -o json
zsvirt --context lab port-group add-dns "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dns 2001:db8::53 --dry-run
zsvirt --context lab port-group add-dns "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dns 2001:db8::53 --dry-run --fields dns,uuid,operationStatus
zsvirt --context lab port-group add-host-route "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --prefix 198.51.100.0/24 --nexthop 192.0.2.1 --dry-run
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-range --cidr 192.0.2.0/24 --gateway 192.0.2.100 --dry-run
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-range --cidr 192.0.2.0/24 --gateway 192.0.2.100 --dry-run --fields portGroupUuid,networkCidr,rangeCount,operationStatus
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-ipv6 --cidr 2001:db8::/64 --address-mode SLAAC --dry-run
zsvirt --context lab get ip-ranges example-range -q "l3NetworkUuid=$PORT_GROUP_UUID" -o json
zsvirt --context lab delete ip-range "$RANGE_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab l3-network --dry-run add-dns "$PORT_GROUP_UUID" --dns 2001:db8::53
zsvirt --context lab l3-network remove-host-route "$PORT_GROUP_UUID" --prefix 198.51.100.0/24 --dry-run
zsvirt --context lab l3-network add-ip-range "$PORT_GROUP_UUID" --name example-range --cidr 192.0.2.0/24 --dry-run
```

`port-group add-ip-range` accepts `--tag`, `--user-tag` and `--system-tag` with IPv4 and IPv6. The service applies the tags to the parent port group. Preview shows `tagTargetUuid` and `tagCount`. After creation the CLI checks ordinary user tags and tag pattern bindings on that UUID. The service can consume system tags during creation. Before retrying an unknown outcome, query the ranges and their parent tags.

```sh
zsvirt --context lab port-group add-ip-range "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --name example-range --cidr 192.0.2.0/24 --user-tag example-label --dry-run -o json
zsvirt --context lab get user-tags --resource "$PORT_GROUP_UUID" --fields resourceUuid,tag,tagPatternUuid -o json
```

## Attach and detach a native port group

Supply the VM, port group and parent vSwitch UUIDs. Before attach, the CLI verifies the group and switch and looks for an existing NIC on that group. Before detach, it checks the exact NIC, VM, group and switch relationship. Attach success returns the NIC UUID and its resolved binding. Detach success confirms the NIC no longer appears under that UUID. Apply these operations to authorized resources only.

Attach optionally accepts `--static-ip` for an IPv4 or IPv6 address, `--driver-type` for a driver supported by the platform, and `--mac` for a custom unicast MAC address. The preview shows the requested values. After submission the CLI checks them against the NIC inventory. The inventory confirms the management-plane settings. Verify guest connectivity separately.

```sh
zsvirt --context lab instance attach-port-group "$VM_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab instance attach-port-group "$VM_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --static-ip 192.0.2.11 --driver-type virtio --mac 02:00:00:00:00:11 --dry-run
zsvirt --context lab instance detach-port-group "$VM_UUID" --nic "$NIC_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab instance detach-port-group "$VM_UUID" --nic "$NIC_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run --fields nicUuid,l2NetworkUuid,bindingStatus,operationStatus
```

Use `--fields` with table output to select binding identities and operation status. Before attachment, `nicUuid` is empty. Before detachment, `bindingStatus` shows the checked relationship. After verified detachment the CLI can still report the removed NIC and its former backing L2 UUID. Attach also accepts the columns `requestedStaticIp`, `requestedDriverType` and `requestedMac`.

Use `--yes` for a confirmed change. With an unknown outcome, query the same identities before retrying.

Scripts can add `--uuid-only -o json` with `--dry-run` or `--yes`. A preview checks the UUIDs and returns `status: skipped`. A verified change returns `status: succeeded` and the NIC `uuid`. `targetUuid` identifies the VM for `attach-nic` and the NIC for `detach-nic`. If submission or readback fails, check the exit code and use the available binding identities before retrying.

```sh
zsvirt --context lab instance attach-port-group "$VM_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --uuid-only --dry-run -o json --error-format json
zsvirt --context lab instance detach-port-group "$VM_UUID" --nic "$NIC_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --uuid-only --dry-run -o json --error-format json
```

`instance attach-l3` and `instance detach-l3` accept a VM and a basic L3 or native port group by unique name or UUID using `--l3-network`. For a basic L3 attachment, the backing L2 must belong to the VM's Zone and be attached to its cluster. The port group path verifies the vSwitch and underlying L2. Detaching by network requires one matching NIC on that VM. Use `--nic` to select an exact NIC. With `--uuid-only`, attach requires the VM and L3 UUIDs. Exact detach requires the VM and NIC UUIDs and can discover the L3 from the binding. Both return the same exact JSON receipt as their native counterparts. When the response contains a verified basic L3 binding, it includes `l3NetworkUuid` and `l2NetworkUuid`.

```sh
zsvirt --context lab instance attach-l3 "$VM_UUID" --l3-network "$PORT_GROUP_UUID" --dry-run
zsvirt --context lab instance detach-l3 "$VM_UUID" --l3-network "$PORT_GROUP_UUID" --dry-run
zsvirt --context lab instance attach-l3 "$VM_UUID" --l3-network "$BASIC_L3_UUID" --dry-run
zsvirt --context lab update instance "$VM_UUID" --default-l3-network "$BASIC_L3_UUID" --dry-run
zsvirt --context lab instance detach-l3 "$VM_UUID" --nic "$NIC_UUID" --uuid-only --dry-run -o json --error-format json
```

## Manage a security group and its rules

Preview each write against the current inventory. After checking the preview, confirm the write with `--yes` and use the returned UUID in later steps. The L3 network must provide the SecurityGroup network service. Use an exact NIC UUID. Remove its membership before detaching the network. The CLI preserves system default rules and checks for incoming rules from other groups before deletion. For rule queries, `--security-group` accepts the parent name or UUID. Use its exact UUID if names repeat.

`attach-l3` and `detach-l3` with `--l3-network` accept a basic L3 or native port group by unique name or UUID. For a basic L3, the CLI verifies the backing L2 and Zone. TCP and UDP rules require both ends of the destination port interval. Use `--ip-version 6` for IPv6 rules. A rule can select a CIDR or a remote security group. Provide the exact rule UUID for deletion.

Use `--fields` with table output to select membership, rule settings and `operationStatus`. `member` shows current membership during a preview and confirmed membership after a change. For rule operations, `securityGroupUuid` identifies the owning group. After adding a rule, the CLI identifies its UUID from the operation receipt and reads that rule back by UUID. If it reports an unknown outcome, inspect the group's rules before retrying.

```sh
zsvirt --context lab create security-group example-group --resource-uuid "$SECURITY_GROUP_UUID" --dry-run
zsvirt --context lab security-group attach-port-group "$SECURITY_GROUP_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab security-group attach-l3 "$SECURITY_GROUP_UUID" --l3-network "$BASIC_L3_UUID" --dry-run --fields l3NetworkUuid,l2NetworkUuid,zoneUuid,operationStatus
zsvirt --context lab security-group add-rule "$SECURITY_GROUP_UUID" --type Ingress --protocol TCP --start-port 443 --end-port 443 --cidr 192.0.2.0/24 --dry-run
zsvirt --context lab security-group add-nic "$SECURITY_GROUP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab security-group add-nic "$SECURITY_GROUP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields uuid,nicUuid,member,operationStatus
zsvirt --context lab security-group add-rule "$SECURITY_GROUP_UUID" --type Ingress --protocol TCP --start-port 443 --end-port 443 --dry-run --fields securityGroupUuid,ruleUuid,dstPortRange,operationStatus
zsvirt --context lab get security-group-rules --security-group "$SECURITY_GROUP_UUID" -o json
zsvirt --context lab security-group remove-nic "$SECURITY_GROUP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab security-group delete-rule "$RULE_UUID" --security-group "$SECURITY_GROUP_UUID" --dry-run
zsvirt --context lab security-group detach-port-group "$SECURITY_GROUP_UUID" --port-group "$PORT_GROUP_UUID" --vswitch "$VSWITCH_UUID" --dry-run
zsvirt --context lab security-group detach-l3 "$SECURITY_GROUP_UUID" --l3-network "$BASIC_L3_UUID" --dry-run
zsvirt --context lab delete security-group "$SECURITY_GROUP_UUID" --dry-run
```

## Allocate a VIP and bind an EIP

Select a public basic L3 or native port group for the VIP with `--l3-network`, or use `--port-group` for a native port group. To request an address from a particular allocation interval, pass `--required-ip` and the exact `--ip-range` UUID. The CLI confirms that the range belongs to the selected L3. EIP attachment uses a candidate NIC on a separate guest network. The VIP and guest address must have the same IP family. For a NIC with several addresses, pass the desired allocation UUID with `--used-ip`.

Attach an EIP using an exact NIC UUID. For detach, the CLI can read the currently bound NIC and its owner from the selected EIP. Supply `--nic` or `--vm` to require a particular binding. An already detached EIP returns `skipped`. The CLI checks that the binding still matches before submitting. For cleanup, detach and delete the EIP before removing the VIP. If the outcome is unknown, query the same context and UUIDs before retrying. Verify traffic separately from resource readback.

`update vip`, `update eip` and `update security-group` change the name or description. `eips`, `pf`, `sg` and `lb` are aliases for the corresponding action groups.

With table output, `nicUuid` identifies the NIC you selected, `vmNicUuid` shows the observed binding and `requestedGuestIp` shows the address selected for attach. The observed binding is empty after confirmed detachment.

```sh
zsvirt --context lab create vip example-vip --resource-uuid "$VIP_UUID" --port-group "$PUBLIC_PORT_GROUP_UUID" --vswitch "$PUBLIC_VSWITCH_UUID" --ip-version 4 --dry-run
zsvirt --context lab create vip example-vip --resource-uuid "$VIP_UUID" --l3-network "$PUBLIC_L3_UUID" --ip-range "$RANGE_UUID" --ip-version 4 --dry-run
zsvirt --context lab create eip example-eip --resource-uuid "$EIP_UUID" --vip "$VIP_UUID" --dry-run
zsvirt --context lab eip attach "$EIP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab eip attach "$EIP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields vipUuid,nicUuid,vmNicUuid,requestedGuestIp,operationStatus
zsvirt --context lab get eips -q "vipUuid=$VIP_UUID" -o json
zsvirt --context lab eip detach "$EIP_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab eip detach "$EIP_UUID" --dry-run
zsvirt --context lab delete eip "$EIP_UUID" --dry-run
zsvirt --context lab delete vip "$VIP_UUID" --dry-run
```

## Forward IPv4 ports

Use an Enabled IPv4 VIP and a guest NIC on a separate network. Specify TCP or UDP. A port interval on the VIP must have the same size as the corresponding guest port interval. Use `--allowed-cidr` to restrict the source to an IPv4 prefix. Preview each step, then repeat it with `--yes` after confirming the scope. Detach the rule before deleting it. Detach uses the rule's current NIC when `--nic` is omitted and checks the binding before submission. Verify TCP or UDP traffic separately from the management API readback.

Attach and detach also accept `--fields` for the VIP, selected and observed NICs, and port mapping.

```sh
zsvirt --context lab create port-forwarding example-forwarding --resource-uuid "$RULE_UUID" --vip "$IPV4_VIP_UUID" --protocol TCP --vip-port 8443 --private-port 443 --allowed-cidr 203.0.113.0/24 --dry-run
zsvirt --context lab port-forwarding attach "$RULE_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab get port-forwarding-rules -q "vipUuid=$IPV4_VIP_UUID" -o json
zsvirt --context lab port-forwarding detach "$RULE_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab port-forwarding detach "$RULE_UUID" --dry-run
zsvirt --context lab port-forwarding detach "$RULE_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields nicUuid,vmNicUuid,vipPortStart,privatePortStart,operationStatus
zsvirt --context lab delete port-forwarding "$RULE_UUID" --dry-run
```

## Create a load balancer and manage listener backends

Select one Enabled VIP by UUID. The native creation API accepts one VIP. Choose the required address family when you allocate the VIP. Listener creation accepts TCP, UDP, HTTP and HTTPS. HTTPS requires an existing certificate UUID. For an HTTP health check, supply the URI. The supported listener flags cover the native certificate, health check, ACL and TLS policy inputs.

Add and remove a NIC on the listener's default server group. If the listener has no group yet, the service creates one when you add the first NIC. The CLI checks the listener, parent balancer, NIC owner and server group after a write. The separate server group in the example is created empty. Remove members before deleting the listener and remove custom groups before deleting the load balancer. Check service traffic and health independently of CLI inventory.

Use `--load-balancer` to list the listeners or server groups for a parent by name or UUID. Use its exact UUID if names repeat.

For backend operations, use `--fields` to select the listener, parent, NIC or `member` status in table output.

```sh
zsvirt --context lab create load-balancer example-lb --resource-uuid "$LB_UUID" --vip "$VIP_UUID" --dry-run
zsvirt --context lab create load-balancer-listener example-listener --resource-uuid "$LISTENER_UUID" --load-balancer "$LB_UUID" --protocol HTTP --port 8080 --instance-port 80 --health-check-protocol HTTP --health-check-uri /health --dry-run
zsvirt --context lab create load-balancer-server-group example-group --resource-uuid "$GROUP_UUID" --load-balancer "$LB_UUID" --dry-run
zsvirt --context lab load-balancer add-nic "$LISTENER_UUID" --load-balancer "$LB_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab load-balancer add-nic "$LISTENER_UUID" --load-balancer "$LB_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run --fields loadBalancerUuid,listenerUuid,nicUuid,member,operationStatus
zsvirt --context lab get load-balancer-listeners --load-balancer "$LB_UUID" -o json
zsvirt --context lab get load-balancer-server-groups --load-balancer "$LB_UUID" -o json
zsvirt --context lab load-balancer remove-nic "$LISTENER_UUID" --load-balancer "$LB_UUID" --nic "$NIC_UUID" --vm "$VM_UUID" --dry-run
zsvirt --context lab delete load-balancer-listener "$LISTENER_UUID" --load-balancer "$LB_UUID" --dry-run
zsvirt --context lab delete load-balancer-server-group "$GROUP_UUID" --load-balancer "$LB_UUID" --dry-run
zsvirt --context lab delete load-balancer "$LB_UUID" --dry-run
```

## Inspect virtual-router routing

List virtual routers and their offerings, then use the router UUID to inspect its attached routing tables. `describe virtual-router` checks each binding against the selected router and reads the exact table UUIDs. An empty `routeTables` list means no visible bindings were returned. If a required lookup fails, the command reports an error.

Use `--route-table` with a table name or UUID to scope route entries. Use the exact UUID for a table whose name is shared. `destination` and `target` come from the management inventory. To verify forwarding, check traffic separately.

```sh
zsvirt --context lab get virtual-routers --all-pages -o json
zsvirt --context lab describe virtual-router "$ROUTER_UUID" -o json --error-format json
zsvirt --context lab get vrouter-route-tables --all-pages -o json
zsvirt --context lab get vrouter-route-entries --route-table "$ROUTE_TABLE_UUID" --all-pages --fields uuid,routeTableUuid,destination,target,distance -o json
```

## Create offerings and update volume metadata

```sh
zsvirt create disk-offering "$DISK_OFFERING" --size 20GiB --sort-key 10 --dry-run
zsvirt create instance-offering "$COMPUTE_OFFERING" --cpu 2 --memory 4GiB --reserved-memory 0 --yes
zsvirt create disk-offering --file "$OFFERING_SPEC" --yes
zsvirt update instance-offering "$COMPUTE_OFFERING" --description "General purpose" --yes
zsvirt update disk-offering "$DISK_OFFERING" --description "Data volume" --yes
zsvirt update volume "$VOLUME_UUID" --uuid-only --description "Application data" --yes
```

An offering file accepts one flat YAML or JSON object or a document with `kind`, `metadata` and `spec`. Use `DiskOffering` with `diskSize`, or use `InstanceOffering` with `cpuNum`, `memorySize` and optional `reservedMemorySize`. Explicit command flags override the file. Capacity accepts whole bytes or binary units. The current API persists custom sort keys on disk offerings. A nonzero sort key for a compute offering is rejected before submission. A volume metadata update verifies its capacity, primary storage, disk offering and VM attachment. If an attachment appears or disappears during that update, the CLI reports an unknown outcome.

## Import and manage image copies

```sh
zsvirt create image --file "$IMAGE_SPEC" --image-storage "$IMAGE_STORAGE_UUID" --dry-run
zsvirt create image --file "$IMAGE_SPEC" --image-storage "$IMAGE_STORAGE_UUID" --yes
zsvirt get images --q "uuid=$IMAGE_UUID" --fields uuid,status,backupStorageStates -o json
zsvirt update image "$IMAGE_UUID" --uuid-only --description "Test image" --yes
zsvirt image sync "$IMAGE_UUID" --image-storage "$IMAGE_STORAGE_UUID" --uuid-only --dry-run -o table --fields imageStoreUuid,scope,operationStatus
zsvirt delete image "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt image recover "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt delete image "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt expunge image "$IMAGE_UUID" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
zsvirt image create-from-volume "$VOLUME_UUID" --name "Data template" --uuid-only --dry-run
zsvirt image create-from-snapshot "$SNAPSHOT_UUID" --name "Snapshot template" --backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --yes
```

Use a flat YAML or JSON image specification with `name` and `url`, or a `kind: Image` document with `metadata` and `spec`. Import requires a destination. Keep private source URLs in a local file. The result and `backupStorageStates` expose storage UUIDs and copy status. Delete selects Ready copies, recovery selects Deleted copies and expunge permanently removes Deleted copies. If a backup storage is omitted, the command selects all eligible copies.

Sync operates on metadata for the entire selected ImageStore. Without `--image-storage`, the CLI requires one known copy. Supply `--image-storage` to select a store explicitly, including when the image's copy record is missing from that store. Sync skips existing copy records. Use `image recover` for an existing Deleted copy. Before submitting, the CLI rechecks the store and selected copy state. After the task, it verifies the selected image's Ready copy on that store.

Both template commands produce a data volume template. Use an Enabled, Ready volume or snapshot. When creating from a volume, you can let the service choose backup storage. Creating from a snapshot requires at least one explicit backup storage. The CLI reads back the resulting Ready copies and verifies the source volume placement and, for snapshots, ownership and tree.

Use `--fields` with `-o table` for image sync, recovery, metadata updates and both template creation commands. For sync, select `imageStoreUuid` and `scope` to see the affected store and its full sync scope. For a template, select `uuid` for the new image and `sourceUuid` for the volume or snapshot.

## Create, attach, grow and detach a data volume

Use a new UUID for creation. Supply a size or a disk offering UUID. To attach or detach, identify the exact VM and volume on the same context. These commands support single-attachment data volumes. Resize accepts bytes or integer binary units such as 16GiB and only grows the volume. After expansion, check that the guest sees the new block device capacity. Use the guest operating system's tools to grow its partition or filesystem as needed.

Use `describe volume` to read the exact capacity in bytes and resolve its VM, primary storage and disk offering.

When explicitly selecting LocalStorage, add `--host "$HOST_UUID"`. The host must be enabled, connected and in a cluster attached to the selected primary storage. After creation, the CLI verifies the volume's storage and host association.

With `--uuid-only -o json`, creation requires `--dry-run` or `--yes` and returns `operation: create-volume`, `targetUuid` and `status`. The `uuid` field appears after the CLI confirms the detached data volume and checks its size and placement. If readback cannot confirm the change, inspect the supplied UUID before retrying.

Use `--tag` with an existing simple tag UUID and `--user-tag` with literal text. Both are repeatable. The selected context needs read access to the tag definitions and volume tag bindings. The CLI checks both kinds of binding on the new volume, using the request deadline if a tag binding is still being applied. `--system-tag` passes creation options to the server, which may consume them during creation. Select a LocalStorage host through `--host` and `--primary-storage`.

```sh
zsvirt --context lab create volume example-data --resource-uuid "$VOLUME_UUID" --size 8GiB --primary-storage "$STORAGE_UUID" --dry-run
zsvirt --context lab create volume example-data --resource-uuid "$VOLUME_UUID" --size 8GiB --uuid-only --dry-run -o json --error-format json
zsvirt --context lab create volume example-data --resource-uuid "$VOLUME_UUID" --size 8GiB --tag "$TAG_UUID" --user-tag example-owner --dry-run
zsvirt --context lab get user-tags --resource "$VOLUME_UUID" --all-pages -o json
zsvirt --context lab volume attach "$VOLUME_UUID" --instance "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab describe volume "$VOLUME_UUID" --uuid-only -o json
zsvirt --context lab volume resize "$VOLUME_UUID" --uuid-only --size 16GiB --dry-run -o table --fields uuid,sizeBytes,operationStatus
zsvirt --context lab volume detach "$VOLUME_UUID" --instance "$VM_UUID" --uuid-only --dry-run
zsvirt --context lab instance attach-volume "$VM_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab instance detach-volume "$VM_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
```

Use `--yes` after reviewing the target. Detach confirms the volume is still readable and has no VM binding. A timeout or conflicting readback requires checking the same UUIDs before retrying.

### Grow the root disk of a stopped VM

Use the UUID of the VM's ready root volume. Pass `--instance` to pin the expected owner. The CLI requires the VM to be stopped and checks that the VM itself reports that volume as its root disk. The requested increase must be at least 4 MiB. The service aligns the total capacity up to 4 MiB, and the preview displays that aligned size in bytes. Immediately before submission, the CLI checks the VM state, volume ownership, and capacity again. It skips submission if the volume has already reached the target capacity. After the task completes, the CLI verifies the aligned capacity and reads back the relationship from the VM and volume inventories. Check the new block device capacity in the guest after starting the VM.

```sh
zsvirt --context lab get disks --vm "$VM_UUID" --fields uuid,type,sizeBytes -o json
zsvirt --context lab volume resize "$ROOT_VOLUME_UUID" --instance "$VM_UUID" --uuid-only --size 24GiB --dry-run
zsvirt --context lab describe volume "$ROOT_VOLUME_UUID" --uuid-only -o json
```

### Delete or recover a data volume

`delete volume` requires a detached data volume and follows the server's deletion policy. It reads back either the `Deleted` record or its absence. Recovery is available while the record is `Deleted`. `volume recover` reads back `Ready` or `NotInstantiated` on the same UUID. `expunge volume` requires `Deleted` status and verifies that the UUID is no longer readable after permanent removal.

```sh
zsvirt --context lab delete volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab get volumes -q "uuid=$VOLUME_UUID" --fields uuid,status,vmInstanceUuid -o json
zsvirt --context lab volume recover "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab expunge volume "$VOLUME_UUID" --uuid-only --dry-run
```

## Add and attach storage

```sh
zsvirt primary-storage add-local example-local --zone "$ZONE_UUID" --url "$LOCAL_STORAGE_PATH" --dry-run
zsvirt primary-storage add-nfs example-nfs --zone "$ZONE_UUID" --url "$NFS_EXPORT" --resource-uuid "$PRIMARY_STORAGE_UUID" --dry-run
zsvirt primary-storage attach-cluster "$PRIMARY_STORAGE_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
zsvirt get primary-storages -q "uuid=$PRIMARY_STORAGE_UUID" --fields uuid,type,zoneUuid,attachedClusterUuids -o json
zsvirt update primary-storage "$PRIMARY_STORAGE_UUID" --description "Example NFS export" --uuid-only --dry-run
zsvirt primary-storage detach-cluster "$PRIMARY_STORAGE_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run
zsvirt delete primary-storage "$PRIMARY_STORAGE_UUID" --uuid-only --dry-run
zsvirt backup-storage add-image-store example-images --hostname "$IMAGE_STORAGE_HOST" --url "$IMAGE_STORAGE_PATH" --password-file "$SSH_PASSWORD_FILE" --dry-run
zsvirt backup-storage attach-zone "$IMAGE_STORAGE_UUID" --zone "$ZONE_UUID" --uuid-only --dry-run
zsvirt get image-storages -q "uuid=$IMAGE_STORAGE_UUID" --fields uuid,type,attachedZoneUuids -o json
zsvirt update backup-storage "$IMAGE_STORAGE_UUID" --description "Example image store" --uuid-only --dry-run
zsvirt backup-storage detach-zone "$IMAGE_STORAGE_UUID" --zone "$ZONE_UUID" --uuid-only --dry-run
zsvirt delete backup-storage "$IMAGE_STORAGE_UUID" --uuid-only --dry-run
```

Local primary storage uses an absolute host path. NFS uses `host:/export`. Primary storage and its cluster must share a Zone. Backup storage attaches directly to a Zone. The CLI reads back the updated attachment and checks that other attachments are unchanged. Detach storage and remove its dependent data before deleting it. The command checks volume and snapshot references on primary storage and image and volume backup references on backup storage.

Add, attach, detach and update commands accept `--fields` with table output. Use `operationStatus` for the action result and `status` for the storage inventory state. A preview shows available request values. After a confirmed change the table shows the verified inventory and the selected cluster or Zone UUID where applicable.

```sh
zsvirt primary-storage attach-cluster "$PRIMARY_STORAGE_UUID" --cluster "$CLUSTER_UUID" --uuid-only --dry-run --fields uuid,clusterUuid,attachedClusterUuids,operationStatus
zsvirt backup-storage detach-zone "$IMAGE_STORAGE_UUID" --zone "$ZONE_UUID" --uuid-only --dry-run --fields uuid,zoneUuid,attachedZoneUuids,operationStatus
```

ImageStore SSH credentials can be read with `--password-file` or `--password-stdin`. A write with `--password-stdin` requires `--yes`. Use `--import-images` to import existing images from the store. Preview and operation results omit the connection details and storage path.

## Back up and recover a volume or VM

Use an enabled, connected image store for volume and VM backups. The source VM must be Running or Paused when creating either backup. For a volume backup, select an attached, non-shareable volume. A VM backup covers the eligible root and data volumes. Its group UUID is distinct from the UUID of each volume backup. The creation result returns the appropriate UUID for readback or recovery. An explicit `--resource-uuid` lets a script keep that identity across retries.

A create-from-backup operation provisions a new VM. Use `--l3-network` for basic L3 networks or native port groups, or `--port-group` for native port groups. To restore a VM without NICs, use `--no-network` with the destination cluster and root primary storage UUIDs. Select a compute offering or set both `--cpu` and `--memory`. A revert operation overwrites the original VM's disks and requires the original VM UUID and Stopped state. The CLI checks the backup group and ready copies, then reads back VM and volume identities. It also checks each requested basic L3 NIC or verifies the empty NIC list for an isolated VM. Verify guest data separately.

Use `--fields` with `-o table` to choose backup and restore columns. VM backup preview shows the planned group and source VM. A successful VM backup shows one row per verified member in backup UUID order. Select `groupUuid`, `uuid` and `volumeUuid` for the group, member and source volume. Restore commands show one row for the target VM, with `groupUuid` identifying its source backup group.

Deleting a volume backup asks the server to preserve dependencies in its backup chain. Use `delete vm-backup` with the group UUID to request cleanup of all its members. The CLI independently checks the group and its original member UUIDs after the job. A result with `retained: true` reports `Deleted` records still visible in inventory. An absent record confirms management-plane removal. If a partial cleanup leaves data backups without the root member, inspect and clean up the remaining volume backups individually. For writes, replace `--dry-run` with `--yes` once confirmed. If an operation has an unknown result, query its returned backup, group or VM UUID before retrying.

```sh
zsvirt --context lab volume backup "$VOLUME_UUID" --backup-storage "$STORE_UUID" --name example-volume --resource-uuid "$BACKUP_UUID" --mode full --dry-run
zsvirt --context lab instance backup "$VM_UUID" --backup-storage "$STORE_UUID" --name example-vm --resource-uuid "$BACKUP_GROUP_UUID" --dry-run -o table --fields groupUuid,vmUuid,operationStatus
zsvirt --context lab get volume-backups -q "groupUuid=$BACKUP_GROUP_UUID" --all-pages -o json
zsvirt --context lab instance create-from-backup "$BACKUP_GROUP_UUID" --name recovered-copy --resource-uuid "$NEW_VM_UUID" --instance-offering "$OFFERING_UUID" --port-group "$PORT_GROUP_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab instance create-from-backup "$BACKUP_GROUP_UUID" --name basic-copy --resource-uuid "$NEW_VM_UUID" --instance-offering "$OFFERING_UUID" --l3-network "$BASIC_L3_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab instance create-from-backup "$BACKUP_GROUP_UUID" --name isolated-copy --resource-uuid "$NEW_VM_UUID" --instance-offering "$OFFERING_UUID" --no-network --cluster "$CLUSTER_UUID" --primary-storage "$PRIMARY_STORAGE_UUID" --strategy CreateStopped --dry-run
zsvirt --context lab instance revert-backup "$BACKUP_GROUP_UUID" --instance "$VM_UUID" --dry-run
zsvirt --context lab delete volume-backup "$BACKUP_UUID" --volume "$VOLUME_UUID" --dry-run
zsvirt --context lab delete vm-backup "$BACKUP_GROUP_UUID" --instance "$VM_UUID" --dry-run
```

## Insert or eject ISO media

Use the VM and CD-ROM UUIDs to select the drive. Mount only a Ready, Enabled ISO. Ejection checks the drive and mounted media and reads back the drive after the operation. A non-ISO occupant or an ambiguous drive selection requires a new lookup before retrying.

```sh
zsvirt --context lab get cdroms --vm "$VM_UUID" -o json
zsvirt --context lab instance attach-iso "$VM_UUID" --cdrom "$CDROM_UUID" --iso "$ISO_UUID" --uuid-only --dry-run -o table --fields cdromUuid,requestedIsoUuid,operationStatus
zsvirt --context lab instance detach-iso "$VM_UUID" --cdrom "$CDROM_UUID" --iso "$ISO_UUID" --uuid-only --dry-run
```

## Work with snapshots and snapshot groups

Snapshot creation requires a Ready volume. For a snapshot group, the CLI resolves the VM’s Ready root volume. The CLI generates a new UUID unless you specify `--resource-uuid`. After an unknown result, use the returned UUID for readback before creating again. `--with-memory` requires a Running or Paused VM and server support for memory snapshots.

Recovery overwrites disk contents. Stop every VM attached to a volume before reverting its snapshot. The group command checks the VM, its root volume and all current group members, then verifies each disk result. Volume readback verifies the latest snapshot and the current tree. Check guest data separately. Deletion requires a Ready leaf snapshot and uses single-snapshot scope. Deleting a group member can affect the group's availability. Group deletion verifies each member result and reads back removal of the group and its snapshots.

```sh
zsvirt --context lab snapshot create "$VOLUME_UUID" --name before-change --resource-uuid "$SNAPSHOT_UUID" --uuid-only --dry-run -o table --fields uuid,volumeUuid,operationStatus
zsvirt --context lab snapshot revert "$SNAPSHOT_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab delete snapshot "$SNAPSHOT_UUID" --volume "$VOLUME_UUID" --uuid-only --dry-run
zsvirt --context lab snapshot create-group "$VM_UUID" --name before-change --resource-uuid "$GROUP_UUID" --uuid-only --dry-run
zsvirt --context lab snapshot revert-group "$GROUP_UUID" --instance "$VM_UUID" --dry-run
zsvirt --context lab delete snapshot-group "$GROUP_UUID" --instance "$VM_UUID" --dry-run
```

## Observe image, volume and job state

`wait image` and `wait volume` accept a state or status. `wait long-job` defaults to `Succeeded` and can follow a known job UUID in an authorized context. On a terminal mismatch it returns a conflict exit code and an observed state in JSON or YAML. Further reads use the resolved UUID. Job payloads and results are omitted.

```sh
zsvirt --context lab wait image "$IMAGE_UUID" --uuid-only --for Ready -o json --error-format json
zsvirt --context lab wait volume "$VOLUME_UUID" --uuid-only --for Ready -o json --error-format json
zsvirt --context lab wait long-job "$JOB_UUID" --uuid-only --timeout 2m -o json --error-format json
```

## Resume or clean a long job

Use `job resume` for a Suspended job that supports resume. The result reports the observed job state after the API action. To verify completion, wait for a terminal state. `job clean` operates on Canceling jobs that support cleanup and reads back Canceled. A job-action dry run makes no server request. After a timeout, query the same job UUID before retrying.

After resuming an interrupted ImageStore upload job, continue the file transfer through the upload interface from the recorded offset and wait for `Succeeded`.

Use `describe long-job` with an exact UUID to read job metadata. Select a subset with `--fields`. The available fields omit job input and result payloads.

```sh
zsvirt --context lab describe long-job "$JOB_UUID" --fields uuid,state,jobName -o json
zsvirt --context lab get long-jobs -q "uuid=$JOB_UUID" -o json --error-format json
zsvirt --context lab job resume "$JOB_UUID" --uuid-only --dry-run
zsvirt --context lab job resume "$JOB_UUID" --uuid-only --yes -o json --error-format json
zsvirt --context lab wait long-job "$JOB_UUID" --uuid-only --for Succeeded -o json --error-format json
```

## Read cloud usage

`monitor usage` reports allocation capacity and host utilization. Capacity includes CPU in vCPU, memory in bytes, and logical and physical primary storage in bytes. ZSVirt determines the 15-minute sampling window using the management server's clock. Host load uses the latest matching CPU and memory sample from connected hosts and includes the sample time, connected host count and paired sample count. Unavailable samples and percentages with a zero denominator are `null`.

```sh
zsvirt --context lab monitor usage --section capacity -o json --error-format json
zsvirt --context lab monitor usage --section load -o json --error-format json
```

## Create or remove a monitoring alarm

```sh
zsvirt create alarm example-idle --namespace ZStack/VM --metric CPUIdleUtilization --operator LessThanOrEqualTo --threshold 10 --period 60 --label "VMUuid=$VM_UUID" --action "$SNS_ACTION_UUID:sns" --resource-uuid "$ALARM_UUID" --dry-run
zsvirt get alarms -q "uuid=$ALARM_UUID" --fields uuid,namespace,metricName,threshold,period,state -o json
zsvirt delete alarm "$ALARM_UUID" --uuid-only --dry-run
```

Specify a threshold explicitly. Zero is valid. Use metric labels in `key=value` form and action UUIDs for existing notification targets. A bare action UUID selects `sns`. A preview reads each SNS topic by UUID with the selected context. The server validates metric names, periods and notification targets when creating the alarm. After creation, the CLI checks the threshold and bindings in the alarm inventory. An explicit empty label value (`key=`) must be read back as an empty string. Actual notification delivery can be verified in the deployment.

## Review audit and event metadata

Audit records, events and global configuration metadata use numeric IDs for pagination. The CLI requests the selected metadata and the fields needed for pagination and grouping. Audit queries that include `operatorAccountUuid` or `resourceName` use local filtering for compatibility with deployments that return those fields only in full records. Output is limited to metadata. Use an account that is authorized to read these resource types.

```sh
zsvirt --context lab get audits --all-pages --limit 20 --fields id,apiName,resourceUuid,success -o json --error-format json
zsvirt --context lab get events --limit 20 --fields id,namespace,name,createTime -o json --error-format json
zsvirt --context lab get global-configs --fields id,category,name -o json --error-format json
```

## Manage native accounts and roles

On deployments with native account groups, use `get account-groups` to look up group, parent and root UUIDs. `describe account-group` lists direct members and directly granted roles. Add `--include-inherited-roles` to see each inherited grant with the UUID of its parent group. These queries return identity metadata and use the selected context's permissions.

```sh
zsvirt --context lab get account-groups --all-pages --fields uuid,name,parentUuid,rootGroupUuid -o json
zsvirt --context lab describe account-group "$ACCOUNT_GROUP_UUID" --uuid-only --include-inherited-roles -o json
```

Use `describe account` to see an account's direct role grants. With `--include-inherited-roles`, the response also includes each inherited grant's `sourceGroupUuid`. The same role can appear under several sources. The response contains role and group UUIDs.

An access denial returns `authentication_failed` and exit code 3. The same result applies to a permission failure reported by an asynchronous task.

```sh
zsvirt --context lab describe account "$ACCOUNT_UUID" --uuid-only --include-inherited-roles -o json
```

Create a native root account group by leaving out `--parent`. For a child group, pass the exact parent UUID. `update account-group` changes the name or description and verifies that the hierarchy is preserved. Use a fixed `--resource-uuid` for creation so you can read it back if the server reports a failed move to the parent.

```sh
zsvirt --context lab create account-group example-root --resource-uuid "$ROOT_GROUP_UUID" --dry-run
zsvirt --context lab create account-group example-child --parent "$ROOT_GROUP_UUID" --resource-uuid "$ACCOUNT_GROUP_UUID" --dry-run
zsvirt --context lab update account-group "$ACCOUNT_GROUP_UUID" --uuid-only --description 'Example description' --dry-run
zsvirt --context lab delete account-group "$ACCOUNT_GROUP_UUID" --uuid-only --dry-run
```

Deletion checks for child groups, direct members, direct roles and directly shared resources. The service deletes groups recursively, so coordinate changes to the group or its grants before confirming deletion. Use `--yes` to confirm a verified preview in a script.

Use a saved administrator context. Supply account passwords through stdin or a private file. Stdin is read through EOF. The CLI hashes the supplied password for the management API. To verify access after a change, log in separately as the account and revoke that session when finished.

Use an exact role and account UUID for a direct grant. Detaching a direct grant preserves any inherited access. Customized roles accept a JSON array of native statements. The example grants permission to query accounts, which still depends on the manager's scope rules. The file can contain statement objects or native statement strings. The effect is `Allow` or `Exclude`. Updating with `--statements-file` replaces the entire role policy set. An empty array clears it.

Identity deletion uses Permissive mode and checks attached roles and owned resources. Role deletion also checks direct grants to account groups, including groups with no members. The selected context must be able to read those grants. Review each preview before confirming with `--yes`. The pinned ZSVirt service exposes native accounts and embedded role statements. Standalone users and policies, IAM2 organizations and IAM2 projects require their corresponding service APIs.

```sh
zsvirt --context lab create account example-operator --resource-uuid "$ACCOUNT_UUID" --password-stdin --dry-run
printf '%s' "$ACCOUNT_PASSWORD" | zsvirt --context lab create account example-operator --resource-uuid "$ACCOUNT_UUID" --password-stdin --yes
zsvirt --context lab update account "$ACCOUNT_UUID" --description 'Example account' --dry-run
zsvirt --context lab create role example-reader --resource-uuid "$ROLE_UUID" --statements-file "$STATEMENTS_FILE" --dry-run
zsvirt --context lab get roles -q "uuid=$ROLE_UUID" --fields uuid,name,policies -o json
zsvirt --context lab role attach-account "$ROLE_UUID" --account "$ACCOUNT_UUID" --uuid-only --dry-run
zsvirt --context lab role detach-account "$ROLE_UUID" --account "$ACCOUNT_UUID" --uuid-only --dry-run
zsvirt --context lab delete role "$ROLE_UUID" --uuid-only --dry-run
zsvirt --context lab delete account "$ACCOUNT_UUID" --uuid-only --dry-run
```

```json
[
  {
    "name": "query-account",
    "effect": "Allow",
    "actions": ["org.zstack.header.identity.APIQueryAccountMsg"]
  }
]
```

## Read tags and set a global configuration key

Query tag patterns with `get tags`. For a configuration change, select the exact category and name. Send sensitive values through `--value-stdin` with `--yes`. The value is read through EOF, including any trailing newline. Before submitting, the CLI checks the key's identity and readable value again, including with `--yes`. If either changes, it returns a conflict. Preview and result output contain the key and status. If the manager masks or transforms a value, use an authorized readback before repeating a write.

```sh
zsvirt --context lab get tags --all-pages --fields uuid,name,type -o json
zsvirt --context lab get user-tags --resource "$VM_UUID" --all-pages --fields uuid,resourceUuid,tag -o json
zsvirt --context lab get global-configs --category "$CATEGORY" --fields category,name,description -o json
zsvirt --context lab global-config set "$CATEGORY.$KEY" --value-stdin --dry-run -o json
zsvirt --context lab global-config set "$CATEGORY.$KEY" --value-stdin --dry-run --fields category,name,operationStatus
printf '%s' "$NEW_VALUE" | zsvirt --context lab global-config set "$CATEGORY.$KEY" --value-stdin --yes -o json
```

Use `get user-tags --resource "$VM_UUID"` to read bindings applied by options such as `create instance --user-tag`. The response includes each binding UUID and its resource UUID. Use `get tags` for the tag definitions.

## Query with ZQL

Pass the statement as one argument. `zql` defaults to JSON and preserves the server's result sets, including counts, `returnWith` and exact JSON numbers. The selected context supplies the credentials. The service checks permissions and parses `query`, `count`, `sum` and `search`. The CLI rejects nested `getapi` calls before contacting the service. Select the fields you need and use `limit` to keep results bounded.

```sh
zsvirt --context lab --error-format json zql 'query vmInstance.uuid,name limit 5; count vmInstance' --request-timeout 30s
```

## Logout

Use `zsvirt --context lab logout` to revoke the account session and clear local credentials. An access-key logout clears the local context credentials. Key revocation is managed by the server.

[Command reference](reference/commands.md) · [Script examples](../examples/README.en.md)
