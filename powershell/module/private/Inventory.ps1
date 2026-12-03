$script:Inventory = @{
    VM = @{ Command='instances'; Properties=[ordered]@{
        Name='name'; Description='description'; NumCpu='cpuNum'; MemoryBytes='memorySizeBytes'; RawState='state'
    }; GiB=@{MemoryGB='MemoryBytes'} }
    VMHost = @{ Command='hosts'; Properties=[ordered]@{
        Name='name'; ClusterId='clusterUuid'; ZoneId='zoneUuid'; ManagementIP='managementIp'
        HypervisorType='hypervisorType'; State='state'; ConnectionState='status'; Architecture='architecture'
        NumCpu='cpuCount'; CpuSocketCount='cpuSocketCount'; CpuTotalHz='totalCpuHz'; CpuAvailableHz='availableCpuHz'
        MemoryTotalBytes='totalMemoryBytes'; MemoryAvailableBytes='availableMemoryBytes'
    }; GiB=@{MemoryTotalGB='MemoryTotalBytes'; MemoryAvailableGB='MemoryAvailableBytes'} }
    Cluster = @{ Command='clusters'; Properties=[ordered]@{
        Name='name'; ZoneId='zoneUuid'; State='state'; Type='type'; HypervisorType='hypervisorType'; Architecture='architecture'
    } }
    HardDisk = @{ Command='disks'; Properties=[ordered]@{
        Name='name'; VMId='vmInstanceUuid'; Type='type'; DeviceId='deviceId'; RootImageId='rootImageUuid'
        CapacityBytes='sizeBytes'; ActualSizeBytes='actualSizeBytes'; DatastoreId='primaryStorageUuid'; State='state'; Status='status'
    }; GiB=@{CapacityGB='CapacityBytes'} }
    VolumeSnapshot = @{ Command='snapshots'; Properties=[ordered]@{
        Name='name'; Description='description'; VolumeId='volumeUuid'; TreeId='treeUuid'
        ParentId='parentUuid'; GroupId='groupUuid'; State='state'; Status='status'; Latest='latest'; SizeBytes='size'
    } }
    LongJob = @{ Command='long-jobs'; Properties=[ordered]@{
        Name='name'; State='state'; JobName='jobName'; TargetResourceId='targetResourceUuid'
        ParentId='parentUuid'; ExecuteTime='executeTime'; Description='description'
    } }
    Image = @{ Command='images'; Properties=[ordered]@{
        Name='name'; Description='description'; MediaType='mediaType'; State='state'; Status='status'
        Format='format'; SizeBytes='size'; ActualSizeBytes='actualSize'
    } }
    CDDrive = @{ Command='cdroms'; Properties=[ordered]@{
        Name='name'; VMId='vmInstanceUuid'; IsoId='isoUuid'; DeviceId='deviceId'
        Occupant='occupant'; Protocol='protocol'; Description='description'
    } }
    NetworkAdapter = @{ Command='nics'; Properties=[ordered]@{
        VMId='vmInstanceUuid'; L3NetworkId='l3NetworkUuid'; MacAddress='mac'; IPAddress='ip'
        Netmask='netmask'; Gateway='gateway'; IPVersion='ipVersion'; DeviceId='deviceId'; Type='type'; DriverType='driverType'
    } }
}

