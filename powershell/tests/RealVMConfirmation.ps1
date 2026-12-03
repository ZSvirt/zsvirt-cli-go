[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $Id,
    [Parameter(Mandatory)] [ValidateSet('delete','expunge','recover')] [string] $Operation
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    try {
        switch ($Operation) {
            'delete' { Remove-ZSVirtVM -Server $server -Id $Id -Confirm:$false }
            'expunge' { Remove-ZSVirtVM -Server $server -Id $Id -Permanent -Confirm:$false }
            'recover' { $null = Restore-ZSVirtVM -Server $server -Id $Id -Confirm:$false }
        }
        throw 'The operation accepted a different root volume from the one selected for confirmation.'
    } catch {
        if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*' -or
            $_.Exception.Data['ZSVirt.OutcomeUnknown'] -or $_.TargetObject -cne $Id) { throw }
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
