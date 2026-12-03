param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $VolumeId,
    [Parameter(Mandatory)] [string] $SnapshotId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $volume = Get-ZSVirtVolume -Id $VolumeId -Server $server
    try {
        Restore-ZSVirtVolumeSnapshot $SnapshotId -Volume $VolumeId -Server $server -Confirm:$false
        throw 'The restore path accepted a missing snapshot.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.not_found*') { throw }
    }
    $volume | New-ZSVirtVolumeSnapshot -Name 'example-point' -ResourceId $SnapshotId -WhatIf
    $created = New-ZSVirtVolumeSnapshot -Volume $VolumeId -Name 'example-point' -ResourceId $SnapshotId -Server $server -Confirm:$false
    if ($created.Id -cne $SnapshotId -or $created.VolumeId -cne $VolumeId -or $created.ConnectionId -cne $server.Id) {
        throw 'Snapshot creation did not return the selected pair and connection.'
    }
    $point = $volume | Get-ZSVirtVolumeSnapshot -Id $SnapshotId
    if ($point.Id -cne $created.Id) { throw 'Volume-scoped snapshot query returned a different snapshot.' }
    $point | Restore-ZSVirtVolumeSnapshot -Volume $volume -WhatIf
    try {
        Restore-ZSVirtVolumeSnapshot $SnapshotId -Volume $SnapshotId -Server $server -Confirm:$false
        throw 'The restore path accepted the wrong volume UUID.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
    }
    $restored = Restore-ZSVirtVolumeSnapshot $SnapshotId -Volume $VolumeId -Server $server -Confirm:$false
    if ($restored.Id -cne $SnapshotId -or -not $restored.Latest) { throw 'Snapshot recovery did not read back the recovery point.' }
    $restored | Remove-ZSVirtVolumeSnapshot -Volume $volume -WhatIf
    Remove-ZSVirtVolumeSnapshot $SnapshotId -Volume $VolumeId -Server $server -Confirm:$false
    if (@($volume | Get-ZSVirtVolumeSnapshot -Id $SnapshotId).Count -ne 0) { throw 'The deleted snapshot remains visible.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
