# ZSVirt.PowerCLI

[English](README.md) · [简体中文](README.zh-CN.md)

ZSVirt.PowerCLI requires PowerShell 7.4 or later. It uses the `zsvirt` JSON and exit-code contracts. Online operations require a CLI build with the SDK management transport and startup receipt support.

## Import from source

Build a compatible CLI and provide its absolute path. The Windows executable is `zsvirt.exe`.

```powershell
$executable = if ($IsWindows) { 'zsvirt.exe' } else { 'zsvirt' }
$env:ZSVIRT_CLI_PATH = (Resolve-Path "./.local/bin/$executable").Path
Import-Module ./powershell/module/ZSVirt.PowerCLI.psd1

$server = Connect-ZSVirtServer -Server https://manager.example.test -Credential (Get-Credential)
try {
    Get-ZSVirtVM -Server $server | Select-Object Name,NumCpu,MemoryGB,PowerState,Id
} finally {
    Disconnect-ZSVirtServer -Server $server
}
```

Each connection uses an isolated CLI configuration and an explicit context. The module checks the pinned CLI path and SHA-256 before making requests. The module passes the account password or access key secret via stdin. Set `ZSVIRT_CA_FILE` before connecting to a system that uses a private CA.

For AK/SK authentication, `-ApiTimeZone` applies an IANA time zone to the signed `Date` header for that connection. Omit it to use the CLI host's local zone. If the client and manager use different signing time zones, specify the zone the manager accepts. An invalid name is rejected before a signed request. Supply the access key secret as a `SecureString`.

```powershell
$server = Connect-ZSVirtServer -Server https://manager.example.test -AccessKeyId $accessKeyId -AccessKeySecret $secureSecret -ApiTimeZone Asia/Shanghai
```

## Import from a Windows candidate

Extract the Windows x64 PowerShell candidate and run `Import-Module ./module/ZSVirt.PowerCLI.psd1` from the extracted root. Its compatibility manifest is `./compatibility/ZSVirt.PowerCLI.Compatibility.psd1`. A packaged connection checks the bundled CLI version, commit, and digest.

## Install a stable ZIP offline

