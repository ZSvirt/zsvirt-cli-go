# Examples

[English](README.en.md) · [简体中文](README.md)

## Offline discovery

Use these commands with an installed CLI. They print help, emit version JSON and write shell completion to stdout.

```sh
zsvirt --help
zsvirt version -o json
zsvirt completion zsh
```

## VM inventory report

Use a saved, authorized context named `lab` with VM-query permission. Expect an array of VM identities, names and exact memory values.

```sh
zsvirt --context lab get instances --all-pages --fields uuid,name,memorySizeBytes -o json --error-format json
```

## PowerShell report and preview

With PowerShell 7.4 or later, import the compatibility module from a Windows candidate. Replace the reserved example hostname with the authorized manager. With VM read permission this prints inventory rows and previews start through PowerShell confirmation semantics.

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

[CLI guide](../docs/usage-en.md) · [PowerShell guide](../powershell/README.md)
