param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $VmId,
    [Parameter(Mandatory)] [string] $NicId,
    [Parameter(Mandatory)] [string] $PortGroupId,
    [Parameter(Mandatory)] [string] $VSwitchId,
    [string] $OtherVmId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $vm = Get-ZSVirtVM -Id $VmId -Server $server
    $parent = @{ PortGroupId=$PortGroupId; VSwitchId=$VSwitchId; Server=$server }
    New-ZSVirtNetworkAdapter $vm $PortGroupId $VSwitchId $server -WhatIf
    $settings = @{ StaticIP='2001:db8::11'; DriverType='virtio'; MacAddress='02:00:00:00:00:0a' }
    $vm | New-ZSVirtNetworkAdapter @parent @settings -WhatIf
    try {
        @($vm, $vm) | New-ZSVirtNetworkAdapter @parent @settings -Confirm:$false
        throw 'The same requested address was accepted for multiple pipeline objects.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
    }
    if ($OtherVmId) {
        $network = Get-ZSVirtL3Network -Id $PortGroupId -Server $server
        $vm | New-ZSVirtNetworkAdapter -L3Network $PortGroupId @settings -WhatIf
        $vm | New-ZSVirtNetworkAdapter -L3Network $network @settings -WhatIf
        $other = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-other' -AccessKeySecret $secret
        try {
            $unrelatedNetwork = Get-ZSVirtL3Network -Id $PortGroupId -Server $other
            try {
                $vm | New-ZSVirtNetworkAdapter -L3Network $unrelatedNetwork @settings -Confirm:$false
                throw 'A cross-connection L3 object entered the write path.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
            }
        } finally { Disconnect-ZSVirtServer -Server $other }
        $adapter = New-ZSVirtNetworkAdapter $VmId -L3Network $PortGroupId -Server $server @settings -Confirm:$false
    } else {
        $adapter = $vm | New-ZSVirtNetworkAdapter @parent @settings -Confirm:$false
    }
    if ($adapter.Id -cne $NicId -or $adapter.VMId -cne $VmId -or $adapter.BindingStatus -cne 'resolved' -or
        $adapter.PortGroupId -cne $PortGroupId -or $adapter.VSwitchId -cne $VSwitchId -or
        $adapter.DriverType -cne 'virtio' -or $adapter.MacAddress -ine '02:00:00:00:00:0a') {
        throw 'The new adapter did not identify the expected VM or network.'
    }
    $adapter | Remove-ZSVirtNetworkAdapter @parent -WhatIf
    if ($OtherVmId) {
        $wrong = Get-ZSVirtVM -Id $OtherVmId -Server $server
        try {
            $adapter | Remove-ZSVirtNetworkAdapter -VM $wrong -Confirm:$false
            throw 'The wrong VM was accepted as the adapter owner.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
        }
        $adapter | Remove-ZSVirtNetworkAdapter -VM $vm -WhatIf
        try {
            Remove-ZSVirtNetworkAdapter $NicId -Server $server -Confirm:$false
            throw 'A NIC UUID without a VM was accepted.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
        }
        try {
            Remove-ZSVirtNetworkAdapter $NicId -VM $OtherVmId -Server $server -Confirm:$false
            throw 'A NIC UUID was accepted outside the selected VM.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.not_found*') { throw }
        }
        Remove-ZSVirtNetworkAdapter $NicId -VM $VmId -Server $server -Confirm:$false
    } else {
        $adapter | Remove-ZSVirtNetworkAdapter @parent -Confirm:$false
    }
    if (@($vm | Get-ZSVirtNetworkAdapter -Id $NicId).Count -ne 0) { throw 'The adapter remains visible after detachment.' }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