function Invoke-ZSVirtZql {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, Position=0)] [ValidateNotNullOrEmpty()] [string] $Query,
        [ValidateRange(1, 3600)] [int] $TimeoutSeconds = 120,
        [object] $Server
    )
    $connection = Get-ZSVirtConnection $Server
    $result = Invoke-ZSVirtConnected $connection @('zql','--request-timeout',"${TimeoutSeconds}s",'--',$Query) Object ([Math]::Min(3600, $TimeoutSeconds + 1)) $connection.Id
    if ($result['results'] -isnot [array]) {
        throw (New-ZSVirtError protocol 'zsvirt did not return ZQL result sets.' $connection.Id)
    }
    foreach ($set in $result['results']) {
        if ($set -isnot [System.Collections.IDictionary] -or
            ($null -ne $set['inventories'] -and $set['inventories'] -isnot [array])) {
            throw (New-ZSVirtError protocol 'zsvirt returned an invalid ZQL result set.' $connection.Id)
        }
    }
    $index = 0
    foreach ($set in $result['results']) {
        [pscustomobject] @{
            PSTypeName = 'ZSVirt.PowerCLI.ZqlResult'
            Index = $index
            Name = $set['name']
            Records = $set['inventories']
            Total = $set['total']
            Counts = $set['inventoryCounts']
            Aggregates = $set['inventoryAggregateFunctions']
            ReturnWith = $set['returnWith']
            Data = $set
            Server = $connection.Endpoint
            ConnectionId = $connection.Id
        }
        $index++
    }
}

function Read-ZSVirtRows {
    param($Connection, [string] $Type, [string[]] $Conditions, [string[]] $Scope, [double] $TimeoutSeconds=30,
        [string[]] $AdditionalFields)
    $schema = $script:Inventory[$Type]
    $fields = @('uuid') + @($schema.Properties.Values)
    if ($AdditionalFields) { $fields += $AdditionalFields }
    $milliseconds = [Math]::Max(1, [long] [Math]::Floor($TimeoutSeconds * 1000))
    $arguments = @('get',$schema.Command,'--all-pages','--sort','+uuid','--fields',($fields -join ','),'--request-timeout',"${milliseconds}ms")
    if ($Scope) { $arguments += $Scope }
    foreach ($condition in $Conditions) { $arguments += @('-q', $condition) }
    $rows = Invoke-ZSVirtConnected $Connection $arguments Array $TimeoutSeconds $Connection.Id
    foreach ($row in $rows) {
        if ($row -isnot [System.Collections.IDictionary] -or $row['uuid'] -isnot [string] -or
            $row['uuid'] -notmatch $script:UUIDPattern) {
            throw (New-ZSVirtError protocol 'zsvirt returned an invalid resource identity.' $Connection.Id)
        }
    }
    return ,$rows
}

function Convert-ZSVirtInventory {
    param($Row, $Connection, [string] $Type)
    $schema = $script:Inventory[$Type]
    $fields = [ordered]@{
        PSTypeName = "ZSVirt.PowerCLI.$Type"
        Id = $Row['uuid']
        ConnectionId = $Connection.Id
    }
    foreach ($key in $schema.Properties.Keys) {
        $source = $schema.Properties[$key]
        if (-not $Row.Contains($source)) {
            throw (New-ZSVirtError protocol 'zsvirt omitted a required inventory field.' $fields.Id)
        }
        $fields[$key] = $Row[$source]
    }
    if ($schema.ContainsKey('GiB')) {
        foreach ($key in $schema.GiB.Keys) {
            $bytes = $fields[$schema.GiB[$key]]
            if ($null -ne $bytes -and (($bytes -isnot [long] -and $bytes -isnot [int]) -or $bytes -lt 0)) {
                throw (New-ZSVirtError protocol 'zsvirt returned an invalid byte count.' $fields.Id)
            }
            $fields[$key] = if ($null -ne $bytes) { [decimal] $bytes / 1GB } else { $null }
        }
    }
    if ($Type -eq 'VM') {
        $cpu = $fields.NumCpu
        if ($null -ne $cpu -and (($cpu -isnot [long] -and $cpu -isnot [int]) -or $cpu -lt 0 -or $cpu -gt [int]::MaxValue)) {
            throw (New-ZSVirtError protocol 'zsvirt returned an invalid CPU count.' $fields.Id)
        }
        if ($null -ne $cpu) { $fields.NumCpu = [int] $cpu }
        $fields.PowerState = switch ($fields.RawState) {
            Running { 'PoweredOn' }
            Stopped { 'PoweredOff' }
            Paused { 'Suspended' }
            default { 'Unknown' }
        }
    }
    if ($Type -ceq 'HardDisk') {
        $fields.Attached = -not [string]::IsNullOrEmpty($fields.VMId)
    }
    $object = [pscustomobject] $fields
    $identity = @{Id=$fields.Id; Type=$Type}
    if ($Type -ceq 'VM') { $identity.Epoch = [long] $Connection.VMEpochs[$fields.Id] }
    $Connection.Objects.Add($object.PSObject, $identity)
    return $object
}

