Set-StrictMode -Version Latest

. "${PSScriptRoot}/private/Process.ps1"
. "${PSScriptRoot}/private/Connection.ps1"
. "${PSScriptRoot}/private/Inventory.ps1"
. "${PSScriptRoot}/private/Lifecycle.ps1"

$ExecutionContext.SessionState.Module.OnRemove = {
    foreach ($connection in @($script:Connections.Values)) {
        try { Remove-ZSVirtConnection $connection } catch { Write-Warning 'A private ZSVirt configuration directory could not be removed.' }
    }
}

Export-ModuleMember -Function @(
    'Connect-ZSVirtServer', 'Disconnect-ZSVirtServer', 'Get-ZSVirtVM',
    'Get-ZSVirtVMHost', 'Get-ZSVirtCluster', 'Get-ZSVirtHardDisk',
    'Get-ZSVirtNetworkAdapter', 'Start-ZSVirtVM'
)
