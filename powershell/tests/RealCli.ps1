param([Parameter(Mandatory)] [string] $Endpoint)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')
Import-Module (Join-Path $root 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1')

$credential = [pscredential]::new('synthetic-operator', (ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force))
$server = Connect-VIServer -Server $Endpoint -Credential $credential
try {
    $vm = Get-VM -Name 'integration-*' -Server $server
    if ($vm.MemoryGB -ne 2 -or $vm.PowerState -ne 'PoweredOff') { throw 'Unexpected VM projection.' }
    $disk = $vm | Get-HardDisk
    if ($disk.CapacityGB -ne 8 -or $disk.VMId -ne $vm.Id) { throw 'Unexpected disk projection.' }
    $adapter = $vm | Get-NetworkAdapter
    if ($adapter.NetworkName -cne 'integration-network' -or $adapter.BindingStatus -cne 'resolved') {
        throw 'Unexpected network relationship.'
    }
    $cluster = Get-Cluster -Server $server
    $hypervisor = Get-VMHost -Location $cluster
    if ($hypervisor.ClusterId -ne $cluster.Id -or $hypervisor.ConnectionState -cne 'Connected') {
        throw 'Unexpected host projection or cluster relationship.'
    }
    $vm | Start-VM -WhatIf
    (Get-VM -Id $vm.Id -Server $server).RawState | ForEach-Object {
        if ($_ -cne 'Stopped') { throw 'WhatIf changed the VM.' }
    }
    $running = Start-VM -VM $vm.Name -Server $server -Confirm:$false -TimeoutSeconds 15
    if ($running.Id -ne $vm.Id -or $running.PowerState -cne 'PoweredOn') { throw 'The selected VM was not read back as Running.' }
} finally {
    Disconnect-VIServer -Server $server -ErrorAction Stop
}