function Select-ZSVirtRows {
    param($Connection, [string] $Type, [string[]] $Name=@(), [string[]] $Id=@(), [bool] $Exact, [string[]] $Scope=@(), [string[]] $Conditions=@())
    $queries = @()
    if ($Id.Count) {
        $queries = @($Id | Select-Object -Unique | ForEach-Object { @{ Id=$_; Condition="uuid=$_" } })
    } elseif ($Exact -and $Name.Count) {
        $queries = @($Name | Select-Object -Unique | ForEach-Object { @{ Name=$_; Condition="name=$_" } })
    } else {
        $queries = @(@{})
    }
    $emitted = @{}
    foreach ($query in $queries) {
        $selected = @($Conditions | Where-Object { $_ })
        if ($query.ContainsKey('Condition')) { $selected += $query.Condition }
        $exactNames = if ($query.ContainsKey('Name')) { $query.Name } else { $Name }
        $rows = Read-ZSVirtRows $Connection $Type $selected $Scope
        foreach ($row in $rows) {
            if ($query.ContainsKey('Id') -and $row['uuid'] -ine $query.Id) {
                throw (New-ZSVirtError protocol 'zsvirt returned a different resource UUID.' $query.Id)
            }
            if ($Exact -and $Name.Count -and $row['name'] -cnotin $exactNames) { continue }
            if ($Name.Count -and -not $Exact) {
                $matched = $false
                foreach ($pattern in $Name) {
                    if ($row['name'] -like $pattern) { $matched = $true; break }
                }
                if (-not $matched) { continue }
            }
            if (-not $emitted.ContainsKey($row['uuid'])) {
                $emitted[$row['uuid']] = $true
                $row
            }
        }
    }
}

function Read-ZSVirtVMDetail {
    param($Connection, [string] $Id)
    $detail = Invoke-ZSVirtConnected $Connection @('describe','instance',$Id,'--uuid-only','--request-timeout','25s') Object 30 $Id
    $resource = $detail['resource']
    $related = $detail['related']
    if ($detail['kind'] -cne 'instance' -or $resource -isnot [System.Collections.IDictionary] -or
        $resource['uuid'] -ine $Id -or $related -isnot [System.Collections.IDictionary] -or
        $related['l3Networks'] -isnot [System.Collections.IDictionary]) {
        throw (New-ZSVirtError protocol 'zsvirt did not return detail for the selected VM.' $Id)
    }
    $row = @{uuid=$resource['uuid']}
    foreach ($field in $script:Inventory.VM.Properties.Values) { $row[$field] = $resource[$field] }
    $properties = @{}
    foreach ($relation in @(
        @{Key='host'; Field='hostUuid'; Property='Host'},
        @{Key='image'; Field='imageUuid'; Property='Image'},
        @{Key='instanceOffering'; Field='instanceOfferingUuid'; Property='InstanceOffering'}
    )) {
        $parentId = $resource[$relation.Field]
        $parent = $related[$relation.Key]
        if (($parentId -and $parentId -notmatch $script:UUIDPattern) -or
            ($null -ne $parent -and ($parent -isnot [System.Collections.IDictionary] -or -not $parentId -or
                $parent['uuid'] -ine $parentId -or ($null -ne $parent['name'] -and $parent['name'] -isnot [string])))) {
            throw (New-ZSVirtError protocol 'zsvirt returned a different related resource identity.' $Id)
        }
        $properties[$relation.Property+'Id'] = $parentId
        $properties[$relation.Property+'Name'] = if ($null -ne $parent) { $parent['name'] }
    }
    $networks = $related['l3Networks']
    foreach ($networkId in $networks.Keys) {
        $network = $networks[$networkId]
        if ($networkId -notmatch $script:UUIDPattern -or
            ($null -ne $network -and ($network -isnot [System.Collections.IDictionary] -or $network['uuid'] -ine $networkId))) {
            throw (New-ZSVirtError protocol 'zsvirt returned a different network identity.' $Id)
        }
    }
    $properties.L3NetworkIds = [string[]] @($networks.Keys | Sort-Object -CaseSensitive)
    $warnings = $detail['warnings']
    if ($null -ne $warnings -and $warnings -isnot [array]) {
        throw (New-ZSVirtError protocol 'zsvirt returned invalid VM detail warnings.' $Id)
    }
    $properties.Warnings = [string[]] @(foreach ($warning in $warnings) {
        if ($warning -isnot [string]) {
            throw (New-ZSVirtError protocol 'zsvirt returned invalid VM detail warnings.' $Id)
        }
        if ($warning -cmatch '\A(?:host|image|instanceOffering|l3-network) unavailable: (?:operation_failed|invalid_arguments|authentication_failed|not_found|conflict|timeout|connection_failed|api_failed|output_failed|canceled)\z') {
            $warning
        } else {
            'related resource unavailable: operation_failed'
        }
    })
    $vm = Convert-ZSVirtInventory $row $Connection VM
    $vm | Add-Member -NotePropertyMembers $properties
    return $vm
}

