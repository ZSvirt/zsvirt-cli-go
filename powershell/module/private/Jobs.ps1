function Get-ZSVirtLongJob {
    [CmdletBinding()]
    param(
        [Parameter(Position=0)] [ValidateNotNullOrEmpty()] [string[]] $Name=@(),
        [Alias('JobId')] [ValidateNotNullOrEmpty()] [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id=@(),
        [object] $Server
    )
    $connection = Get-ZSVirtConnection $Server
    foreach ($row in (Select-ZSVirtRows $connection LongJob $Name $Id $false)) {
        Convert-ZSVirtInventory $row $connection LongJob
    }
}

function Resume-ZSVirtLongJob {
    [CmdletBinding(SupportsShouldProcess, ConfirmImpact='High', DefaultParameterSetName='Job')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='Job')] [ValidateNotNullOrEmpty()] [object[]] $Job,
        [Parameter(Mandatory, ParameterSetName='Id')] [Alias('JobId')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=120,
        [object] $Server
    )
    begin { $submitted = @{} }
    process {
        $mode = $PSCmdlet.ParameterSetName
        foreach ($target in $PSBoundParameters[$mode]) {
            $hasReceipt = $false
            try {
                if ($mode -eq 'Job') {
                    $connection = Get-ZSVirtObjectConnection $target LongJob $Server
                    $uuid = $target.Id
                } else {
                    $connection = Get-ZSVirtConnection $Server
                    $uuid = $target
                }
                $key = "$($connection.Id)/$uuid"
                if ($submitted.ContainsKey($key)) { continue }
                if (-not $PSCmdlet.ShouldProcess("Job $uuid on $($connection.Endpoint)", 'Resume suspended job')) { continue }
                $submitted[$key] = $true
                $clock = [Diagnostics.Stopwatch]::StartNew()
                $result = Invoke-ZSVirtConnected $connection @('job','resume',$uuid,'--uuid-only','--yes',
                    '--request-timeout',"${TimeoutSeconds}s") Object $TimeoutSeconds $uuid -MutationOperation resume
                $hasReceipt = $true
                $row = $result['job']
                $states = 'Waiting','Running','Succeeded','Failed','Canceling','Canceled'
                if ($result['operation'] -cne 'resume' -or $result['status'] -cne 'succeeded' -or
                    $result['uuid'] -ine $uuid -or $row -isnot [System.Collections.IDictionary] -or
                    $row['uuid'] -ine $uuid -or $row['state'] -cne $result['state'] -or $row['state'] -cnotin $states) {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm the requested job resume.' $uuid)
                }
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $rows = Read-ZSVirtRows $connection LongJob @("uuid=$uuid") -TimeoutSeconds $remaining
                if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $uuid -or $rows[0]['state'] -cnotin $states) {
                    throw (New-ZSVirtError conflict 'The resumed job and its state could not be read back.' $uuid)
                }
                Convert-ZSVirtInventory $rows[0] $connection LongJob
            } catch {
                if ($hasReceipt -or $_.Exception.Data['ZSVirt.OutcomeUnknown']) {
                    $_.Exception.Data['ZSVirt.OutcomeUnknown'] = $true
                    $_.ErrorDetails = [System.Management.Automation.ErrorDetails]::new($_.Exception.Message)
                    $_.ErrorDetails.RecommendedAction = 'Read back this job UUID on the same connection before retrying.'
                }
                $PSCmdlet.WriteError($_)
            }
        }
    }
}

function Read-ZSVirtLongJobWaitResult {
    param($Result, [string] $Id, [string] $Expected)
    if ($Result.ExitCode -eq 5 -and !$Result.TimedOut -and !$Result.Failure -and !$Result.Canceled -and
        -not [string]::IsNullOrWhiteSpace($Result.Stdout)) {
        try {
            $terminal = ConvertFrom-Json -InputObject $Result.Stdout -AsHashtable -NoEnumerate -Depth 64 -ErrorAction Stop
        } catch {
            throw (New-ZSVirtError protocol 'zsvirt returned an invalid terminal job observation.' $Id)
        }
        if ($terminal -isnot [System.Collections.IDictionary] -or $terminal['resourceType'] -isnot [string] -or
            $terminal['resourceType'] -cne 'long-job' -or $terminal['uuid'] -isnot [string] -or
            $terminal['uuid'] -ine $Id -or $terminal['state'] -isnot [string] -or
            $terminal['state'] -notin 'Succeeded','Failed','Canceled' -or $terminal['state'] -ieq $Expected) {
            throw (New-ZSVirtError protocol 'zsvirt returned an invalid terminal job observation.' $Id)
        }
        $state, $category = switch ($terminal['state']) {
            'Failed' { 'Failed','InvalidResult' }
            'Canceled' { 'Canceled','OperationStopped' }
            default { 'Succeeded','ResourceBusy' }
        }
        $exception = [System.InvalidOperationException]::new("The background job reached terminal state $state before $Expected.")
        $exception.Data['ZSVirt.JobState'] = $state
        throw [System.Management.Automation.ErrorRecord]::new($exception, 'ZSVirt.conflict', $category, $Id)
    }
    return ,(Read-ZSVirtResult $Result Object $Id)
}

function Wait-ZSVirtLongJob {
    [CmdletBinding(DefaultParameterSetName='Job')]
    param(
        [Parameter(Mandatory, Position=0, ValueFromPipeline, ParameterSetName='Job')] [ValidateNotNullOrEmpty()] [object[]] $Job,
        [Parameter(Mandatory, ParameterSetName='Id')] [Alias('JobId')] [ValidateNotNullOrEmpty()]
        [ValidateScript({ $_ -match $script:UUIDPattern })] [string[]] $Id,
        [ValidateSet('Succeeded','Failed','Canceled')] [string] $State='Succeeded',
        [ValidateRange(1,3600)] [int] $TimeoutSeconds=600,
        [ValidateRange(1,60)] [int] $PollSeconds=5,
        [object] $Server
    )
    process {
        $mode = $PSCmdlet.ParameterSetName
        foreach ($target in $PSBoundParameters[$mode]) {
            try {
                if ($mode -eq 'Job') {
                    $connection = Get-ZSVirtObjectConnection $target LongJob $Server
                    $uuid = $target.Id
                } else {
                    $connection = Get-ZSVirtConnection $Server
                    $uuid = $target
                }
                $clock = [System.Diagnostics.Stopwatch]::StartNew()
                $processResult = Invoke-ZSVirtConnectedProcess $connection @('wait','long-job',$uuid,'--uuid-only',
                    '--for',$State,'--timeout',"${TimeoutSeconds}s",'--interval',"${PollSeconds}s") $TimeoutSeconds
                $result = Read-ZSVirtLongJobWaitResult $processResult $uuid $State
                if ($result['resourceType'] -cne 'long-job' -or $result['uuid'] -ine $uuid -or $result['state'] -ine $State) {
                    throw (New-ZSVirtError protocol 'zsvirt did not confirm the expected terminal job state.' $uuid)
                }
                $remaining = Get-ZSVirtRemainingTime $clock $TimeoutSeconds $uuid
                $rows = Read-ZSVirtRows $connection LongJob @("uuid=$uuid") -TimeoutSeconds $remaining
                if ($rows.Count -ne 1 -or $rows[0]['uuid'] -ine $uuid -or $rows[0]['state'] -ine $State) {
                    throw (New-ZSVirtError conflict 'The requested job and state could not be read back.' $uuid)
                }
                Convert-ZSVirtInventory $rows[0] $connection LongJob
            } catch {
                $PSCmdlet.WriteError($_)
            }
        }
    }
}
