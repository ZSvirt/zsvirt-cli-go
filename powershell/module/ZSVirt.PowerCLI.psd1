@{
    RootModule = 'ZSVirt.PowerCLI.psm1'
    ModuleVersion = '0.1.0'
    GUID = '1dcf4f6d-b18e-4f92-9580-6a29f352acd6'
    Description = 'ZSVirt management through the zsvirt CLI.'
    PowerShellVersion = '7.4'
    CompatiblePSEditions = @('Core')
    FunctionsToExport = @(
        'Connect-ZSVirtServer', 'Disconnect-ZSVirtServer', 'Get-ZSVirtVM',
        'Get-ZSVirtVMHost', 'Get-ZSVirtCluster', 'Get-ZSVirtHardDisk',
        'Get-ZSVirtNetworkAdapter', 'Start-ZSVirtVM'
    )
    CmdletsToExport = @()
    VariablesToExport = @()
    AliasesToExport = @()
}
