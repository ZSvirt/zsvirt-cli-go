param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $ZoneId,
    [Parameter(Mandatory)] [string] $DeniedId,
    [string] $ClusterId,
    [string] $WrongClusterId,
    [string] $TemplateId,
    [string] $IsoId,
    [string] $AttachedId,
    [string] $DetachedId
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    $other = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-other' -AccessKeySecret $secret
    try {
        $zone = Get-ZSVirtZone -Id $ZoneId -Server $server
        if ($ClusterId) {
            $cluster = @(Get-ZSVirtCluster -Zone @($zone,$zone) -Name 'example-*')
            if ($cluster.Count -ne 1 -or $cluster[0].Id -cne $ClusterId -or $cluster[0].ZoneId -cne $ZoneId -or
                $cluster[0].ConnectionId -cne $server.Id) { throw 'Cluster filtering lost the exact zone or connection.' }
            try {
                $null = Get-ZSVirtCluster -Zone $zone -Server $other
                throw 'Expected the other connection to reject the zone object.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
            }
            try {
                $null = Get-ZSVirtCluster -Zone $zone -Id $WrongClusterId
                throw 'Expected the returned cluster from another zone to be rejected.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.protocol*') { throw }
            }
        }
        if ($IsoId) {
            $media = @(Get-ZSVirtImage -MediaType @('iso','UnknownMedia') -Name 'example-*' -Server $server)
            if ($media.Count -ne 1 -or $media[0].Id -cne $IsoId -or $media[0].MediaType -cne 'ISO' -or
                @(Get-ZSVirtImage -Id $TemplateId -MediaType ISO -Server $server).Count -ne 0) {
                throw 'Image media type was not combined with the existing selectors.'
            }
        }
        if ($AttachedId) {
            $attached = @(Get-ZSVirtVolume -Attached -Name 'example-*' -Server $server)
            $detached = @(Get-ZSVirtVolume -Unattached -Server $server)
            if ($attached.Count -ne 1 -or $attached[0].Id -cne $AttachedId -or $attached[0].Attached -isnot [bool] -or
                !$attached[0].Attached -or $detached.Count -ne 2 -or @($detached | Where-Object Attached).Count -ne 0 -or
                @(Get-ZSVirtVolume -Unattached -Id $AttachedId -Server $server).Count -ne 0) {
                throw 'Volume attachment filtering lost a VM association or an empty value.'
            }
            try {
                $null = Get-ZSVirtVolume -Attached -Unattached -Server $server
                throw 'Expected incompatible attachment switches to be rejected.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.invalid_arguments*') { throw }
            }
        }
        if ($AttachedId -and $DetachedId) {
            $selected = @(Get-ZSVirtVolume 'EXAMPLE-ATT*' -Id @($DetachedId,$AttachedId,$AttachedId) -Attached -Server $server)
            if ($selected.Count -ne 1 -or $selected[0].Id -cne $AttachedId -or $selected[0].VMId -ne $attached[0].VMId -or
                $selected[0].ConnectionId -cne $server.Id) {
                throw 'Combining name, IDs and attachment lost the scoped volume identity.'
            }
            if (@(Get-ZSVirtVolume -Name 'example-det*' -Id $AttachedId -Server $server).Count -ne 0 -or
                @(Get-ZSVirtVolume -Name 'example-*' -Exact -Id $AttachedId -Server $server).Count -ne 0 -or
                @(Get-ZSVirtVolume -Name 'example-attached' -Exact -Id $AttachedId -Server $server).Count -ne 1) {
                throw 'The UUID selector ignored the name filter or its literal matching mode.'
            }
            $selected = @(Get-ZSVirtVolume -Name 'example-*' -Id $DetachedId -Unattached -Server $other)
            if ($selected.Count -ne 1 -or $selected[0].Id -cne $DetachedId -or $selected[0].Attached -or
                $selected[0].ConnectionId -cne $other.Id) {
                throw 'The detached volume did not retain the explicitly selected connection.'
            }
        }
        $store = $zone | Get-ZSVirtPrimaryStorage
        $switch = $zone | Get-ZSVirtVSwitch
        $group = $switch | Get-ZSVirtPortGroup
        $range = $group | Get-ZSVirtIPRange
        if ($zone.Id -cne $ZoneId -or $store.ZoneId -cne $ZoneId -or $store.CapacityBytes -ne 9007199254740993L -or
            $switch.ConnectionId -cne $server.Id -or $group.VSwitchId -cne $switch.Id -or
            $range.L3NetworkId -cne $group.Id -or $range.CIDR -cne '192.0.2.0/24') {
            throw 'Catalog queries did not preserve the typed parent identity or values.'
        }
        $layerTwo = $zone | Get-ZSVirtL2Network -Name 'example-layer-*'
        $layerThree = $layerTwo | Get-ZSVirtL3Network
        $networkRange = Get-ZSVirtIPRange -L3Network $layerThree
        if ($layerTwo.Type -cne 'L2VlanNetwork' -or $null -eq $layerTwo.VirtualNetworkId -or $layerTwo.VirtualNetworkId -ne 0 -or
            $layerTwo.ZoneId -cne $zone.Id -or $layerThree.Type -cne 'L3BasicNetwork' -or
            $layerThree.L2NetworkId -cne $layerTwo.Id -or $layerThree.EnableIPAM -cne $false -or
            $layerThree.ConnectionId -cne $server.Id -or $networkRange.L3NetworkId -cne $layerThree.Id) {
            throw 'Layer 2 and Layer 3 queries lost their types, parent identities or zero values.'
        }
        try {
            $null = $layerTwo | Get-ZSVirtL3Network -Server $other
            throw 'Expected the other connection to reject this Layer 2 object.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
        }
        try {
            $null = $group | Get-ZSVirtIPRange -Server $other
            throw 'Expected a connection ownership error.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*') { throw }
        }
        try {
            $null = Get-ZSVirtIPRange -L3Network $group
            throw 'Expected a mismatched parent error.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.protocol*') { throw }
        }
        $compute = Get-ZSVirtInstanceOffering 'example-*' -Server $server
        $disk = Get-ZSVirtDiskOffering -Server $server
        $images = Get-ZSVirtImageStorage -Server $server
        if ($compute.NumCpu -ne 3 -or $compute.MemoryGB -ne 2 -or $disk.CapacityGB -ne 17 -or
            $images.FreeSpaceBytes -ne 0 -or $null -eq $images.FreeSpaceBytes) {
            throw 'Units or a zero byte count were lost.'
        }
        $account = Get-ZSVirtAccount -Server $server
        $role = Get-ZSVirtRole -Server $server
        if ($account.Type -cne 'Normal' -or $role.Type -cne 'Custom' -or $role.PSObject.Properties['Policies']) {
            throw 'Account or role metadata did not match.'
        }
        try {
            $null = Get-ZSVirtRole -Server $server -Id $DeniedId
            throw 'Expected a permission error.'
        } catch {
            if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.authentication_failed*') { throw }
        }
        $security = Get-ZSVirtSecurityGroup -Server $server
        $rule = $security | Get-ZSVirtSecurityGroupRule
        $vip = Get-ZSVirtVip -Server $server
        $balancer = $vip | Get-ZSVirtLoadBalancer
        $listeners = @($balancer, $balancer | Get-ZSVirtLoadBalancerListener)
        $backend = $balancer | Get-ZSVirtLoadBalancerServerGroup
        if ($rule.SecurityGroupId -cne $security.Id -or $rule.StartPort -ne 443 -or $vip.IPAddress -cne '192.0.2.2' -or
            $balancer.VipId -cne $vip.Id -or $listeners.Count -ne 1 -or $listeners[0].LoadBalancerPort -ne 443 -or
            $backend.LoadBalancerId -cne $balancer.Id) {
            throw 'Network inventory did not preserve relationships and values.'
        }
    } finally {
        Disconnect-ZSVirtServer -Server $other
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
