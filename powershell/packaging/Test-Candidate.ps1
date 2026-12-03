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
    $compatibility = Join-Path $temporary.FullName 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1'
    $expectedModuleVersion = ($Version -split '-',2)[0]
    if ((Test-ModuleManifest -Path $manifest).Version.ToString() -cne $expectedModuleVersion) {
        throw 'Module manifest version does not match the candidate.'
    }
    if ($Version -ceq $expectedModuleVersion) {
        $installer = Join-Path $temporary.FullName 'Install-Offline.ps1'
        $installRoot = Join-Path $temporary.FullName 'offline modules'
        $digest = (Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash
        $arguments = @{ Archive = $Archive; ModuleDirectory = $installRoot }
        $badDigest = '0' * 64
        try { $null = & $installer @arguments -ArchiveSha256 $badDigest; throw 'Invalid digest was accepted.' }
        catch { if ($_.Exception.Message -cnotlike '*archive SHA-256 does not match*') { throw } }
        if (Test-Path -LiteralPath $installRoot) { throw 'Checksum failure created an installation directory.' }
        $invalidArchive = Join-Path $temporary.FullName 'invalid.zip'
        [IO.File]::Copy((Resolve-Path -LiteralPath $Archive).ProviderPath, $invalidArchive)
        $zip = [IO.Compression.ZipFile]::Open($invalidArchive, [IO.Compression.ZipArchiveMode]::Update)
        try { $null = $zip.CreateEntry('module/../invalid.ps1') }
        finally { $zip.Dispose() }
        $invalidDigest = (Get-FileHash -LiteralPath $invalidArchive -Algorithm SHA256).Hash
        try {
            $null = & $installer -Archive $invalidArchive -ModuleDirectory $installRoot -ArchiveSha256 $invalidDigest
            throw 'Unexpected archive entry was accepted.'
        } catch { if ($_.Exception.Message -cnotlike '*unexpected or duplicate file*') { throw } }
        if (Test-Path -LiteralPath $installRoot) { throw 'Invalid archive layout created an installation directory.' }
        $installedManifest = & $installer @arguments -ArchiveSha256 $digest
        $root = Join-Path $installRoot "ZSVirt.PowerCLI/$Version"
        $manifest = Join-Path $root 'ZSVirt.PowerCLI.psd1'
        $compatibility = Join-Path $root 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1'
        if ($installedManifest -cne $manifest -or !(Test-Path -LiteralPath $manifest -PathType Leaf)) {
            throw 'Offline installation did not return its versioned manifest.'
        }
        $marker = Join-Path $root 'existing-version-marker'
        [IO.File]::WriteAllText($marker, 'preserve')
        try { $null = & $installer @arguments -ArchiveSha256 $digest; throw 'Existing module version was replaced.' }
        catch { if ($_.Exception.Message -cnotlike '*version is already installed*') { throw } }
        if ([IO.File]::ReadAllText($marker) -cne 'preserve' -or
            @(Get-ChildItem -LiteralPath $installRoot -Force -Filter '.zsvirt-offline-*').Count -ne 0) {
            throw 'Offline installation changed an existing version or left staging data.'
        }
        Write-Output 'Offline ZIP installation, checksum rejection and version preservation passed.'
    }
    $module = Import-Module -Name $manifest -PassThru
    Import-Module $compatibility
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