function Get-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName = 'Name')]
    param(
        [Parameter(Position=0, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [Parameter(ParameterSetName='Name')] [switch] $Exact,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server,
        [switch] $Detail
    )
    if ($Detail -and ($PSCmdlet.ParameterSetName -cne 'Id' -or $Id.Count -ne 1)) {
        throw (New-ZSVirtError invalid_arguments '-Detail requires one exact VM UUID with -Id.')
    }
    $connection = Get-ZSVirtConnection $Server
    if ($Detail) {
        Read-ZSVirtVMDetail $connection $Id[0]
        return
    }
    foreach ($row in (Select-ZSVirtRows $connection VM $Name $Id $Exact.IsPresent)) {
        Convert-ZSVirtInventory $row $connection VM
    }
}

function Get-ZSVirtCluster {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server,
        [ValidateNotNullOrEmpty()] [object[]] $Zone=@()
    )
    Get-ZSVirtCatalogInventory Cluster $Name $Id $Server -Parent $Zone -ParentType Zone -ParentField zoneUuid
}

function Get-ZSVirtVMHost {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [ValidateNotNullOrEmpty()] [object[]] $Cluster=@(),
        [object] $Server
    )
    $targets = if ($Cluster.Count) {
        foreach ($item in $Cluster) {
            @{ Connection=(Get-ZSVirtObjectConnection $item Cluster $Server); Id=$item.Id }
        }
    } else {
        @{ Connection=(Get-ZSVirtConnection $Server); Id=$null }
    }
    $emitted = @{}
    foreach ($target in $targets) {
        $conditions = if ($target.Id) { "clusterUuid=$($target.Id)" }
        foreach ($row in (Select-ZSVirtRows $target.Connection VMHost $Name $Id $false -Conditions $conditions)) {
            if ($target.Id -and $row['clusterUuid'] -ine $target.Id) {
                throw (New-ZSVirtError protocol 'zsvirt returned a host from a different cluster.' $target.Id)
            }
            $key = "$($target.Connection.Id)/$($row['uuid'])"
            if (-not $emitted.ContainsKey($key)) {
                $emitted[$key] = $true
                Convert-ZSVirtInventory $row $target.Connection VMHost
            }
        }
    }
}

