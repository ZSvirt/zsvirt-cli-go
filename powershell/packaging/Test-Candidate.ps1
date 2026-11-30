param(
    [Parameter(Mandatory)] [string] $Archive,
    [Parameter(Mandatory)] [string] $Version,
    [Parameter(Mandatory)] [string] $Commit,
    [switch] $RequireWindowsX64
)

$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSVersion -lt [version]'7.4') {
    throw 'This package check requires PowerShell 7.4 or newer.'
}
if ($RequireWindowsX64 -and (-not $IsWindows -or [System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -ne 'X64')) {
    throw 'This package check requires native Windows x64 PowerShell.'
}
$temporary = [System.IO.Directory]::CreateTempSubdirectory('zsvirt-candidate-')
try {
    Expand-Archive -LiteralPath $Archive -DestinationPath $temporary.FullName
    $root = Join-Path $temporary.FullName 'module'
    $manifest = Join-Path $root 'ZSVirt.PowerCLI.psd1'
    $expectedModuleVersion = ($Version -split '-',2)[0]
    if ((Test-ModuleManifest -Path $manifest).Version.ToString() -cne $expectedModuleVersion) {
        throw 'Module manifest version does not match the candidate.'
    }
    $module = Import-Module -Name $manifest -PassThru
    Import-Module (Join-Path $temporary.FullName 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1')
    $build = & $module { Resolve-ZSVirtBuild }
    if ($build.Version -cne $Version -or $build.Commit -cne $Commit) {
        throw 'Bundled CLI identity does not match the candidate.'
    }
    & $build.Path --help | Out-Null
    if ($LASTEXITCODE -ne 0) { throw 'Bundled CLI help failed.' }

    $identityPath = Join-Path $root 'cli-build.json'
    $original = Get-Content -LiteralPath $identityPath -Raw
    foreach ($test in @(
        @{ Field='sha256'; Value=('0' * 64); Error='*SHA-256 does not match*' },
        @{ Field='version'; Value='0.0.0-tampered'; Error='*version or commit does not match*' }
    )) {
        $tampered = ConvertFrom-Json -InputObject $original -AsHashtable
        $tampered[$test.Field] = $test.Value
        $tampered | ConvertTo-Json | Set-Content -LiteralPath $identityPath -Encoding utf8
        $rejected = $false
        try { $null = & $module { Resolve-ZSVirtBuild } }
        catch {
            if ($_.Exception.Message -notlike $test.Error) { throw }
            $rejected = $true
        }
        if (-not $rejected) { throw 'Altered packaged CLI identity was accepted.' }
    }
    Write-Output 'Package import, offline help and build identity checks passed.'
} finally {
    Remove-Module ZSVirt.PowerCLI.Compatibility,ZSVirt.PowerCLI -ErrorAction SilentlyContinue
    $temporary.Delete($true)
}
