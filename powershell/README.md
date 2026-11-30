# ZSVirt.PowerCLI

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

## 从候选包导入

解压 Windows x64 PowerShell 候选包后，从解压目录运行 `Import-Module ./module/ZSVirt.PowerCLI.psd1`。兼容清单位于 `./compatibility/ZSVirt.PowerCLI.Compatibility.psd1`。模块使用随包的 `zsvirt.exe`，连接前校验其版本、提交和 SHA-256。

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