function Resolve-ZSVirtInventoryTarget {
    param([object] $Reference, [string] $Type, [object] $Server, [double] $TimeoutSeconds, [string[]] $Scope)
    if ($Reference -isnot [string]) {
        return @{ Connection=(Get-ZSVirtObjectConnection $Reference $Type $Server); Resource=$Reference }
    }
    $id = Resolve-ZSVirtResourceId $Reference $Type $Server
    $connection = Get-ZSVirtConnection $Server
    $rows = Read-ZSVirtRows $connection $Type @("uuid=$id") -Scope $Scope -TimeoutSeconds ([Math]::Min(25, $TimeoutSeconds))
    if ($rows.Count -eq 0) {
        throw (New-ZSVirtError not_found "The selected $Type was not found." $id)
    }
    if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $id) {
        throw (New-ZSVirtError protocol "zsvirt did not return a unique $Type for the selected UUID." $id)
    }
    return @{ Connection=$connection; Resource=(Convert-ZSVirtInventory $rows[0] $connection $Type) }
}

function Resolve-ZSVirtDeviceTarget {
    param([object] $Reference, [string] $Type, [object] $VM, [object] $Server, [double] $TimeoutSeconds)
    $vmId = $null
    if ($Reference -is [string]) {
        if ($null -eq $VM) {
            throw (New-ZSVirtError invalid_arguments 'Specify -VM when selecting a device by UUID.')
        }
        $clock = [Diagnostics.Stopwatch]::StartNew()
        $parent = Resolve-ZSVirtInventoryTarget $VM VM $Server $TimeoutSeconds
        $vmId = $parent.Resource.Id
        $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $Reference
        $selection = Resolve-ZSVirtInventoryTarget $Reference $Type $parent.Connection.Public $remaining -Scope @('--vm',$vmId)
    } else {
        $selection = Resolve-ZSVirtInventoryTarget $Reference $Type $Server $TimeoutSeconds
        if ($null -ne $VM) {
            $vmId = Resolve-ZSVirtResourceId $VM VM $selection.Connection.Public
        }
    }
    $device = $selection.Resource
    if ($device.VMId -notmatch $script:UUIDPattern -or ($vmId -and $device.VMId -ine $vmId)) {
        throw (New-ZSVirtError conflict 'The device does not identify the selected VM.' $device.Id)
    }
    return $selection
}

function Get-ZSVirtDeviceInventory {
    param([object[]] $VM, [string] $Type, [string[]] $Name, [string[]] $Id, [object] $Server, [switch] $IncludeNetworkName)
    $targets = @(
        foreach ($item in $VM) {
            @{ Connection=(Get-ZSVirtObjectConnection $item VM $Server); Id=$item.Id }
        }
    )
    $queried = @{}
    foreach ($target in $targets) {
        $key = "$($target.Connection.Id)/$($target.Id)"
        if ($queried.ContainsKey($key)) { continue }
        $queried[$key] = $true
        $rows = Select-ZSVirtRows $target.Connection $Type $Name $Id $false -Scope @('--vm',$target.Id)
        foreach ($row in $rows) {
            if ($row['vmInstanceUuid'] -ine $target.Id) {
                throw (New-ZSVirtError protocol 'zsvirt returned a device from a different VM.' $target.Id)
            }
            $object = Convert-ZSVirtInventory $row $target.Connection $Type
            if ($Type -eq 'NetworkAdapter') {
                $networkName = $null
                $binding = $null
                if ($IncludeNetworkName -and $object.L3NetworkId) {
                    $detail = Read-ZSVirtNICDetail $target.Connection $object 30 25
                    $binding = $detail['binding']
                    $network = if ($detail['related']['portGroup']) { $detail['related']['portGroup'] } else { $detail['related']['l3Network'] }
                    if ($network) {
                        if ($network['uuid'] -ine $object.L3NetworkId) {
                            throw (New-ZSVirtError protocol 'zsvirt returned a different network identity.' $object.Id)
                        }
                        $networkName = $network['name']
                    }
                }
                $object | Add-Member -NotePropertyMembers @{
                    NetworkName=$networkName
                    BindingStatus=if ($binding) { $binding['status'] }
                    PortGroupId=if ($binding) { $binding['portGroupUuid'] }
                    VSwitchId=if ($binding) { $binding['vSwitchUuid'] }
                    L2NetworkId=if ($binding) { $binding['l2NetworkUuid'] }
                }
            }
            $object
        }
    }
}

