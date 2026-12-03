foreach ($entry in @{
    Zone = @{ Command='zones'; Properties=[ordered]@{
        Name='name'; State='state'; Type='type'; Description='description'
    } }
    DiskOffering = @{ Command='disk-offerings'; Properties=[ordered]@{
        Name='name'; CapacityBytes='diskSize'; Type='type'; State='state'; AllocatorStrategy='allocatorStrategy'; Description='description'
    }; GiB=@{CapacityGB='CapacityBytes'} }
    InstanceOffering = @{ Command='instance-offerings'; Properties=[ordered]@{
        Name='name'; NumCpu='cpuNum'; MemoryBytes='memorySize'; Type='type'; State='state'; AllocatorStrategy='allocatorStrategy'; Description='description'
    }; GiB=@{MemoryGB='MemoryBytes'} }
    PrimaryStorage = @{ Command='primary-storages'; Properties=[ordered]@{
        Name='name'; ZoneId='zoneUuid'; Type='type'; State='state'; Status='status'
        CapacityBytes='totalCapacity'; FreeSpaceBytes='availableCapacity'; PhysicalCapacityBytes='totalPhysicalCapacity'
        PhysicalFreeSpaceBytes='availablePhysicalCapacity'; SystemUsedCapacityBytes='systemUsedCapacity'; Description='description'
    }; GiB=@{CapacityGB='CapacityBytes'; FreeSpaceGB='FreeSpaceBytes'} }
    ImageStorage = @{ Command='image-storages'; Properties=[ordered]@{
        Name='name'; Type='type'; State='state'; Status='status'; CapacityBytes='totalCapacity'; FreeSpaceBytes='availableCapacity'; Description='description'
    }; GiB=@{CapacityGB='CapacityBytes'; FreeSpaceGB='FreeSpaceBytes'} }
    VSwitch = @{ Command='vswitches'; Properties=[ordered]@{
        Name='name'; ZoneId='zoneUuid'; VSwitchType='vSwitchType'; IsDistributed='isDistributed'; VSwitchIndex='vSwitchIndex'
        PhysicalInterface='physicalInterface'; VirtualNetworkId='virtualNetworkId'; Type='type'; Description='description'
    } }
    PortGroup = @{ Command='port-groups'; Properties=[ordered]@{
        Name='name'; VSwitchId='vSwitchUuid'; L2NetworkId='l2NetworkUuid'; ZoneId='zoneUuid'
        VlanMode='vlanMode'; VlanId='vlanId'; VlanRanges='vlanRanges'; State='state'; Type='type'; Description='description'
    } }
    L2Network = @{ Command='l2-networks'; Properties=[ordered]@{
        Name='name'; ZoneId='zoneUuid'; Type='type'; VirtualNetworkId='virtualNetworkId'; PhysicalInterface='physicalInterface'
    } }
    L3Network = @{ Command='l3-networks'; Properties=[ordered]@{
        Name='name'; L2NetworkId='l2NetworkUuid'; ZoneId='zoneUuid'; Type='type'; State='state'
        IPVersion='ipVersion'; DnsDomain='dnsDomain'; System='system'; Category='category'; EnableIPAM='enableIPAM'
    } }
    IPRange = @{ Command='ip-ranges'; Properties=[ordered]@{
        Name='name'; L3NetworkId='l3NetworkUuid'; StartIP='startIp'; EndIP='endIp'; Netmask='netmask'
        Gateway='gateway'; CIDR='networkCidr'; IPVersion='ipVersion'; AddressMode='addressMode'; PrefixLength='prefixLen'
    } }
    Account = @{ Command='accounts'; Properties=[ordered]@{
        Name='name'; Type='type'; State='state'; Description='description'; CreateDate='createDate'
    } }
    AccountGroup = @{ Command='account-groups'; Properties=[ordered]@{
        Name='name'; ParentId='parentUuid'; RootGroupId='rootGroupUuid'; Description='description'
    } }
    Role = @{ Command='roles'; Properties=[ordered]@{
        Name='name'; Type='type'; Description='description'; CreateDate='createDate'
    } }
    SecurityGroup = @{ Command='security-groups'; Properties=[ordered]@{
        Name='name'; State='state'; IPVersion='ipVersion'; Description='description'
    } }
    SecurityGroupRule = @{ Command='security-group-rules'; Properties=[ordered]@{
        SecurityGroupId='securityGroupUuid'; Direction='type'; IPVersion='ipVersion'; Protocol='protocol'; Priority='priority'
        StartPort='startPort'; EndPort='endPort'; AllowedCidr='allowedCidr'; Action='action'; State='state'
        SourceIPRange='srcIpRange'; DestinationIPRange='dstIpRange'; SourcePortRange='srcPortRange'; DestinationPortRange='dstPortRange'
        RemoteSecurityGroupId='remoteSecurityGroupUuid'; Description='description'
    } }
    Vip = @{ Command='vips'; Properties=[ordered]@{
        Name='name'; L3NetworkId='l3NetworkUuid'; IPAddress='ip'; State='state'; Gateway='gateway'; Netmask='netmask'
        PrefixLength='prefixLen'; ServiceProvider='serviceProvider'; System='system'; UseFor='useFor'; Description='description'
    } }
    LoadBalancer = @{ Command='load-balancers'; Properties=[ordered]@{
        Name='name'; VipId='vipUuid'; State='state'; Type='type'; Description='description'
    } }
    LoadBalancerListener = @{ Command='load-balancer-listeners'; Properties=[ordered]@{
        Name='name'; LoadBalancerId='loadBalancerUuid'; Protocol='protocol'; LoadBalancerPort='loadBalancerPort'
        InstancePort='instancePort'; ServerGroupId='serverGroupUuid'; Description='description'
    } }
    LoadBalancerServerGroup = @{ Command='load-balancer-server-groups'; Properties=[ordered]@{
        Name='name'; LoadBalancerId='loadBalancerUuid'; Description='description'
    } }
}.GetEnumerator()) {
    $script:Inventory[$entry.Key] = $entry.Value
}

