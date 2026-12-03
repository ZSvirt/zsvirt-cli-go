# ZSVirt.PowerCLI

[English](README.md) · [简体中文](README.zh-CN.md)

源码模块面向 PowerShell 7.4+，调用同一 `zsvirt` 二进制和它的 JSON 契约。Windows x64 发布包验收由分发 Story 覆盖。联网时需要含管理传输及启动回执的 CLI 构建。

## 从源码导入

从仓库根目录构建或准备可信二进制。Windows 的文件名为 `zsvirt.exe`。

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

导入只载入模块。连接后，模块固定绝对 CLI 路径和二进制 SHA-256，每次调用用独立配置文件和显式 context。账户密码和 Access Key secret 通过 stdin 传入；本地连接凭据目录在断开时清理。使用私有 CA 时，在连接前设置 `ZSVIRT_CA_FILE`。

用 AK/SK 登录时，`-ApiTimeZone` 为该连接参与签名的 `Date` 请求头指定 IANA 时区。省略时使用 CLI 主机的本地时区。如果客户端与管理端使用的签名时区不同，请显式指定管理端接受的时区。无效值会在签名请求发送前报错。Access Key secret 使用 `SecureString` 传入。

```powershell
$server = Connect-ZSVirtServer -Server https://manager.example.test -AccessKeyId $accessKeyId -AccessKeySecret $secureSecret -ApiTimeZone Asia/Shanghai
```

## 从候选包导入

解压 Windows x64 PowerShell 候选包后，从解压目录运行 `Import-Module ./module/ZSVirt.PowerCLI.psd1`。兼容清单位于 `./compatibility/ZSVirt.PowerCLI.Compatibility.psd1`。模块使用随包的 `zsvirt.exe`，连接前校验其版本、提交和 SHA-256。

## 离线安装稳定版 ZIP

