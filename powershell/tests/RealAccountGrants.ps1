param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $Id,
    [Parameter(Mandatory)] [string] $RoleId,
    [Parameter(Mandatory)] [string] $GroupId,
    [Parameter(Mandatory)] [string] $ParentId
)

$ErrorActionPreference = 'Stop'
Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'module/ZSVirt.PowerCLI.psd1')
$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $account = Get-ZSVirtAccount -Server $server -Id $Id
    if ($account.Id -cne $Id -or $account.ConnectionId -cne $server.Id -or $account.PSObject.Properties['DirectRoleGrants']) {
        throw 'The default account inventory changed.'
    }
    $direct = Get-ZSVirtAccount -Server $server -Id $Id -IncludeRoleGrants
    if ($direct.DirectRoleGrants.Count -ne 1 -or $direct.DirectRoleGrants[0].roleUuid -cne $RoleId -or
        $direct.InheritedRoleGrants.Count -ne 0 -or $direct.ConnectionId -cne $server.Id) {
        throw 'The direct role grant did not retain its account and connection.'
    }
    $access = Get-ZSVirtAccount -Server $server -Id $Id -IncludeInheritedRoles
    if ($access.Id -cne $Id -or $access.DirectRoleGrants.Count -ne 1 -or $access.InheritedRoleGrants.Count -ne 2 -or
        $access.InheritedRoleGrants[0].roleUuid -cne $RoleId -or $access.InheritedRoleGrants[0].sourceGroupUuid -cne $GroupId -or
        $access.InheritedRoleGrants[1].roleUuid -cne $RoleId -or $access.InheritedRoleGrants[1].sourceGroupUuid -cne $ParentId -or
        $access.ConnectionId -cne $server.Id) {
        throw 'The inherited role grants did not retain both source groups.'
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
