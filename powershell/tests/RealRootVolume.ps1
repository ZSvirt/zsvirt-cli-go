param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $VmId,
    [Parameter(Mandatory)] [string] $RootVolumeId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $vm = Get-ZSVirtVM -Server $server -Id $VmId
    $disk = $vm | Get-ZSVirtHardDisk -Id $RootVolumeId
    $disk | Set-ZSVirtHardDisk -CapacityGB 12.5 -WhatIf
    $resized = Set-ZSVirtHardDisk $RootVolumeId -CapacityGB 12.5 -Server $server -Confirm:$false
    $same = $resized | Set-ZSVirtHardDisk -CapacityGB 12.5 -Confirm:$false
    foreach ($result in $resized, $same) {
        if ($result.Id -cne $RootVolumeId -or $result.VMId -cne $VmId -or
            $result.Type -cne 'Root' -or $result.CapacityGB -ne 12.5 -or $result.ConnectionId -cne $server.Id) {
            throw 'The request did not return the exact resized root disk.'
        }
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