Verify `SHA256SUMS.sig` using the trusted release key, then check the ZIP against its entry in `SHA256SUMS` before extracting the installer. Set `$archive` to the original PowerShell ZIP, `$digest` to its SHA-256 from the signed manifest, and `$installer` to the extracted `Install-Offline.ps1`. Run the installer in PowerShell 7.4 or later on Windows x64. [Release signature instructions](../README.md#configure-release-signing)

```powershell
$manifest = & $installer -Archive $archive -ArchiveSha256 $digest
Import-Module -Name $manifest
```

Installation uses the current user's `Documents/PowerShell/Modules/ZSVirt.PowerCLI/<version>` directory. Pass `-ModuleDirectory` to stage the same layout in an explicit location. Save the returned manifest path for that version. [PowerShell module paths](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_psmodulepath?view=powershell-7.4)

Install a newer stable ZIP to add it alongside existing versions. To roll back, open a fresh session, import the previous version by its manifest path, and reconnect. To remove an offline installation, close sessions using it and remove the exact directory containing the manifest returned by the installer. For a prerelease ZIP, use the direct import above.

## Install from a PowerShell repository

Stable release candidates include `ZSVirt.PowerCLI.VERSION.nupkg` alongside the offline ZIP. The candidate workflow imports it from a temporary local PowerShell repository and includes it in the signed `SHA256SUMS`. Once a version is published to your PowerShell repository, install it on Windows x64 using PowerShell 7.4 or later.

```powershell
Find-PSResource -Name ZSVirt.PowerCLI -Repository $repository
Install-PSResource -Name ZSVirt.PowerCLI -Version $version -Repository $repository -Scope CurrentUser
$module = Import-Module ZSVirt.PowerCLI -RequiredVersion $version -PassThru
```

Import the bundled compatibility manifest explicitly in a separate session when a script needs legacy cmdlet names. Use the installed module's directory to locate it.

```powershell
$module = Get-Module -ListAvailable ZSVirt.PowerCLI | Where-Object Version -eq ([version]$version) | Select-Object -First 1
Import-Module (Join-Path $module.ModuleBase 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1')
```

### Update, roll back or uninstall

An update installs a newer version alongside the previous one. Open a fresh PowerShell session to use the updated module and reconnect to select its bundled CLI. [Microsoft PowerShell update behavior](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.psresourceget/update-psresource)

```powershell
Update-PSResource -Name ZSVirt.PowerCLI -Repository $repository -Scope CurrentUser
```

To roll back, start a fresh session and import the previous installed version. Reconnect after import.

```powershell
Import-Module ZSVirt.PowerCLI -RequiredVersion $previousVersion
```

Exit sessions that use the version you want to uninstall, then remove that version.

```powershell
Uninstall-PSResource -Name ZSVirt.PowerCLI -Version $removeVersion -Scope CurrentUser
```

## Browse typed inventory

Use `-Name` for a wildcard and `-Id` for exact resource UUIDs. Inventory includes zones, compute and disk offerings, primary and image storage, vSwitches, port groups, IP ranges, accounts, identity roles, security groups, VIPs, load balancers, listeners and server groups. Storage objects expose byte counts and GiB where available. Role queries expose role metadata.

Pass live parent objects to follow relationships on their owning connection. The module checks each returned child's parent UUID. An explicit `-Server` must identify the same connection.

```powershell
$zone = Get-ZSVirtZone -Id $zoneId -Server $server
Get-ZSVirtCluster -Zone $zone -Server $server
$zone | Get-ZSVirtPrimaryStorage
$zone | Get-ZSVirtVSwitch | Get-ZSVirtPortGroup | Get-ZSVirtIPRange
$zone | Get-ZSVirtL2Network | Get-ZSVirtL3Network | Get-ZSVirtIPRange
Get-ZSVirtVip -Id $vipId -Server $server | Get-ZSVirtLoadBalancer | Get-ZSVirtLoadBalancerListener
```

The L2 and L3 pipeline uses the generic network inventory. L2 objects expose the reported `VirtualNetworkId`. L3 objects expose their `L2NetworkId`, which the module checks before passing them downstream.

`Get-ZSVirtCluster -Zone` accepts one or more live zone objects. `Get-ZSVirtImage -MediaType` accepts one or more reported media types and can be combined with `-Name` or `-Id`.

```powershell
Get-ZSVirtImage -MediaType ISO,RootVolumeTemplate -Server $server
```

Use `Get-ZSVirtAccountGroup` to query the native account group hierarchy. `-IncludeAccess` adds `Members` and `DirectRoles`. `-IncludeInheritedRoles` also fills `InheritedRoleGroups`, with each grant attributed to its source group.

```powershell
Get-ZSVirtAccountGroup -Server $server -Id $groupId -IncludeInheritedRoles
```

Use `Get-ZSVirtAccount -IncludeRoleGrants` to add `DirectRoleGrants` to the account object. `-IncludeInheritedRoles` also fills `InheritedRoleGrants`, preserving each role UUID and its `sourceGroupUuid`.

```powershell
Get-ZSVirtAccount -Server $server -Id $accountId -IncludeInheritedRoles
```

## Native VM lifecycle

Use `Get-ZSVirtVM -Id $vmId -Detail -Server $server` to read one VM with its host, image, compute offering and L3 network IDs. It adds the available related names and `Warnings` for unreadable relationships. The returned object works in the same VM pipelines as ordinary inventory.

`Start-ZSVirtVM`, `Stop-ZSVirtVM`, `Restart-ZSVirtVM`, `Suspend-ZSVirtVM`, and `Resume-ZSVirtVM` accept a live VM on the pipeline, an exact `-Name`, or an exact `-Id`. Each action supports `-WhatIf` and `-Confirm`. A successful result comes from the same connection, at the expected state. Use `Wait-ZSVirtVM` for a separate read-only observation. It waits for `Running` by default. Use `-State` to select another state.

Stop, restart, suspend, resume and `Wait-ZSVirtVM` accept `-PollSeconds` from 1 to 60 for state readback. `Wait-ZSVirtVM` polls every two seconds by default. Use `-StopHA` to request a complete stop of an HA VM, or `-StopHA:$false` to send an explicit false. The stop defaults to the CLI's `--stop-ha=true` when the switch is omitted.

```powershell
$vm = Get-ZSVirtVM -Id $vmId -Server $server
$vm | Stop-ZSVirtVM -WhatIf
$stopped = $vm | Stop-ZSVirtVM -Confirm -TimeoutSeconds 120
if ($stopped) { $stopped | Wait-ZSVirtVM -State Stopped -TimeoutSeconds 30 -PollSeconds 2 }
$vm | Stop-ZSVirtVM -StopHA -PollSeconds 2 -WhatIf
```

The example needs a running VM that you may stop. If a write times out, query the same VM with `Get-ZSVirtVM -Id $vmId -Server $server` before deciding whether to retry.

`New-ZSVirtVM` accepts exact UUIDs or live image, instance offering, and network objects from the selected connection. Use `-L3Network` for a basic L3 or native port group, or `-PortGroup` for a native port group. The module verifies the network and backing L2 and checks the object's Zone. Choose an `-InstanceOffering` or specify both `-NumCpu` and `-MemoryGB`.

Use `-State Stopped` or `-Strategy CreateStopped` to create a stopped VM. `-State Running` selects `InstantStart`. Set `-PollSeconds` to control the interval between VM state checks. Omitting `-Id` generates a fresh resource UUID. Use `-Id` or its alias `-ResourceId` to use the same UUID for preview, creation and readback.

`Set-ZSVirtVM` accepts `-Name`, `-Description`, `-NumCpu`, and `-MemoryGB`. Memory values are in GiB and must convert exactly to whole bytes. A stopped VM supports increasing and decreasing its capacity. Increasing CPU or memory on a running VM requires the corresponding hot-plug support. Both cmdlets read back the requested sizes on the same connection.

`Remove-ZSVirtVM` follows server deletion policy and requires a stopped VM. Use `Restore-ZSVirtVM` for a VM still in `Destroyed`. `Remove-ZSVirtVM -Permanent` expunges a destroyed VM. These native commands support `-WhatIf` and `-Confirm`. The confirmation identifies the VM, its state and its root volume when available. If either the state or root volume changes before submission, the command returns a conflict.

For removal or recovery, use `-PollSeconds` to set the readback interval within `-TimeoutSeconds`. Removal accepts the server policy's terminal state. Permanent removal requires the UUID to be absent. A readback timeout means the outcome is unknown.

After a delete, recovery or permanent removal, previously returned VM objects on that connection become stale. Use the object returned by `Restore-ZSVirtVM` or query `Get-ZSVirtVM -Id $vmId -Server $server` again. If the operation outcome is unknown, query the same UUID before deciding whether to retry.

```powershell
New-ZSVirtVM -Server $server -Name 'example-vm' -Id $vmId -Image $imageId -InstanceOffering $offeringId -PortGroup $groupId -Strategy CreateStopped -WhatIf
$image = Get-ZSVirtImage -Id $imageId -Server $server
$group = Get-ZSVirtL3Network -Id $groupId -Server $server
$offering = Get-ZSVirtInstanceOffering -Id $offeringId -Server $server
New-ZSVirtVM -Server $server -Name 'example-vm' -ResourceId $vmId -Image $image -InstanceOffering $offering -L3Network $group -State Stopped -PollSeconds 2 -WhatIf
$vm = Get-ZSVirtVM -Id $vmId -Server $server
$vm | Set-ZSVirtVM -Description 'Example VM' -WhatIf
$vm | Remove-ZSVirtVM -WhatIf
```

Use `-NoNetwork` with the exact `-ClusterId` and `-PrimaryStorageId` to create a VM without a network adapter. This parameter set is mutually exclusive with `-PortGroup`. The cluster and root primary storage must share a Zone, be enabled, and be attached to each other. The primary storage must be connected.

```powershell
New-ZSVirtVM -Server $server -Name 'isolated-vm' -Id $vmId -Image $imageId -NumCpu 2 -MemoryGB 1.5 -NoNetwork -ClusterId $clusterId -PrimaryStorageId $storageId -Strategy CreateStopped -WhatIf
$vm | Set-ZSVirtVM -NumCpu 4 -MemoryGB 2.25 -WhatIf
```

Use `-DataDiskTemplate` with one or more data volume template UUIDs or live image objects from the selected connection. The CLI verifies template readiness and reads back the source and capacity of the created disks.

After deployment, `Get-ZSVirtHardDisk` exposes the source image or template UUID in `RootImageId` when the service reports it.

```powershell
$dataTemplate = Get-ZSVirtImage -Server $server -Id $dataTemplateId
New-ZSVirtVM -Server $server -Name 'templated-vm' -Id $vmId -Image $imageId -DataDiskTemplate $dataTemplate -InstanceOffering $offeringId -NoNetwork -ClusterId $clusterId -PrimaryStorageId $storageId -Strategy CreateStopped -WhatIf
Get-ZSVirtVM -Server $server -Id $vmId | Get-ZSVirtHardDisk | Select-Object Id,VMId,RootImageId,CapacityBytes
```

## Clone or migrate a VM

`Copy-ZSVirtVM` and `Move-ZSVirtVM` accept live VM objects and preserve their owning connection. Both support `-WhatIf` and `-Confirm`. Use `-Full` to clone the data disks. `-Strategy CreateStopped` keeps the new VM stopped. For storage migration, `-WithDataVolumes` and `-WithSnapshots` default to true. Review the CLI manual before excluding snapshots.

The service can retain the source root disk snapshot or source VM snapshot group created during a copy. Verify the source UUID and retention requirements before removing it.

```powershell
$vm | Copy-ZSVirtVM -Name 'example-clone' -Strategy CreateStopped -Full -WhatIf
$vm | Move-ZSVirtVM -DestinationHostId $hostId -WhatIf
$vm | Move-ZSVirtVM -PrimaryStorageId $storageId -WhatIf
```

## Native network adapter operations

Pipe a live VM into `New-ZSVirtNetworkAdapter` or a live adapter into `Remove-ZSVirtNetworkAdapter`. For attachment, use the exact `-PortGroupId` and `-VSwitchId` pair, or supply `-L3Network` with a live network object or an exact UUID for a basic L3 or native port group. For detachment, the module reads the adapter's L3 binding when you omit the two native UUID flags. Use `-VM` to verify the expected VM and connection. The new adapter's output includes its owning VM and resolved binding.

You can pass the VM UUID directly when adding a network adapter. When removing an adapter by NIC UUID, supply `-VM` as an exact UUID or a live VM object. The lookup filters by both identities on the selected connection.

Use `-StaticIP`, `-DriverType` and `-MacAddress` to request adapter settings. A static IP or custom MAC requires a single VM per invocation. `-WhatIf` shows the requested change without submitting it. With confirmation, the CLI verifies the requested values against the new adapter in management inventory.

```powershell
$vm | New-ZSVirtNetworkAdapter -PortGroupId $groupId -VSwitchId $switchId -WhatIf
$network = Get-ZSVirtL3Network -Id $groupId -Server $server
$vm | New-ZSVirtNetworkAdapter -L3Network $network -WhatIf
$vm | New-ZSVirtNetworkAdapter -PortGroupId $groupId -VSwitchId $switchId -StaticIP '192.0.2.11' -DriverType virtio -MacAddress '02:00:00:00:00:11' -WhatIf
$adapter | Remove-ZSVirtNetworkAdapter -PortGroupId $groupId -VSwitchId $switchId -WhatIf
$adapter | Remove-ZSVirtNetworkAdapter -VM $vm -WhatIf
New-ZSVirtNetworkAdapter $vmId -L3Network $groupId -Server $server -WhatIf
Remove-ZSVirtNetworkAdapter $nicId -VM $vmId -Server $server -WhatIf
```

## Native data volume operations

`Get-ZSVirtVolume` can combine UUIDs, name patterns, and attachment state. `-Exact` matches literal, case-sensitive names. `-Attached` and `-Unattached` are mutually exclusive. Volume and hard disk objects expose the Boolean property `Attached`.

```powershell
Get-ZSVirtVolume -Attached -Server $server
Get-ZSVirtVolume -Unattached -Server $server
Get-ZSVirtVolume -Id $volumeId -Name 'example-*' -Attached -Server $server
```

Create a data volume with `New-ZSVirtVolume` and attach it with `Add-ZSVirtHardDisk`. Supply the volume and VM as live objects or exact UUIDs, or pipe a VM and specify `-VolumeId`. `Remove-ZSVirtHardDisk` detaches the disk and preserves the volume. `-VM` adds an explicit ownership check. Grow an attached disk with `Set-ZSVirtHardDisk`.

`Set-ZSVirtHardDisk`, `Remove-ZSVirtHardDisk`, `Remove-ZSVirtVolume`, and `Restore-ZSVirtVolume` also accept an exact volume UUID. A UUID triggers a lookup on the selected connection before confirmation. Use `-Server` when multiple connections are open. The optional detach `-VM` accepts a live VM object or its UUID.

`New-ZSVirtVolume -DiskOffering` and `-PrimaryStorage` accept live objects from the selected connection or exact UUIDs. The `-DiskOfferingId` and `-PrimaryStorageId` names remain available. `-ResourceId` aliases `-Id`. The cmdlet generates a UUID if omitted. For volume creation and disk resize, `-CapacityGB` accepts positive GiB values that convert exactly to whole bytes.

For explicit LocalStorage placement, supply `-PrimaryStorageId` and `-HostId`. The CLI verifies the selected host and reads back the new volume's storage and host association.

Pass existing simple tag UUIDs in `-TagId` and literal tags in `-UserTag`. After confirmation the CLI reads both back on the new volume. Use `-SystemTag` for server-supported creation options, some of which are consumed during creation.

```powershell
New-ZSVirtVolume -Name 'example-data' -Id $volumeId -CapacityGB 8 -PrimaryStorageId $storageId -Server $server -WhatIf
New-ZSVirtVolume -Name 'example-data' -ResourceId $volumeId -DiskOffering $offering -PrimaryStorage $storage -Server $server -WhatIf
New-ZSVirtVolume -Name 'example-data' -Id $volumeId -CapacityGB 8 -TagId $tagId -UserTag 'example-owner' -Server $server -WhatIf
$vm | Add-ZSVirtHardDisk -VolumeId $volumeId -WhatIf
$volume | Add-ZSVirtHardDisk -VM $vm -WhatIf
Add-ZSVirtHardDisk $volumeId -VM $vmId -Server $server -WhatIf
$disk | Set-ZSVirtHardDisk -CapacityGB 16.5 -WhatIf
Set-ZSVirtHardDisk $volumeId -CapacityGB 16.5 -Server $server -WhatIf
$disk | Remove-ZSVirtHardDisk -WhatIf
$disk | Remove-ZSVirtHardDisk -VM $vm -WhatIf
```

To grow the root disk of a stopped VM, pass the live disk object to `Set-ZSVirtHardDisk`. The CLI checks the VM and root volume UUIDs, requires at least 4 MiB of growth, and rounds the target capacity up to a 4 MiB boundary. It rechecks VM state, ownership, and capacity before submission, then reads back capacity and ownership after the task. Check the block device in the guest after the VM starts.

```powershell
$vm | Get-ZSVirtHardDisk -Id $rootVolumeId | Set-ZSVirtHardDisk -CapacityGB 24 -WhatIf
```

`Remove-ZSVirtVolume` deletes a detached data volume under the server policy. When `Get-ZSVirtVolume` still returns that UUID with `Status` equal to `Deleted`, pass the live result to `Restore-ZSVirtVolume`. Both commands support `-WhatIf` and `-Confirm`.

```powershell
$volume = Get-ZSVirtVolume -Id $volumeId -Server $server
$volume | Remove-ZSVirtVolume -WhatIf
$deleted = Get-ZSVirtVolume -Id $deletedVolumeId -Server $server
$deleted | Restore-ZSVirtVolume -WhatIf
```

## Manage volume snapshots

The snapshot cmdlets accept live objects from the owning connection. Create, restore, and remove also accept exact UUIDs. For restore or removal, `-Volume` can verify the parent using either a live volume object or its UUID. A supplied `-ResourceId` applies to one volume. A restore checks that the volume is Ready and its attached VMs are Stopped. Remove deletes a Ready leaf snapshot. Preview these writes before confirming them.

```powershell
$volume | New-ZSVirtVolumeSnapshot -Name before-change -ResourceId $snapshotId -WhatIf
$point = $volume | Get-ZSVirtVolumeSnapshot -Id $snapshotId
$point | Restore-ZSVirtVolumeSnapshot -Volume $volume -WhatIf
$point | Remove-ZSVirtVolumeSnapshot -Volume $volume -WhatIf
Restore-ZSVirtVolumeSnapshot $snapshotId -Volume $volumeId -Server $server -WhatIf
```

## Manage CD-ROM media

Get a live drive from its VM and connection, or pass the drive UUID with `-VM` to look it up by both identities. Use `-IsoImage` with a live image from the same connection or an exact ISO UUID. Use `-NoMedia` to eject and read back an empty drive. For pipeline ejection, use a drive object returned by insertion or a fresh query.

```powershell
$drive = $vm | Get-ZSVirtCDDrive -Id $driveId
$image = Get-ZSVirtImage -Id $imageId -Server $server
$drive | Set-ZSVirtCDDrive -IsoImage $image -WhatIf
$drive | Set-ZSVirtCDDrive -NoMedia -WhatIf
Set-ZSVirtCDDrive $driveId -VM $vmId -IsoImage $imageId -Server $server -WhatIf
```

## Follow background jobs

`Resume-ZSVirtLongJob` submits one resume for each selected suspended job. `Wait-ZSVirtLongJob` observes a terminal state separately. Passing a job object retains its owning connection.

To continue in another PowerShell process, open a new connection to the same server and use the saved job UUID with `-Id`. If a job reaches a different terminal state from the one requested, the wait error gives the actual state in `$_.Exception.Data['ZSVirt.JobState']`. When a resume error has `ZSVirt.OutcomeUnknown` set in its exception data, read the same job UUID on the same server before retrying.

```powershell
$job = Get-ZSVirtLongJob -Id $jobId -Server $server
$job | Resume-ZSVirtLongJob -WhatIf
$job | Wait-ZSVirtLongJob -State Succeeded -TimeoutSeconds 120 -PollSeconds 5
Wait-ZSVirtLongJob -Id $jobId -Server $server -State Succeeded -TimeoutSeconds 120
```

## Read usage from PowerShell

`Get-ZSVirtUsage` returns capacity or host load with its connection identity. Use `-Section all`, `capacity`, or `load`.

```powershell
Get-ZSVirtUsage -Server $server -Section load
```

## Query with ZQL

`Invoke-ZSVirtZql` emits one object per result set. Each has a zero-based `Index`, selected `Records`, `Total`, `Counts`, `Aggregates`, `ReturnWith` and the result set in `Data`. Use `-Server` to select a connection. The CLI submits read-only statements to the service and rejects nested `getapi` calls.

```powershell
$sets = @(Invoke-ZSVirtZql -Server $server -Query 'query vmInstance.uuid,name limit 5; count vmInstance')
$sets[0].Records
$sets[1].Total
```

## PowerCLI script compatibility

Import the compatibility manifest explicitly in a separate PowerShell session. The module reports existing command-name conflicts and preserves the existing bindings.

```powershell
Import-Module ./powershell/compatibility/ZSVirt.PowerCLI.Compatibility.psd1
$server = Connect-VIServer -Server https://manager.example.test -Credential (Get-Credential)
try {
    $vms = @(Get-VM -Name 'lab-*' -Server $server)
    $vms | Select-Object Name,NumCpu,MemoryGB,PowerState,Id
    $vms | Get-HardDisk
    $vms | Get-NetworkAdapter
    $vms | Start-VM -WhatIf
} finally {
    Disconnect-VIServer -Server $server
}
```

| Command | Supported parameters and behavior |
| --- | --- |
| `Connect-VIServer` | `Server`, `Credential`. Returns a live connection. The native command also supports `AccessKeyId` and `AccessKeySecret`. |
| `Disconnect-VIServer` | `Server` as a live object, array, or pipeline input. Disconnects only those connections. |
| `Get-VM` | `Name` as a positional value, array, or wildcard, plus `Id` and `Server`. Unknown capacity is `$null` and a reported zero remains `0`. |
| `Get-VMHost` | `Name`, `Id`, `Location` using a live cluster, and `Server`. Returns host objects with ClusterId and ConnectionState. |
| `Get-Cluster` | `Name`, `Id`, `Server`. Use the resulting cluster objects in host queries. |
| `Get-HardDisk` | `VM` as a live object, array or pipeline input, `Name`, `Id`, `Server`. The result includes CapacityBytes and CapacityGB. |
| `Get-NetworkAdapter` | `VM` as a live object, array or pipeline input, `Id`, `Server`. The result includes L3NetworkId, MAC and BindingStatus, plus the network name when visible. |
| `Start-VM` | `VM` as a live object or exact name, `Server`, `TimeoutSeconds`, `WhatIf`, `Confirm` and common parameters. Each confirmed target is submitted once. A successful result is a reread VM object in Running state. |

Select a live connection explicitly when several connections are active. Pipeline targets retain ownership by their original connection. Objects from CSV and deserialized objects can be used in reports. Refetch a live object before using it as an operation target. Unsupported parameters such as `RunAsync` fail parameter binding. If start times out, read the same VM ID on the same connection before deciding whether to retry.

## Local verification

Run the source Pester fixture with a separate test binary.

```powershell
$executable = if ($IsWindows) { 'zsvirt.exe' } else { 'zsvirt' }
go build -o "./.local/powershell-test/$executable" ./powershell/tests/fixture
$env:ZSVIRT_CLI_PATH = (Resolve-Path "./.local/powershell-test/$executable").Path
Invoke-Pester -Path ./powershell/tests/PowerCLI.Tests.ps1
```

Set `ZSVIRT_TEST_PWSH` to the absolute PowerShell path and run `go test -run TestPowerShellInventoryCLI ./cmd/zsvirt` to verify the module, real CLI and synthetic management API together.