function Get-ZSVirtCatalogInventory {
    param([string] $Type, [string[]] $Name=@(), [string[]] $Id=@(), [object] $Server,
          [object[]] $Parent=@(), [string[]] $ParentType, [string] $ParentField)

    $targets = if ($Parent.Count) {
        foreach ($item in $Parent) {
            @{ Connection=(Get-ZSVirtObjectConnection $item $ParentType $Server); Id=$item.Id }
        }
    } else {
        @{ Connection=(Get-ZSVirtConnection $Server); Id=$null }
    }
    $searched = @{}
    $emitted = @{}
    foreach ($target in $targets) {
        $connection = $target.Connection
        $filterKey = "$($connection.Id)/$($target.Id)"
        if ($searched.ContainsKey($filterKey)) { continue }
        $searched[$filterKey] = $true
        $conditions = if ($target.Id) { "${ParentField}=$($target.Id)" }
        foreach ($row in (Select-ZSVirtRows $connection $Type $Name $Id $false -Conditions $conditions)) {
            if ($target.Id -and $row[$ParentField] -ine $target.Id) {
                throw (New-ZSVirtError protocol 'zsvirt returned an inventory row outside the selected parent.' $target.Id)
            }
            $identity = "$($connection.Id)/$($row['uuid'])"
            if ($emitted.ContainsKey($identity)) { continue }
            $emitted[$identity] = $true
            Convert-ZSVirtInventory $row $connection $Type
        }
    }
}

function Get-ZSVirtZone {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory Zone $Name $Id $Server
}

function Get-ZSVirtDiskOffering {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory DiskOffering $Name $Id $Server
}

function Get-ZSVirtInstanceOffering {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory InstanceOffering $Name $Id $Server
}

function Get-ZSVirtImageStorage {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory ImageStorage $Name $Id $Server
}

function Get-ZSVirtAccount {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server,
        [switch] $IncludeRoleGrants,
        [switch] $IncludeInheritedRoles
    )
    $connection = Get-ZSVirtConnection $Server
    foreach ($account in (Get-ZSVirtCatalogInventory Account $Name $Id $connection.Public)) {
        if ($IncludeRoleGrants -or $IncludeInheritedRoles) {
            $arguments = @('describe','account',$account.Id,'--uuid-only')
            if ($IncludeInheritedRoles) { $arguments += '--include-inherited-roles' }
            $detail = Invoke-ZSVirtConnected $connection $arguments Object
            if ($detail['account']['uuid'] -ine $account.Id -or $detail['directRoleGrants'] -isnot [array] -or
                $detail['inheritedRoleGrants'] -isnot [array]) {
                throw (New-ZSVirtError protocol 'zsvirt did not return role grants for the selected account.' $account.Id)
            }
            $account | Add-Member -NotePropertyMembers @{
                DirectRoleGrants=$detail['directRoleGrants']; InheritedRoleGrants=$detail['inheritedRoleGrants']
            }
        }
        $account
    }
}

function Get-ZSVirtRole {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory Role $Name $Id $Server
}

