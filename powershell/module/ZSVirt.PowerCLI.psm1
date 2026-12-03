Set-StrictMode -Version Latest

. "${PSScriptRoot}/private/Process.ps1"
. "${PSScriptRoot}/private/Connection.ps1"
. "${PSScriptRoot}/private/Inventory.ps1"
. "${PSScriptRoot}/private/Catalog.ps1"
. "${PSScriptRoot}/private/Lifecycle.ps1"
. "${PSScriptRoot}/private/Storage.ps1"
. "${PSScriptRoot}/private/Jobs.ps1"

$ExecutionContext.SessionState.Module.OnRemove = {
    foreach ($connection in @($script:Connections.Values)) {
        try { Remove-ZSVirtConnection $connection } catch { Write-Warning 'A private ZSVirt configuration directory could not be removed.' }
    }
}

Export-ModuleMember -Function @(
    'Connect-ZSVirtServer', 'Disconnect-ZSVirtServer', 'Get-ZSVirtVM',
    'Get-ZSVirtVMHost', 'Get-ZSVirtCluster', 'Get-ZSVirtHardDisk',
    'Get-ZSVirtNetworkAdapter', 'Start-ZSVirtVM',
    'Stop-ZSVirtVM', 'Restart-ZSVirtVM', 'Suspend-ZSVirtVM', 'Resume-ZSVirtVM', 'Wait-ZSVirtVM',
    'New-ZSVirtVM', 'Set-ZSVirtVM', 'Restore-ZSVirtVM', 'Remove-ZSVirtVM', 'Copy-ZSVirtVM', 'Move-ZSVirtVM',
    'New-ZSVirtNetworkAdapter', 'Remove-ZSVirtNetworkAdapter',
    'Get-ZSVirtVolume', 'New-ZSVirtVolume', 'Remove-ZSVirtVolume', 'Restore-ZSVirtVolume',
    'Add-ZSVirtHardDisk', 'Remove-ZSVirtHardDisk', 'Set-ZSVirtHardDisk', 'Get-ZSVirtUsage',
    'Get-ZSVirtVolumeSnapshot', 'New-ZSVirtVolumeSnapshot', 'Restore-ZSVirtVolumeSnapshot', 'Remove-ZSVirtVolumeSnapshot',
    'Get-ZSVirtLongJob', 'Resume-ZSVirtLongJob', 'Wait-ZSVirtLongJob',
    'Get-ZSVirtImage', 'Get-ZSVirtCDDrive', 'Set-ZSVirtCDDrive', 'Invoke-ZSVirtZql',
    'Get-ZSVirtZone', 'Get-ZSVirtDiskOffering', 'Get-ZSVirtInstanceOffering', 'Get-ZSVirtImageStorage',
    'Get-ZSVirtAccount', 'Get-ZSVirtAccountGroup', 'Get-ZSVirtRole', 'Get-ZSVirtSecurityGroup', 'Get-ZSVirtVip',
    'Get-ZSVirtPrimaryStorage', 'Get-ZSVirtVSwitch', 'Get-ZSVirtPortGroup', 'Get-ZSVirtL2Network', 'Get-ZSVirtL3Network', 'Get-ZSVirtIPRange',
    'Get-ZSVirtSecurityGroupRule', 'Get-ZSVirtLoadBalancer', 'Get-ZSVirtLoadBalancerListener', 'Get-ZSVirtLoadBalancerServerGroup'
)
