param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $VmId,
    [Parameter(Mandatory)] [string] $DriveId,
    [Parameter(Mandatory)] [string] $IsoId,
    [string] $OtherVmId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $vm = Get-ZSVirtVM -Id $VmId -Server $server
    $image = Get-ZSVirtImage -Id $IsoId -Server $server
    $drive = $vm | Get-ZSVirtCDDrive -Id $DriveId
    $drive | Set-ZSVirtCDDrive -IsoImage $image -VM $vm -WhatIf
    if ($OtherVmId) {
        try {
            Set-ZSVirtCDDrive $DriveId -IsoImage $IsoId -Server $server -Confirm:$false
            throw 'A CD-ROM UUID without a VM was accepted.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
        }
        try {
            Set-ZSVirtCDDrive $DriveId -IsoImage $IsoId -VM $OtherVmId -Server $server -Confirm:$false
            throw 'A CD-ROM UUID was accepted outside the selected VM.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.not_found*') { throw }
        }
    }
    $mounted = Set-ZSVirtCDDrive $DriveId -IsoImage $IsoId -VM $VmId -Server $server -Confirm:$false
    if ($mounted.Id -cne $DriveId -or $mounted.VMId -cne $VmId -or $mounted.IsoId -cne $IsoId -or
        $mounted.ConnectionId -cne $server.Id) { throw 'Inserted media did not identify the expected drive and connection.' }
    $mounted | Set-ZSVirtCDDrive -NoMedia -WhatIf
    $empty = Set-ZSVirtCDDrive $DriveId -NoMedia -VM $vm -Confirm:$false
    if ($empty.Id -cne $DriveId -or $empty.IsoId -or $empty.Occupant) { throw 'The expected drive is not empty after ejection.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
