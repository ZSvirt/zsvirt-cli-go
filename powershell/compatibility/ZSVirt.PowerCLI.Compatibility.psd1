@{
    RootModule = 'ZSVirt.PowerCLI.Compatibility.psm1'
    ModuleVersion = '0.1.0'
    GUID = '5dc93d85-a15c-47e3-82a3-244dbe34cc60'
    Description = 'Opt-in PowerCLI script compatibility for ZSVirt.'
    PowerShellVersion = '7.4'
    CompatiblePSEditions = @('Core')
    FunctionsToExport = @(
        'Connect-VIServer', 'Disconnect-VIServer', 'Get-VM', 'Get-VMHost',
        'Get-Cluster', 'Get-HardDisk', 'Get-NetworkAdapter', 'Start-VM'
    )
    CmdletsToExport = @()
    VariablesToExport = @()
    AliasesToExport = @()
}