function Read-ZSVirtNICDetail {
    param($Connection, $Adapter, [double] $TimeoutSeconds, [double] $RequestSeconds=$TimeoutSeconds)
    $milliseconds = [Math]::Max(1, [long] [Math]::Floor($RequestSeconds * 1000))
    $detail = Invoke-ZSVirtConnected $Connection @('describe','nic',$Adapter.Id,'--request-timeout',"${milliseconds}ms") Object $TimeoutSeconds $Adapter.Id
    if ($detail['kind'] -cne 'nic' -or $detail['resource']['uuid'] -ine $Adapter.Id -or
        $detail['resource']['vmInstanceUuid'] -ine $Adapter.VMId -or $detail['binding']['l3NetworkUuid'] -ine $Adapter.L3NetworkId) {
        throw (New-ZSVirtError protocol 'zsvirt returned a different network adapter binding.' $Adapter.Id)
    }
    return $detail
}

function Get-ZSVirtHardDisk {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { $targets.AddRange($VM) }
    end { Get-ZSVirtDeviceInventory $targets.ToArray() HardDisk $Name $Id $Server }
}

function Get-ZSVirtNetworkAdapter {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server,
        [switch] $IncludeNetworkName
    )
    begin { $targets = [System.Collections.Generic.List[object]]::new() }
    process { $targets.AddRange($VM) }
    end { Get-ZSVirtDeviceInventory $targets.ToArray() NetworkAdapter @() $Id $Server -IncludeNetworkName:$IncludeNetworkName }
}

