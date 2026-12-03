param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $Id,
    [Parameter(Mandatory)] [string] $VmId,
    [Parameter(Mandatory)] [string] $PrimaryStorageId,
    [string] $HostId,
    [string] $TagId,
    [string] $DiskOfferingId,
    [string] $OtherVmId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $request = @{ Name='data-one'; Id=$Id; CapacityGB=8; PrimaryStorageId=$PrimaryStorageId; Server=$server }
    if ($HostId) { $request.HostId = $HostId }
    if ($TagId) {
        $request.TagId = $TagId
        $request.UserTag = 'synthetic "owner,stage"'
        $request.SystemTag = 'volume::fastCreate'
    }
    New-ZSVirtVolume @request -WhatIf
    if ($DiskOfferingId) {
        $store = Get-ZSVirtPrimaryStorage -Id $PrimaryStorageId -Server $server
        $offering = Get-ZSVirtDiskOffering -Id $DiskOfferingId -Server $server
        New-ZSVirtVolume -Name 'example-preview' -CapacityGB 8.5 -PrimaryStorage $store -HostId $HostId -Server $server -WhatIf
        $request.Remove('Id')
        $request.Remove('CapacityGB')
        $request.Remove('PrimaryStorageId')
        $request.ResourceId = $Id
        $request.DiskOffering = $offering
        $request.PrimaryStorage = $store
    }
    $volume = New-ZSVirtVolume @request -Confirm:$false
    if ($volume.Id -cne $Id -or $volume.CapacityGB -ne 8) { throw 'Expected an 8 GiB volume.' }
    $vm = Get-ZSVirtVM -Id $VmId -Server $server
    Add-ZSVirtHardDisk $vm $Id $server 300 -WhatIf
    if ($DiskOfferingId) {
        $other = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-other' -AccessKeySecret $secret
        try {
            $volume | Add-ZSVirtHardDisk -VM $VmId -WhatIf
            try {
                Set-ZSVirtHardDisk $Id -CapacityGB 16.5 -WhatIf
                throw 'A UUID without a selected server was accepted with two connections.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
            }
            $otherVolume = Get-ZSVirtVolume -Id $Id -Server $other
            try {
                $otherVolume | Add-ZSVirtHardDisk -VM $vm -Confirm:$false
                throw 'The attach path accepted a volume from another connection.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
            }
        } finally { Disconnect-ZSVirtServer -Server $other }
        $volume | Add-ZSVirtHardDisk -VM $vm -WhatIf
        $attached = Add-ZSVirtHardDisk $Id -VM $VmId -Server $server -Confirm:$false
    } else {
        $attached = $vm | Add-ZSVirtHardDisk -VolumeId $Id -Confirm:$false
    }
    if ($attached.Id -cne $Id -or $attached.VMId -cne $VmId) { throw 'Attachment did not read back the selected VM.' }
    foreach ($invalidCapacity in 0, 16.1, 8589934592) {
        try {
            $attached | Set-ZSVirtHardDisk -CapacityGB $invalidCapacity -Confirm:$false
            throw 'The resize accepted a capacity outside the exact byte range.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
        }
    }
    $attached | Set-ZSVirtHardDisk -CapacityGB 16.5 -WhatIf
    try {
        Set-ZSVirtHardDisk 'data-one' -CapacityGB 16.5 -Server $server -Confirm:$false
        throw 'A volume name was accepted as a UUID.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
    }
    $expanded = Set-ZSVirtHardDisk $Id -CapacityGB 16.5 -Server $server -Confirm:$false
    if ($expanded.CapacityGB -ne 16.5 -or $expanded.CapacityBytes -ne 17716740096 -or
        $expanded.Id -cne $Id -or $expanded.VMId -cne $VmId -or $expanded.ConnectionId -cne $server.Id) {
        throw 'Expected the exact 16.5 GiB capacity.'
    }
    $expanded | Remove-ZSVirtHardDisk -WhatIf
    if ($OtherVmId) {
        $wrong = Get-ZSVirtVM -Id $OtherVmId -Server $server
        try {
            $expanded | Remove-ZSVirtHardDisk -VM $wrong -Confirm:$false
            throw 'The detach path accepted the wrong VM owner.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
        }
        try {
            Remove-ZSVirtHardDisk $Id -VM $OtherVmId -Server $server -Confirm:$false
            throw 'The detach path accepted the wrong VM UUID.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
        }
        try {
            Remove-ZSVirtHardDisk $OtherVmId -Server $server -Confirm:$false
            throw 'The detach path accepted a mismatched volume response.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.protocol*') { throw }
        }
        Remove-ZSVirtHardDisk $Id -VM $VmId -Server $server -Confirm:$false
    } else {
        $expanded | Remove-ZSVirtHardDisk -Confirm:$false
    }
    $detached = Get-ZSVirtVolume -Id $Id -Server $server
    if ($detached.Id -cne $Id -or $detached.VMId -or $detached.CapacityGB -ne 16.5) { throw 'Detachment did not preserve the volume.' }
    $detached | Remove-ZSVirtVolume -WhatIf
    Remove-ZSVirtVolume $Id -Server $server -Confirm:$false
    $deleted = Get-ZSVirtVolume -Id $Id -Server $server
    if ($deleted.Status -cne 'Deleted') { throw 'Expected a deleted volume in the inventory.' }
    $deleted | Restore-ZSVirtVolume -WhatIf
    $restored = Restore-ZSVirtVolume $Id -Server $server -Confirm:$false
    if ($restored.Id -cne $Id -or $restored.Status -cne 'Ready' -or $restored.CapacityGB -ne 16.5) { throw 'Recovery did not return the volume.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