先用可信发布公钥验证 `SHA256SUMS.sig`，按 `SHA256SUMS` 校验 ZIP，再解压安装脚本。将 `$archive` 设为原始 PowerShell ZIP 的路径，`$digest` 设为签名清单中的 ZIP 摘要，`$installer` 设为解压得到的 `Install-Offline.ps1`。在 Windows x64 的 PowerShell 7.4 或更高版本运行。 [发布签名验证](../README.zh-CN.md#配置发布签名)

```powershell
$manifest = & $installer -Archive $archive -ArchiveSha256 $digest
Import-Module -Name $manifest
```

默认安装到当前用户的 `Documents/PowerShell/Modules/ZSVirt.PowerCLI/<版本>`。用 `-ModuleDirectory` 可将同样的布局装到指定位置。请保留安装器返回的版本清单路径。 [PowerShell 模块路径](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.core/about/about_psmodulepath?view=powershell-7.4)

安装较新的稳定版 ZIP 时，各个版本并存。回退时在新会话中按清单路径导入上一版并重新连接。移除离线安装的版本前，先关闭使用该版本的会话，再删除安装器所返回清单的所在目录。预发行 ZIP 使用上面的直接导入方式。

## 从 PowerShell 仓库安装

稳定版候选包含 `ZSVirt.PowerCLI.VERSION.nupkg` 和离线 ZIP。候选工作流通过临时本地 PowerShell 仓库下载并导入模块，并将包纳入已签名的 `SHA256SUMS`。版本发布到你的 PowerShell 仓库后，可在 Windows x64 上用 PowerShell 7.4 或更高版本安装。

```powershell
Find-PSResource -Name ZSVirt.PowerCLI -Repository $repository
Install-PSResource -Name ZSVirt.PowerCLI -Version $version -Repository $repository -Scope CurrentUser
$module = Import-Module ZSVirt.PowerCLI -RequiredVersion $version -PassThru
```

脚本需要旧版 cmdlet 名称时，在独立会话中显式导入已安装模块附带的兼容清单。

```powershell
$module = Get-Module -ListAvailable ZSVirt.PowerCLI | Where-Object Version -eq ([version]$version) | Select-Object -First 1
Import-Module (Join-Path $module.ModuleBase 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1')
```

### 升级、回退或卸载

升级会安装新版本并保留上一版。在新的 PowerShell 会话中导入升级后的模块，再重新连接以使用它随包的 CLI。[Microsoft PowerShell 升级行为](https://learn.microsoft.com/en-us/powershell/module/microsoft.powershell.psresourceget/update-psresource)

```powershell
Update-PSResource -Name ZSVirt.PowerCLI -Repository $repository -Scope CurrentUser
```

回退时，在新的 PowerShell 会话中导入已安装的上一版，然后重新连接。

```powershell
Import-Module ZSVirt.PowerCLI -RequiredVersion $previousVersion
```

先关闭正在使用目标版本的会话，再卸载该版本。

```powershell
Uninstall-PSResource -Name ZSVirt.PowerCLI -Version $removeVersion -Scope CurrentUser
```

## 查询资源对象

`-Name` 支持通配符，`-Id` 接受精确资源 UUID。盘点覆盖区域、计算及磁盘规格、主存储与镜像存储、vSwitch、端口组、IP 段、账号、身份角色、安全组、VIP、负载均衡器、监听器和服务器组。存储对象提供服务端返回的字节数及对应的 GiB。角色查询返回角色元数据。

将活动父对象传入管道可沿用其所属连接。模块会核对返回对象的父资源 UUID。显式指定的 `-Server` 须指向同一连接。

```powershell
$zone = Get-ZSVirtZone -Id $zoneId -Server $server
Get-ZSVirtCluster -Zone $zone -Server $server
$zone | Get-ZSVirtPrimaryStorage
$zone | Get-ZSVirtVSwitch | Get-ZSVirtPortGroup | Get-ZSVirtIPRange
$zone | Get-ZSVirtL2Network | Get-ZSVirtL3Network | Get-ZSVirtIPRange
Get-ZSVirtVip -Id $vipId -Server $server | Get-ZSVirtLoadBalancer | Get-ZSVirtLoadBalancerListener
```

L2 和 L3 管道使用通用网络目录。L2 对象保留服务端的 `VirtualNetworkId`。模块校验 L3 对象的 `L2NetworkId` 后才将它传给下游。

`Get-ZSVirtCluster -Zone` 接受一个或多个活动 Zone 对象。`Get-ZSVirtImage -MediaType` 接受一个或多个服务端报告的介质类型，可与 `-Name` 或 `-Id` 组合使用。

```powershell
Get-ZSVirtImage -MediaType ISO,RootVolumeTemplate -Server $server
```

用 `Get-ZSVirtAccountGroup` 查询原生账号组层级。`-IncludeAccess` 返回直接成员 `Members` 和直接授予的角色 `DirectRoles`。`-IncludeInheritedRoles` 还会通过 `InheritedRoleGroups` 返回各来源组的继承角色。

```powershell
Get-ZSVirtAccountGroup -Server $server -Id $groupId -IncludeInheritedRoles
```

用 `Get-ZSVirtAccount -IncludeRoleGrants` 在账号对象上查看直接授权 `DirectRoleGrants`。`-IncludeInheritedRoles` 还会填充 `InheritedRoleGrants`，保留每条授权的角色 UUID 和来源组 `sourceGroupUuid`。

```powershell
Get-ZSVirtAccount -Server $server -Id $accountId -IncludeInheritedRoles
```

## 原生 VM 生命周期

用 `Get-ZSVirtVM -Id $vmId -Detail -Server $server` 查询单台 VM 的宿主机、镜像、计算规格和 L3 网络 ID。结果包含可读的关联名称，无法读取的关联记录在 `Warnings` 中。返回对象可直接用于原有 VM 管道。

`Start-ZSVirtVM`、`Stop-ZSVirtVM`、`Restart-ZSVirtVM`、`Suspend-ZSVirtVM` 和 `Resume-ZSVirtVM` 接受管道中的活动 VM、精确 `-Name` 或精确 `-Id`。各动作支持 `-WhatIf` 和 `-Confirm`，成功时从同一连接返回达到预期状态的 VM。`Wait-ZSVirtVM` 用于单独做只读观察，默认等待 `Running`，也可用 `-State` 指定其他状态。

关机、重启、暂停、继续运行和 `Wait-ZSVirtVM` 都支持 1 至 60 秒的 `-PollSeconds`。`Wait-ZSVirtVM` 默认每两秒轮询一次。用 `-StopHA` 请求完全停止 HA VM，或用 `-StopHA:$false` 显式传入 false。省略开关时使用 CLI 的 `--stop-ha=true` 默认值。

```powershell
$vm = Get-ZSVirtVM -Id $vmId -Server $server
$vm | Stop-ZSVirtVM -WhatIf
$stopped = $vm | Stop-ZSVirtVM -Confirm -TimeoutSeconds 120
if ($stopped) { $stopped | Wait-ZSVirtVM -State Stopped -TimeoutSeconds 30 -PollSeconds 2 }
$vm | Stop-ZSVirtVM -StopHA -PollSeconds 2 -WhatIf
```

示例需要一台获准关机且处于 Running 的 VM。写入超时时先用 `Get-ZSVirtVM -Id $vmId -Server $server` 读回，再决定是否重试。

`New-ZSVirtVM` 接受精确 UUID，或所选连接返回的活动镜像、计算规格和网络对象。用 `-L3Network` 指定普通 L3 或原生端口组，用 `-PortGroup` 指定原生端口组。模块会核对网络、底层 L2 及对象的 Zone。可以选择 `-InstanceOffering`，也可以同时指定 `-NumCpu` 和 `-MemoryGB`。

用 `-State Stopped` 或 `-Strategy CreateStopped` 创建关机 VM。`-State Running` 选择 `InstantStart`。用 `-PollSeconds` 设置 VM 状态轮询间隔。省略 `-Id` 时会生成新的资源 UUID。要让预览、创建和读回使用同一个 UUID，请指定 `-Id` 或其别名 `-ResourceId`。

`Set-ZSVirtVM` 接受 `-Name`、`-Description`、`-NumCpu` 和 `-MemoryGB`。内存单位为 GiB，必须能精确换算成整数字节。关机 VM 可以扩容和缩容，运行中扩容要求启用相应的热插拔能力。两个命令都通过原连接读回请求的规格。

`Remove-ZSVirtVM` 要求 VM 已关机，实际执行受服务端删除策略影响。仍处于 `Destroyed` 的 VM 可用 `Restore-ZSVirtVM` 恢复。`Remove-ZSVirtVM -Permanent` 永久清理已删除的 VM。这些原生命令都支持 `-WhatIf` 和 `-Confirm`。确认时会显示 VM、状态及可读取的根盘。提交前状态或根盘发生变化时，命令返回冲突。

删除或恢复可用 `-PollSeconds` 设置 `-TimeoutSeconds` 内的读回间隔。删除接受服务端策略定义的终态，永久清理要求原 UUID 查不到。读回超时表示操作结果未知。

删除、恢复或永久清理后，同一连接上此前返回的 VM 对象会失效。后续操作请用 `Restore-ZSVirtVM` 返回的对象，或通过 `Get-ZSVirtVM -Id $vmId -Server $server` 重新查询。若操作结果未知，先查询同一 UUID 再决定是否重试。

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

使用 `-NoNetwork` 配合精确的 `-ClusterId` 和 `-PrimaryStorageId` 创建无网卡 VM。该参数组合与 `-PortGroup` 互斥。所选集群和根盘主存储都须启用、位于同一 Zone 且相互挂接。主存储须已连接。

```powershell
New-ZSVirtVM -Server $server -Name 'isolated-vm' -Id $vmId -Image $imageId -NumCpu 2 -MemoryGB 1.5 -NoNetwork -ClusterId $clusterId -PrimaryStorageId $storageId -Strategy CreateStopped -WhatIf
$vm | Set-ZSVirtVM -NumCpu 4 -MemoryGB 2.25 -WhatIf
```

用 `-DataDiskTemplate` 指定一个或多个数据卷模板 UUID，也可传入所选连接中的活动镜像对象。CLI 会核对模板状态，并读回新盘的来源和容量。

部署后可用 `Get-ZSVirtHardDisk` 查询数据盘。服务端提供来源镜像或模板 UUID 时，磁盘对象通过 `RootImageId` 返回该值。

```powershell
$dataTemplate = Get-ZSVirtImage -Server $server -Id $dataTemplateId
New-ZSVirtVM -Server $server -Name 'templated-vm' -Id $vmId -Image $imageId -DataDiskTemplate $dataTemplate -InstanceOffering $offeringId -NoNetwork -ClusterId $clusterId -PrimaryStorageId $storageId -Strategy CreateStopped -WhatIf
Get-ZSVirtVM -Server $server -Id $vmId | Get-ZSVirtHardDisk | Select-Object Id,VMId,RootImageId,CapacityBytes
```

## 克隆或迁移 VM

`Copy-ZSVirtVM` 和 `Move-ZSVirtVM` 接收活动 VM 对象并使用所属连接，支持 `-WhatIf` 和 `-Confirm`。`-Full` 克隆数据盘，`-Strategy CreateStopped` 让新 VM 保持关机。存储迁移的 `-WithDataVolumes` 和 `-WithSnapshots` 默认为真。排除快照前请核对 CLI 手册中的影响。

克隆过程中生成的源根盘快照或源 VM 快照组可能仍由服务端保留。删除前请核对源 UUID 和保留要求。

```powershell
$vm | Copy-ZSVirtVM -Name 'example-clone' -Strategy CreateStopped -Full -WhatIf
$vm | Move-ZSVirtVM -DestinationHostId $hostId -WhatIf
$vm | Move-ZSVirtVM -PrimaryStorageId $storageId -WhatIf
```

## 原生网卡操作

将活动 VM 传给 `New-ZSVirtNetworkAdapter`，将活动网卡传给 `Remove-ZSVirtNetworkAdapter`。挂接时可传入精确的 `-PortGroupId` 和 `-VSwitchId`，也可用 `-L3Network` 传入普通 L3 或原生端口组的活动对象或精确 UUID。移除时省略这两个原生 UUID 参数即可读回网卡的 L3 绑定。用 `-VM` 可核对预期 VM 和连接。新网卡对象包含所属 VM 和已核对的绑定。

添加网卡时可以直接传入 VM UUID。按 NIC UUID 移除网卡时，同时用 `-VM` 指定精确 UUID 或活动 VM 对象。模块在所选连接上按两个身份查询。

用 `-StaticIP`、`-DriverType` 和 `-MacAddress` 指定网卡参数。指定静态 IP 或自定义 MAC 时，每次调用只接收一台 VM。`-WhatIf` 只展示变更预览。确认执行后，CLI 会将新网卡的管理面清单与请求值核对。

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

## 原生数据卷操作

`Get-ZSVirtVolume` 可同时按 UUID、名称模式和挂载状态筛选。`-Exact` 按字面名称匹配，区分大小写。`-Attached` 和 `-Unattached` 互斥。卷和硬盘对象提供布尔属性 `Attached`。

```powershell
Get-ZSVirtVolume -Attached -Server $server
Get-ZSVirtVolume -Unattached -Server $server
Get-ZSVirtVolume -Id $volumeId -Name 'example-*' -Attached -Server $server
```

用 `New-ZSVirtVolume` 创建数据卷，再用 `Add-ZSVirtHardDisk` 挂载。卷和 VM 可使用活动对象或精确 UUID，也可将 VM 传入管道并指定 `-VolumeId`。`Remove-ZSVirtHardDisk` 解除挂载并保留卷，可用 `-VM` 核对预期归属。用 `Set-ZSVirtHardDisk` 扩容。

`Set-ZSVirtHardDisk`、`Remove-ZSVirtHardDisk`、`Remove-ZSVirtVolume` 和 `Restore-ZSVirtVolume` 也接受精确卷 UUID。确认前，模块会从所选连接查询该 UUID。打开多个连接时，用 `-Server` 指定连接。卸载时可用活动 VM 对象或 VM UUID 指定 `-VM`。

`New-ZSVirtVolume -DiskOffering` 和 `-PrimaryStorage` 接受所选连接的活动对象或精确 UUID。原 `-DiskOfferingId` 和 `-PrimaryStorageId` 参数名仍可用。`-ResourceId` 是 `-Id` 的别名，省略时自动生成 UUID。创建卷和扩容时，`-CapacityGB` 接受可精确换算为整字节的正 GiB 值。

显式选择 LocalStorage 时，同时传入 `-PrimaryStorageId` 和 `-HostId`。CLI 会核对宿主机，并读回新卷的主存储和宿主机关联。

用 `-TagId` 指定已有的简单标签 UUID，用 `-UserTag` 指定标签文本。确认后，CLI 按新卷读回两类绑定。用 `-SystemTag` 传递服务端支持的创建选项，部分选项会在创建时被消费。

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

扩容关机 VM 的根盘时，将活动根盘对象传给 `Set-ZSVirtHardDisk`。CLI 核对 VM 和根卷 UUID，要求至少增加 4 MiB，并将目标容量向上对齐到 4 MiB。提交前复核 VM 状态、归属与容量，任务结束后读回容量与归属。启动 VM 后，在来宾内检查块设备容量。

```powershell
$vm | Get-ZSVirtHardDisk -Id $rootVolumeId | Set-ZSVirtHardDisk -CapacityGB 24 -WhatIf
```

`Remove-ZSVirtVolume` 按服务端策略删除已卸载的数据卷。当 `Get-ZSVirtVolume` 仍能查到该 UUID 且 `Status` 为 `Deleted` 时，将活动结果传给 `Restore-ZSVirtVolume`。两个命令均支持 `-WhatIf` 和 `-Confirm`。

```powershell
$volume = Get-ZSVirtVolume -Id $volumeId -Server $server
$volume | Remove-ZSVirtVolume -WhatIf
$deleted = Get-ZSVirtVolume -Id $deletedVolumeId -Server $server
$deleted | Restore-ZSVirtVolume -WhatIf
```

## 管理卷快照

快照命令接受所属连接的活动对象。创建、回滚和删除也接受精确 UUID。回滚或删除时，可用活动卷对象或卷 UUID 指定 `-Volume`，校验快照归属。显式指定的 `-ResourceId` 仅适用于一个卷。回滚前会核对卷 Ready 以及已挂载 VM 停止。删除针对 Ready 的叶子快照。确认写入前可先预览。

```powershell
$volume | New-ZSVirtVolumeSnapshot -Name before-change -ResourceId $snapshotId -WhatIf
$point = $volume | Get-ZSVirtVolumeSnapshot -Id $snapshotId
$point | Restore-ZSVirtVolumeSnapshot -Volume $volume -WhatIf
$point | Remove-ZSVirtVolumeSnapshot -Volume $volume -WhatIf
Restore-ZSVirtVolumeSnapshot $snapshotId -Volume $volumeId -Server $server -WhatIf
```

## 管理光驱介质

通过所属 VM 和连接获取活动光驱，也可传入光驱 UUID 和 `-VM` 按两个身份查询。`-IsoImage` 接受同一连接中的活动镜像或精确的 ISO UUID。`-NoMedia` 用于弹出并读回空光驱。通过管道弹出时，使用插入操作返回的光驱对象或重新查询。

```powershell
$drive = $vm | Get-ZSVirtCDDrive -Id $driveId
$image = Get-ZSVirtImage -Id $imageId -Server $server
$drive | Set-ZSVirtCDDrive -IsoImage $image -WhatIf
$drive | Set-ZSVirtCDDrive -NoMedia -WhatIf
Set-ZSVirtCDDrive $driveId -VM $vmId -IsoImage $imageId -Server $server -WhatIf
```

## 跟踪后台任务

`Resume-ZSVirtLongJob` 对每个选中的暂停任务提交一次恢复操作。`Wait-ZSVirtLongJob` 独立观察终态。管道中的任务对象沿用所属连接。

在另一个 PowerShell 进程中继续操作时，重新连接同一服务器，用 `-Id` 传入原任务 UUID。任务到达与请求不同的终态时，可从 `$_.Exception.Data['ZSVirt.JobState']` 读取实际状态。恢复错误的异常数据含 `ZSVirt.OutcomeUnknown` 时，先在同一服务器读回原任务 UUID，再决定是否重试。

```powershell
$job = Get-ZSVirtLongJob -Id $jobId -Server $server
$job | Resume-ZSVirtLongJob -WhatIf
$job | Wait-ZSVirtLongJob -State Succeeded -TimeoutSeconds 120 -PollSeconds 5
Wait-ZSVirtLongJob -Id $jobId -Server $server -State Succeeded -TimeoutSeconds 120
```

## 从 PowerShell 查看资源用量

`Get-ZSVirtUsage` 返回容量或主机负载，并附连接标识。`-Section` 支持 `all`、`capacity` 和 `load`。

```powershell
Get-ZSVirtUsage -Server $server -Section load
```

## 使用 ZQL 查询

`Invoke-ZSVirtZql` 为每个结果集输出一个对象，包含从零起算的 `Index`、所选字段 `Records`、`Total`、`Counts`、`Aggregates`、`ReturnWith` 和存放完整结果集的 `Data`。通过 `-Server` 选择连接。CLI 向服务端提交只读语句，并拒绝嵌套的 `getapi` 调用。

```powershell
$sets = @(Invoke-ZSVirtZql -Server $server -Query 'query vmInstance.uuid,name limit 5; count vmInstance')
$sets[0].Records
$sets[1].Total
```

## 运行兼容脚本

在独立 PowerShell 会话中显式导入兼容清单。存在已加载的同名命令时，导入会报错并保留已有命令。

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

| 兼容入口 | 参数子集 | 输出与行为 |
| --- | --- | --- |
| `Connect-VIServer` | `Server`、`Credential` | 活动连接对象。原生 `Connect-ZSVirtServer` 也接受 `AccessKeyId` 和 `AccessKeySecret`。 |
| `Disconnect-VIServer` | `Server`（对象、数组、管道） | 只断开所选连接。 |
| `Get-VM` | `Name`（位置参数、数组、通配符）、`Id`、`Server` | 每台 VM 一个对象。容量缺失为 `$null`，显式零为 `0`。 |
| `Get-VMHost` | `Name`、`Id`、`Location`（集群对象）、`Server` | 返回主机，保留 ClusterId 和 ConnectionState。 |
| `Get-Cluster` | `Name`、`Id`、`Server` | 返回集群，可传给主机盘点。 |
| `Get-HardDisk` | `VM`（活动对象、数组、管道）、`Name`、`Id`、`Server` | 依据 VM 所属连接读取挂载卷。保留 CapacityBytes 和 CapacityGB。 |
| `Get-NetworkAdapter` | `VM`（活动对象、数组、管道）、`Id`、`Server` | 保留 L3NetworkId 和 MAC。关联可见时有 NetworkName，可用 BindingStatus 判断缺失或权限不足。 |
| `Start-VM` | `VM`（活动对象或精确名称）、`Server`、`TimeoutSeconds`、`WhatIf`、`Confirm` 和公共参数 | 每个目标一次确认与提交，读回 Running 后输出 VM 对象。超时后可按原连接及 Id 读回。 |

`Server` 使用本模块返回的连接对象。多个连接下，独立查询需要显式选择；关系查询和生命周期沿用活动对象的连接。CSV 或反序列化对象可用于报表，后续操作先重新查询活动对象。兼容范围之外的参数（如 `-RunAsync`）由 PowerShell 参数绑定拒绝。

## 本地契约测试

```powershell
$executable = if ($IsWindows) { 'zsvirt.exe' } else { 'zsvirt' }
go build -o "./.local/powershell-test/$executable" ./powershell/tests/fixture
$env:ZSVIRT_CLI_PATH = (Resolve-Path "./.local/powershell-test/$executable").Path
Invoke-Pester -Path ./powershell/tests/PowerCLI.Tests.ps1
```

将 `ZSVIRT_TEST_PWSH` 指向 PowerShell 的绝对路径并运行 `go test -run TestPowerShellInventoryCLI ./cmd/zsvirt`，可用真实 CLI 和本地合成管理 API 联调。整个测试使用合成凭据和隔离配置。