function New-ZSVirtNetworkAdapter {
    [CmdletBinding(DefaultParameterSetName='Native', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, Position=1, ParameterSetName='Native')] [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $PortGroupId,
        [Parameter(Mandatory, Position=2, ParameterSetName='Native')] [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $VSwitchId,
        [Parameter(Position=3)] [object] $Server,
        [Parameter(Position=4)] [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [Parameter(Position=5)] [ValidateNotNullOrEmpty()] [string] $StaticIP,
        [Parameter(Position=6)] [ValidateNotNullOrEmpty()] [string] $DriverType,
        [Parameter(Position=7)] [ValidateNotNullOrEmpty()] [string] $MacAddress,
        [Parameter(Mandatory, ParameterSetName='Network')] [ValidateNotNullOrEmpty()] [object] $L3Network
    )
    begin {
        $arguments = @()
        $settings = ''
        if ($PSBoundParameters.ContainsKey('StaticIP')) {
            $arguments += @('--static-ip',$StaticIP)
            $settings += " with static IP $StaticIP"
        }
        if ($PSBoundParameters.ContainsKey('DriverType')) {
            $arguments += @('--driver-type',$DriverType)
            $settings += " with driver $DriverType"
        }
        if ($PSBoundParameters.ContainsKey('MacAddress')) {
            $arguments += @('--mac',$MacAddress)
            $settings += " with MAC $MacAddress"
        }
        $fixedAddress = $PSBoundParameters.ContainsKey('StaticIP') -or $PSBoundParameters.ContainsKey('MacAddress')
        $targets = [System.Collections.Generic.List[object]]::new()
        $attachAdapter = {
            param($Target)
            try {
                $clock = [System.Diagnostics.Stopwatch]::StartNew()
                $selection = Resolve-ZSVirtInventoryTarget $target VM $Server $TimeoutSeconds
                $connection = $selection.Connection
                $uuid = $selection.Resource.Id
                $groupId, $switchId = $PortGroupId, $VSwitchId
                $basicL3 = $null
                if ($PSCmdlet.ParameterSetName -ceq 'Network') {
                    $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                    $group = Resolve-ZSVirtVMNetworkReference $L3Network $connection $remaining
                    if ($group.Type -ieq 'L3BasicNetwork') {
                        $basicL3 = $group
                    } else {
                        $groupId, $switchId = $group.Id, $group.VSwitchId
                    }
                }
                $l3Id = $groupId
                $command = 'attach-port-group'
                $targetArgs = @('--port-group',$groupId,'--vswitch',$switchId)
                $action = "Attach port group $groupId on vSwitch $switchId$settings"
                if ($basicL3) {
                    $l3Id = $basicL3.Id
                    $command = 'attach-l3'
                    $targetArgs = @('--l3-network',$l3Id)
                    $action = "Attach L3 network $l3Id on L2 $($basicL3.L2NetworkId)$settings"
                }
                $clock.Stop()
                if (-not $PSCmdlet.ShouldProcess("VM $uuid on $($connection.Endpoint)", $action)) { return }
                $clock.Start()
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $milliseconds = [long] [Math]::Floor($remaining * 1000)
                $scope = $targetArgs + @('--yes','--request-timeout',"${milliseconds}ms")
                $change = Invoke-ZSVirtConnected $connection (@('instance',$command,$uuid) + $scope + $arguments) Object $remaining $uuid
                $id = $change['nicUuid']
                if ($change['operation'] -cne 'attach-port-group' -or $change['status'] -cne 'succeeded' -or
                    $change['vmUuid'] -ine $uuid -or $id -notmatch $script:UUIDPattern -or
                    ($basicL3 -and ($change['l3NetworkUuid'] -ine $l3Id -or $change['l2NetworkUuid'] -ine $basicL3.L2NetworkId)) -or
                    (!$basicL3 -and ($change['portGroupUuid'] -ine $groupId -or $change['vSwitchUuid'] -ine $switchId))) {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm the expected NIC attachment.' $uuid)
                }
                $binding = $change['binding']
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $id
                $rows = Read-ZSVirtRows $connection NetworkAdapter @("uuid=$id") -Scope @('--vm',$uuid) -TimeoutSeconds $remaining
                if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $id -or $rows[0]['vmInstanceUuid'] -ine $uuid -or
                    $rows[0]['l3NetworkUuid'] -ine $l3Id -or $binding['status'] -cne 'resolved' -or
                    ($basicL3 -and ($binding['l3NetworkUuid'] -ine $l3Id -or $binding['l2NetworkUuid'] -ine $basicL3.L2NetworkId)) -or
                    (!$basicL3 -and ($binding['portGroupUuid'] -ine $groupId -or $binding['vSwitchUuid'] -ine $switchId))) {
                    throw (New-ZSVirtError conflict 'The new NIC did not retain the requested L3 binding.' $id)
                }
                $adapter = Convert-ZSVirtInventory $rows[0] $connection NetworkAdapter
                $adapter | Add-Member -NotePropertyMembers @{
                    NetworkName=$null; BindingStatus=$binding['status']; PortGroupId=$groupId
                    VSwitchId=$switchId; L2NetworkId=$binding['l2NetworkUuid']
                }
                $adapter
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
    process {
        if ($fixedAddress) {
            $targets.AddRange($VM)
        } else {
            foreach ($target in $VM) {
                & $attachAdapter $target
            }
        }
    }
    end {
        if ($fixedAddress) {
            if ($targets.Count -ne 1) {
                throw (New-ZSVirtError invalid_arguments 'Specify exactly one VM when requesting a static IP or custom MAC.')
            }
            & $attachAdapter $targets[0]
        }
    }
}

function Remove-ZSVirtNetworkAdapter {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='High')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline)] [ValidateNotNullOrEmpty()] [object[]] $NetworkAdapter,
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $PortGroupId,
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string] $VSwitchId,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300,
        [ValidateNotNullOrEmpty()] [object] $VM
    )
    begin {
        if ($PSBoundParameters.ContainsKey('PortGroupId') -ne $PSBoundParameters.ContainsKey('VSwitchId')) {
            throw (New-ZSVirtError invalid_arguments 'Specify -PortGroupId and -VSwitchId together.')
        }
    }
    process {
        foreach ($target in $NetworkAdapter) {
            try {
                $clock = [System.Diagnostics.Stopwatch]::StartNew()
                $selection = Resolve-ZSVirtDeviceTarget $target NetworkAdapter $VM $Server $TimeoutSeconds
                $connection = $selection.Connection
                $adapter = $selection.Resource
                $uuid, $vmId = $adapter.Id, $adapter.VMId
                $groupId, $switchId = $PortGroupId, $VSwitchId
                $basicL3 = $false
                if (!$groupId) {
                    $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                    $detail = Read-ZSVirtNICDetail $connection $adapter $remaining
                    $binding = $detail['binding']
                    if ($binding['status'] -ceq 'not_port_group') {
                        $l3 = $detail['related']['l3Network']
                        if ($l3['type'] -ine 'L3BasicNetwork' -or $binding['l3NetworkUuid'] -ine $adapter.L3NetworkId -or
                            $adapter.L3NetworkId -notmatch $script:UUIDPattern) {
                            throw (New-ZSVirtError conflict 'The adapter has no supported L3 binding.' $uuid)
                        }
                        $basicL3 = $true
                    } elseif ($binding['status'] -cne 'resolved' -or $binding['portGroupUuid'] -ine $adapter.L3NetworkId -or
                        $binding['portGroupUuid'] -notmatch $script:UUIDPattern -or $binding['vSwitchUuid'] -notmatch $script:UUIDPattern) {
                        throw (New-ZSVirtError conflict 'The adapter has no verified native port group and vSwitch binding.' $uuid)
                    } else {
                        $groupId, $switchId = $binding['portGroupUuid'], $binding['vSwitchUuid']
                    }
                }
                $command = 'detach-port-group'
                $scope = @('--port-group',$groupId,'--vswitch',$switchId)
                $action = "Detach port group $groupId on vSwitch $switchId"
                if ($basicL3) {
                    $command = 'detach-l3'
                    $scope = @('--l3-network',$adapter.L3NetworkId)
                    $action = "Detach L3 network $($adapter.L3NetworkId)"
                }
                $clock.Stop()
                if (-not $PSCmdlet.ShouldProcess("NIC $uuid on $($connection.Endpoint)", $action)) { continue }
                $clock.Start()
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $milliseconds = [long] [Math]::Floor($remaining * 1000)
                $change = Invoke-ZSVirtConnected $connection (@('instance',$command,$vmId,
                    '--nic',$uuid,'--yes','--request-timeout',"${milliseconds}ms") + $scope) Object $remaining $uuid
                if ($change['operation'] -cne 'detach-port-group' -or $change['status'] -cne 'succeeded' -or
                    $change['nicUuid'] -ine $uuid -or $change['vmUuid'] -ine $vmId -or
                    ($basicL3 -and $change['l3NetworkUuid'] -ine $adapter.L3NetworkId) -or
                    (!$basicL3 -and ($change['portGroupUuid'] -ine $groupId -or $change['vSwitchUuid'] -ine $switchId))) {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm the expected NIC detachment.' $uuid)
                }
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Get-ZSVirtUsage {
    [CmdletBinding()]
    param(
        [ValidateSet('all','capacity','load')] [string] $Section='all',
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=30
    )
    $connection = Get-ZSVirtConnection $Server
    $result = Invoke-ZSVirtConnected $connection @('monitor','usage','--section',$Section.ToLowerInvariant(),
        '--request-timeout',"${TimeoutSeconds}s") Object $TimeoutSeconds $connection.Id
    [pscustomobject]@{ ConnectionId=$connection.Id; Capacity=$result['capacity']; Load=$result['load'] }
}
