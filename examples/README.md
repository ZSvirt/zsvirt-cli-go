# 操作示例

[English](README.en.md) · [简体中文](README.md)

## 离线发现

使用已安装的 CLI。三个命令分别打印帮助、输出版本 JSON 和向 stdout 输出 shell 补全。

```sh
zsvirt --help
zsvirt version -o json
zsvirt completion zsh
```

## VM 盘点报表

使用已经保存并获授权的 `lab` context，身份需要查询 VM 的权限。预期输出 VM 标识、名称和精确内存值组成的数组。

```sh
zsvirt --context lab get instances --all-pages --fields uuid,name,memorySizeBytes -o json --error-format json
```

## PowerShell 报表与预览

在 PowerShell 7.4 或更新版本中，从 Windows 候选包导入兼容模块。将保留的示例主机名替换成已授权的管理入口。使用可读 VM 的身份即可输出盘点结果，并用 PowerShell 确认语义预览启动。

```powershell
Import-Module ./compatibility/ZSVirt.PowerCLI.Compatibility.psd1
$server = Connect-VIServer -Server https://manager.example.test -Credential (Get-Credential)
try {
    $vms = @(Get-VM -Server $server -Name 'example-*')
    $vms | Select-Object Name,NumCpu,MemoryGB,PowerState,Id
    $vms | Start-VM -WhatIf
} finally {
    Disconnect-VIServer -Server $server
}
```

[CLI 指南](../docs/usage-zh.md) · [PowerShell 指南](../powershell/README.zh-CN.md)