function Get-ZSVirtAccountGroup {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [switch] $IncludeAccess,
        [switch] $IncludeInheritedRoles,
        [object] $Server
    )
    $connection = Get-ZSVirtConnection $Server
    foreach ($group in (Get-ZSVirtCatalogInventory AccountGroup $Name $Id $connection.Public)) {
        if ($IncludeAccess -or $IncludeInheritedRoles) {
            $arguments = @('describe','account-group',$group.Id,'--uuid-only')
            if ($IncludeInheritedRoles) { $arguments += '--include-inherited-roles' }
            $detail = Invoke-ZSVirtConnected $connection $arguments Object
            if ($detail['group']['uuid'] -ine $group.Id -or $detail['members'] -isnot [array] -or
                $detail['directRoles'] -isnot [array] -or $detail['inheritedRoleGroups'] -isnot [array]) {
                throw (New-ZSVirtError protocol 'zsvirt did not return access details for the selected account group.' $group.Id)
            }
            $group | Add-Member -NotePropertyMembers @{
                Members=$detail['members']; DirectRoles=$detail['directRoles']; InheritedRoleGroups=$detail['inheritedRoleGroups']
            }
        }
        $group
    }
}

function Get-ZSVirtSecurityGroup {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory SecurityGroup $Name $Id $Server
}

function Get-ZSVirtVip {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    Get-ZSVirtCatalogInventory Vip $Name $Id $Server
}

function Get-ZSVirtPrimaryStorage {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $Zone,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($Zone) } }
    end { Get-ZSVirtCatalogInventory PrimaryStorage $Name $Id $Server -Parent $targets.ToArray() -ParentType Zone -ParentField zoneUuid }
}

function Get-ZSVirtVSwitch {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $Zone,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($Zone) } }
    end { Get-ZSVirtCatalogInventory VSwitch $Name $Id $Server -Parent $targets.ToArray() -ParentType Zone -ParentField zoneUuid }
}

function Get-ZSVirtPortGroup {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $VSwitch,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($VSwitch) } }
    end { Get-ZSVirtCatalogInventory PortGroup $Name $Id $Server -Parent $targets.ToArray() -ParentType VSwitch -ParentField vSwitchUuid }
}

function Get-ZSVirtL2Network {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $Zone,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($Zone) } }
    end { Get-ZSVirtCatalogInventory L2Network $Name $Id $Server -Parent $targets.ToArray() -ParentType Zone -ParentField zoneUuid }
}

function Get-ZSVirtL3Network {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $L2Network,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($L2Network) } }
    end { Get-ZSVirtCatalogInventory L3Network $Name $Id $Server -Parent $targets.ToArray() -ParentType L2Network -ParentField l2NetworkUuid }
}

function Get-ZSVirtIPRange {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)] [Alias('L3Network')]
        [ValidateNotNullOrEmpty()] [object[]] $PortGroup,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($PortGroup) } }
    end { Get-ZSVirtCatalogInventory IPRange $Name $Id $Server -Parent $targets.ToArray() -ParentType PortGroup,L3Network -ParentField l3NetworkUuid }
}

function Get-ZSVirtSecurityGroupRule {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $SecurityGroup,
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($SecurityGroup) } }
    end { Get-ZSVirtCatalogInventory SecurityGroupRule @() $Id $Server -Parent $targets.ToArray() -ParentType SecurityGroup -ParentField securityGroupUuid }
}

function Get-ZSVirtLoadBalancer {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $Vip,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($Vip) } }
    end { Get-ZSVirtCatalogInventory LoadBalancer $Name $Id $Server -Parent $targets.ToArray() -ParentType Vip -ParentField vipUuid }
}

function Get-ZSVirtLoadBalancerListener {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $LoadBalancer,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($LoadBalancer) } }
    end { Get-ZSVirtCatalogInventory LoadBalancerListener $Name $Id $Server -Parent $targets.ToArray() -ParentType LoadBalancer -ParentField loadBalancerUuid }
}

function Get-ZSVirtLoadBalancerServerGroup {
    [CmdletBinding(DefaultParameterSetName='Inventory')]
    param(
        [Parameter(Mandatory, ParameterSetName='ByParent', ValueFromPipeline)]
        [ValidateNotNullOrEmpty()] [object[]] $LoadBalancer,
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { if ($PSCmdlet.ParameterSetName -ceq 'ByParent') { $targets.AddRange($LoadBalancer) } }
    end { Get-ZSVirtCatalogInventory LoadBalancerServerGroup $Name $Id $Server -Parent $targets.ToArray() -ParentType LoadBalancer -ParentField loadBalancerUuid }
}
