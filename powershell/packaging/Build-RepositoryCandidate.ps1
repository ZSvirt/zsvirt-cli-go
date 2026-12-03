param(
    [Parameter(Mandatory)] [string] $Archive,
    [Parameter(Mandatory)] [ValidatePattern('^[a-fA-F0-9]{64}$')] [string] $ArchiveSha256,
    [Parameter(Mandatory)] [ValidatePattern('^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$')] [string] $Version,
    [Parameter(Mandatory)] [ValidatePattern('^[a-f0-9]{40}$')] [string] $Commit,
    [Parameter(Mandatory)] [string] $OutputDirectory
)

$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSVersion -lt [version]'7.4') {
    throw 'PowerShell 7.4 or later is required.'
}
if ((Get-FileHash -LiteralPath $Archive -Algorithm SHA256).Hash -ine $ArchiveSha256) {
    throw 'Windows candidate archive SHA-256 does not match.'
}

$name = 'ZSVirt.PowerCLI'
$destination = [System.IO.Path]::GetFullPath($OutputDirectory)
$package = Join-Path $destination "$name.$Version.nupkg"
if (Test-Path -LiteralPath $package) {
    throw 'The repository candidate already exists.'
}
$temporary = [System.IO.Directory]::CreateTempSubdirectory('zsvirt-repository-')
$repository = 'ZSVirtCandidate-' + [guid]::NewGuid().ToString('N')
$registered = $false
$module = $null
$compatibility = $null
try {
    $extracted = Join-Path $temporary.FullName 'archive'
    Expand-Archive -LiteralPath $Archive -DestinationPath $extracted
    $moduleRoot = Join-Path $temporary.FullName $name
    Move-Item -LiteralPath (Join-Path $extracted 'module') -Destination $moduleRoot
    foreach ($entry in @('compatibility', 'LICENSE', 'README.md', 'README.zh-CN.md')) {
        Move-Item -LiteralPath (Join-Path $extracted $entry) -Destination $moduleRoot
    }
    $manifest = Join-Path $moduleRoot "$name.psd1"
    $metadata = Test-ModuleManifest -Path $manifest
    if ($metadata.Name -cne $name -or $metadata.Version.ToString() -cne $Version) {
        throw 'Windows candidate module name or version does not match.'
    }
    $identity = Get-Content -LiteralPath (Join-Path $moduleRoot 'cli-build.json') -Raw | ConvertFrom-Json
    $binaryHash = (Get-FileHash -LiteralPath (Join-Path $moduleRoot 'bin/zsvirt.exe') -Algorithm SHA256).Hash
    if ($identity.version -cne $Version -or $identity.commit -cne $Commit -or $identity.sha256 -ine $binaryHash) {
        throw 'Windows candidate CLI identity does not match.'
    }

    $feed = [System.IO.Directory]::CreateDirectory((Join-Path $temporary.FullName 'feed')).FullName
    $saved = [System.IO.Directory]::CreateDirectory((Join-Path $temporary.FullName 'saved')).FullName
    Register-PSResourceRepository -Name $repository -Uri ([uri]::new($feed).AbsoluteUri)
    $registered = $true
    Publish-PSResource -Path $moduleRoot -Repository $repository
    Save-PSResource -Name $name -Version $Version -Repository $repository -Path $saved -TrustRepository

    $installed = Join-Path $saved "$name/$Version"
    $module = Import-Module -Name (Join-Path $installed "$name.psd1") -PassThru
    if ($module.Version.ToString() -cne $Version -or 'Connect-ZSVirtServer' -cnotin $module.ExportedFunctions.Keys) {
        throw 'The repository candidate did not load the expected native module.'
    }
    if ($IsWindows -and [System.Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -eq 'X64') {
        $build = & $module { Resolve-ZSVirtBuild }
        if ($build.Version -cne $Version -or $build.Commit -cne $Commit) {
            throw 'The repository candidate did not load the expected CLI build.'
        }
    }
    $compatibility = Import-Module -Name (Join-Path $installed 'compatibility/ZSVirt.PowerCLI.Compatibility.psd1') -PassThru
    if ($compatibility.Version.ToString() -cne $Version -or 'Start-VM' -cnotin $compatibility.ExportedFunctions.Keys) {
        throw 'The repository candidate did not load the expected compatibility module.'
    }
    $installedHash = (Get-FileHash -LiteralPath (Join-Path $installed 'bin/zsvirt.exe') -Algorithm SHA256).Hash
    if ($installedHash -cne $binaryHash) {
        throw 'The saved module did not preserve the packaged CLI.'
    }
    $packages = @(Get-ChildItem -LiteralPath $feed -Filter '*.nupkg' -File)
    if ($packages.Count -ne 1) {
        throw 'Expected one PowerShell repository package.'
    }

    $null = [System.IO.Directory]::CreateDirectory($destination)
    [System.IO.File]::Copy($packages[0].FullName, $package, $false)
    Write-Output $package
} finally {
    try {
        if ($compatibility) { Remove-Module -ModuleInfo $compatibility -ErrorAction SilentlyContinue }
        if ($module) { Remove-Module -ModuleInfo $module -ErrorAction SilentlyContinue }
        if ($registered) { Unregister-PSResourceRepository -Name $repository }
    } finally {
        $temporary.Delete($true)
    }
}
