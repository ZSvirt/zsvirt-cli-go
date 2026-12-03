@{
    RootModule = 'ZSVirt.PowerCLI.psm1'
    ModuleVersion = '0.1.0'
    GUID = '1dcf4f6d-b18e-4f92-9580-6a29f352acd6'
    Author = 'ZSVirt'
    Description = 'ZSVirt management through the zsvirt CLI.'
    PowerShellVersion = '7.4'
    CompatiblePSEditions = @('Core')
    FunctionsToExport = @(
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
    CmdletsToExport = @()
    VariablesToExport = @()
    AliasesToExport = @()
    PrivateData = @{
        PSData = @{
            Tags = @('ZSVirt', 'Windows', 'PSEdition_Core')
            LicenseUri = 'https://github.com/ZSvirt/zsvirt-cli-go/blob/main/LICENSE'
            ProjectUri = 'https://github.com/ZSvirt/zsvirt-cli-go'
        }
    }
}
