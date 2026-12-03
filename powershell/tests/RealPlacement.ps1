param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $VMId,
    [Parameter(Mandatory)] [string] $CloneId,
    [Parameter(Mandatory)] [string] $HostId,
    [Parameter(Mandatory)] [string] $StorageId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')
$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $other = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-other' -AccessKeySecret $secret
    try {
        $vm = Get-ZSVirtVM -Id $VMId -Server $server
        try {
            Move-ZSVirtVM -VM $vm -DestinationHostId $HostId -Server $other -Confirm:$false
            throw 'Expected a mismatched connection to be rejected.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
        }
        $vm | Copy-ZSVirtVM -Name 'example-powershell-clone' -Strategy CreateStopped -Full -WhatIf
        $copy = $vm | Copy-ZSVirtVM -Name 'example-powershell-clone' -Strategy CreateStopped -Full -Confirm:$false
        if ($copy.Id -cne $CloneId -or $copy.ConnectionId -cne $server.Id -or $copy.RawState -cne 'Stopped') {
            throw 'Copy did not return the expected clone.'
        }
        $vm | Move-ZSVirtVM -DestinationHostId $HostId -WhatIf
        $placed = $vm | Move-ZSVirtVM -DestinationHostId $HostId -Confirm:$false
        $placed | Move-ZSVirtVM -PrimaryStorageId $StorageId -WhatIf
        $stored = $placed | Move-ZSVirtVM -PrimaryStorageId $StorageId -Confirm:$false
        if ($stored.Id -cne $VMId -or $stored.ConnectionId -cne $server.Id -or $stored.RawState -cne 'Running') {
            throw 'Migration did not return the expected VM identity and state.'
        }
    } finally {
        Disconnect-ZSVirtServer -Server $other
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
