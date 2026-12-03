param(
    [string] $Endpoint,
    [string] $VM,
    [string] $L3,
    [string] $L2,
    [string] $Image,
    [string] $NewVM,
    [string] $NIC
)

$ErrorActionPreference = 'Stop'
Import-Module (Join-Path $PSScriptRoot '../module/ZSVirt.PowerCLI.psd1') -Force
$secret = ConvertTo-SecureString 'synthetic-secret' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $network = Get-ZSVirtL3Network -Id $L3 -Server $server
    $vmObject = Get-ZSVirtVM -Id $VM -Server $server
    $vmObject | New-ZSVirtNetworkAdapter -L3Network $network -WhatIf
    $adapter = $vmObject | New-ZSVirtNetworkAdapter -L3Network $L3 -Confirm:$false
    if ($adapter.Id -ine $NIC -or $adapter.VMId -ine $VM -or $adapter.L3NetworkId -ine $L3 -or
        $adapter.L2NetworkId -ine $L2 -or $adapter.BindingStatus -cne 'resolved') {
        throw 'PowerShell did not confirm the ordinary L3 NIC binding.'
    }
    $adapter | Remove-ZSVirtNetworkAdapter -WhatIf
    $adapter | Remove-ZSVirtNetworkAdapter -Confirm:$false
    $plan = @{ Name='example-vm'; Id=$NewVM; Server=$server; Image=$Image; L3Network=$network
        NumCpu=2; MemoryGB=1; State='Stopped' }
    New-ZSVirtVM @plan -WhatIf
    $created = New-ZSVirtVM @plan -Confirm:$false
    if ($created.Id -ine $NewVM) { throw 'PowerShell did not return the exact created VM.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
