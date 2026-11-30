function Get-ZSVirtRemainingTime {
    param([System.Diagnostics.Stopwatch] $Clock, [int] $Seconds, [object] $Target)
    $remaining = $Seconds - $Clock.Elapsed.TotalSeconds
    if ($remaining -lt 0.001) {
        throw (New-ZSVirtError timeout 'The VM operation exceeded its deadline.' $Target)
    }
    return $remaining
}

function Resolve-ZSVirtStartTarget {
    param([object] $Selector, [string] $Mode, [object] $Server, [double] $TimeoutSeconds)
    if ($Mode -eq 'VM') {
        $connection = Get-ZSVirtObjectConnection $Selector VM $Server
        return @{ Connection=$connection; Id=$Selector.Id }
    }
    $connection = Get-ZSVirtConnection $Server
    $field = if ($Mode -eq 'Id') { 'uuid' } else { 'name' }
    $rows = Read-ZSVirtRows $connection VM @("$field=$Selector") -TimeoutSeconds $TimeoutSeconds
    $matches = @($rows | Where-Object {
        if ($Mode -eq 'Id') { $_[$field] -ieq $Selector } else { $_[$field] -ceq $Selector }
    })
    if ($matches.Count -gt 1) {
        throw (New-ZSVirtError conflict 'Multiple VMs share that name. Select an exact UUID.')
    }
    if ($matches.Count -eq 0) {
        throw (New-ZSVirtError not_found 'The selected VM was not found.')
    }
    return @{ Connection=$connection; Id=$matches[0]['uuid'] }
}

function Start-ZSVirtVM {
    [CmdletBinding(DefaultParameterSetName='VM', SupportsShouldProcess, ConfirmImpact='Medium')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='VM')]
        [ValidateNotNullOrEmpty()] [object[]] $VM,
        [Parameter(Mandatory, ParameterSetName='Name')] [ValidateNotNullOrEmpty()] [string[]] $Name,
        [Parameter(Mandatory, ParameterSetName='Id')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [object] $Server,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=300
    )
    process {
        $mode = $PSCmdlet.ParameterSetName
        foreach ($selector in $PSBoundParameters[$mode]) {
            $clock = [System.Diagnostics.Stopwatch]::StartNew()
            $operationMayHaveStarted = $false
            try {
                $target = Resolve-ZSVirtStartTarget $selector $mode $Server $TimeoutSeconds
                $uuid = $target.Id
                $connection = $target.Connection
                if (-not $PSCmdlet.ShouldProcess("VM $uuid on $($connection.Endpoint)", 'Start VM')) { continue }

                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $milliseconds = [long] [Math]::Floor($remaining * 1000)
                $operationMayHaveStarted = $true
                $started = Invoke-ZSVirtConnected $connection @(
                    'instance','start',$uuid,'--uuid-only','--yes','--request-timeout',"${milliseconds}ms"
                ) Object $remaining $uuid
                if ($started['operation'] -cne 'start' -or $started['items'] -isnot [array] -or
                    $started['items'].Count -ne 1 -or $started['items'][0]['uuid'] -ine $uuid -or
                    $started['items'][0]['status'] -cnotin 'succeeded','skipped') {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm the expected VM start operation.' $uuid)
                }

                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $milliseconds = [long] [Math]::Floor($remaining * 1000)
                $observed = Invoke-ZSVirtConnected $connection @(
                    'wait','instance',$uuid,'--uuid-only','--for','Running','--timeout',"${milliseconds}ms"
                ) Object $remaining $uuid
                if ($observed['resourceType'] -cne 'instance' -or $observed['uuid'] -ine $uuid -or $observed['state'] -ine 'Running') {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm Running for the expected VM.' $uuid)
                }

                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $rows = Read-ZSVirtRows $connection VM @("uuid=$uuid") -TimeoutSeconds $remaining
                if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $uuid -or $rows[0]['state'] -ine 'Running') {
                    throw (New-ZSVirtError conflict 'The queried VM did not retain its expected Running state.' $uuid)
                }
                Convert-ZSVirtInventory $rows[0] $connection VM
            } catch {
                if ($operationMayHaveStarted) {
                    $_.ErrorDetails = [System.Management.Automation.ErrorDetails]::new($_.Exception.Message)
                    $_.ErrorDetails.RecommendedAction = 'Read back this VM ID on the same connection before retrying.'
                }
                $PSCmdlet.WriteError($_)
            }
        }
    }
}
