$script:Inventory = @{
    VM = @{ Command='instances'; Properties=[ordered]@{
        Name='name'; NumCpu='cpuNum'; MemoryBytes='memorySizeBytes'; RawState='state'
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
        Name='name'; VMId='vmInstanceUuid'; Type='type'; DeviceId='deviceId'
        CapacityBytes='sizeBytes'; ActualSizeBytes='actualSizeBytes'; DatastoreId='primaryStorageUuid'
    }; GiB=@{CapacityGB='CapacityBytes'} }
    NetworkAdapter = @{ Command='nics'; Properties=[ordered]@{
        VMId='vmInstanceUuid'; L3NetworkId='l3NetworkUuid'; MacAddress='mac'; IPAddress='ip'
        Netmask='netmask'; Gateway='gateway'; IPVersion='ipVersion'; DeviceId='deviceId'; Type='type'; DriverType='driverType'
    } }
}

function Read-ZSVirtRows {
    param($Connection, [string] $Type, [string[]] $Conditions, [string[]] $Scope, [double] $TimeoutSeconds=30)
    $schema = $script:Inventory[$Type]
    $fields = (@('uuid') + @($schema.Properties.Values)) -join ','
    $milliseconds = [Math]::Max(1, [long] [Math]::Floor($TimeoutSeconds * 1000))
    $arguments = @('get',$schema.Command,'--all-pages','--sort','+uuid','--fields',$fields,'--request-timeout',"${milliseconds}ms")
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
    $object = [pscustomobject] $fields
    $Connection.Objects.Add($object.PSObject, @{Id=$fields.Id; Type=$Type})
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
        $rows = Read-ZSVirtRows $Connection $Type $selected $Scope
        foreach ($row in $rows) {
            if ($query.ContainsKey('Id') -and $row['uuid'] -ine $query.Id) {
                throw (New-ZSVirtError protocol 'zsvirt returned a different resource UUID.' $query.Id)
            }
            if ($query.ContainsKey('Name') -and $row['name'] -cne $query.Name) { continue }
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

function Get-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName = 'Name')]
    param(
        [Parameter(Position=0, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [Parameter(ParameterSetName='Name')] [switch] $Exact,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    $connection = Get-ZSVirtConnection $Server
    foreach ($row in (Select-ZSVirtRows $connection VM $Name $Id $Exact.IsPresent)) {
        Convert-ZSVirtInventory $row $connection VM
    }
}

function Get-ZSVirtCluster {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    $connection = Get-ZSVirtConnection $Server
    foreach ($row in (Select-ZSVirtRows $connection Cluster $Name $Id $false)) {
        Convert-ZSVirtInventory $row $connection Cluster
    }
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
                    $detail = Invoke-ZSVirtConnected $target.Connection @('describe','nic',$object.Id,'--request-timeout','25s') Object 30 $object.Id
                    if ($detail['kind'] -cne 'nic' -or $detail['resource']['uuid'] -ine $object.Id -or
                        $detail['resource']['vmInstanceUuid'] -ine $target.Id -or $detail['binding']['l3NetworkUuid'] -ine $object.L3NetworkId) {
                        throw (New-ZSVirtError protocol 'zsvirt returned a different network adapter binding.' $object.Id)
                    }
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
