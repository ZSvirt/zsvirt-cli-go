param(
    [Parameter(Mandatory)] [string] $Endpoint,
    [Parameter(Mandatory)] [string] $JobId,
    [ValidateSet('Resume','Wait','Terminal','Unknown')] [string] $Stage = 'Resume',
    [ValidateSet('Succeeded','Failed','Canceled')] [string] $TerminalState = 'Succeeded'
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'module/ZSVirt.PowerCLI.psd1')

$secret = ConvertTo-SecureString 'synthetic-credential' -AsPlainText -Force
$server = Connect-ZSVirtServer -Server $Endpoint -AccessKeyId 'synthetic-access' -AccessKeySecret $secret
try {
    switch ($Stage) {
        'Resume' {
            $job = Get-ZSVirtLongJob -JobId $JobId -Server $server
            $job | Resume-ZSVirtLongJob -WhatIf
            $resumed = @(Resume-ZSVirtLongJob -JobId @($JobId,$JobId) -Server $server -Confirm:$false)
            if ($resumed.Count -ne 1 -or $resumed[0].Id -cne $JobId -or $resumed[0].State -cne 'Running' -or
                $resumed[0].ConnectionId -cne $server.Id) { throw 'Resume did not return one Running job on the selected connection.' }
        }
        'Wait' {
            $completed = Wait-ZSVirtLongJob -JobId $JobId -Server $server -State Succeeded -TimeoutSeconds 5 -PollSeconds 1
            if ($completed.Id -cne $JobId -or $completed.State -cne 'Succeeded' -or $completed.ConnectionId -cne $server.Id) {
                throw 'Wait in a fresh process did not return the same job on the new connection.'
            }
        }
        'Terminal' {
            $expected = if ($TerminalState -ceq 'Succeeded') { 'Failed' } else { 'Succeeded' }
            $category = switch -CaseSensitive ($TerminalState) {
                'Failed' { 'InvalidResult' }
                'Canceled' { 'OperationStopped' }
                default { 'ResourceBusy' }
            }
            try {
                Wait-ZSVirtLongJob -Id $JobId -Server $server -State $expected -TimeoutSeconds 5 -PollSeconds 1
                throw 'An unexpected terminal job state returned success.'
            } catch {
                if ($_.FullyQualifiedErrorId -notlike 'ZSVirt.conflict*' -or $_.TargetObject -cne $JobId -or
                    $_.CategoryInfo.Category -ne $category -or $_.Exception.Data['ZSVirt.JobState'] -cne $TerminalState -or
                    $_.Exception.Message -like '*synthetic private*') { throw }
            }
            $job = Get-ZSVirtLongJob -Id $JobId -Server $server
            $observed = $job | Wait-ZSVirtLongJob -State $TerminalState -TimeoutSeconds 5 -PollSeconds 1
            if ($observed.State -cne $TerminalState -or $observed.Id -cne $JobId -or $observed.ConnectionId -cne $server.Id) {
                throw 'An explicitly requested terminal state did not return its job.'
            }
        }
        'Unknown' {
            $errors = @()
            $result = @(Resume-ZSVirtLongJob -Id @($JobId,$JobId) -Server $server -Confirm:$false -ErrorAction SilentlyContinue -ErrorVariable errors)
            $reported = @($errors | Where-Object FullyQualifiedErrorId -like '*,Resume-ZSVirtLongJob')
            if ($result.Count -ne 0 -or $reported.Count -ne 1 -or
                !$reported[0].Exception.Data['ZSVirt.OutcomeUnknown'] -or $reported[0].TargetObject -cne $JobId -or
                $reported[0].ErrorDetails.RecommendedAction -notlike '*Read back*') { throw 'An unconfirmed resume lost its recovery information.' }
        }
    }
} finally {
    Disconnect-ZSVirtServer -Server $server
}
