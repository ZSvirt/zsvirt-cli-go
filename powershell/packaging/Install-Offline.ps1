#Requires -Version 7.4
[CmdletBinding()]
param(
    [Parameter(Mandatory)] [string] $Archive,
    [Parameter(Mandatory)] [ValidatePattern('\A[a-fA-F0-9]{64}\z')] [string] $ArchiveSha256,
    [string] $ModuleDirectory
)

$ErrorActionPreference = 'Stop'
$moduleName = 'ZSVirt.PowerCLI'
if (!$ModuleDirectory) {
    if (!$IsWindows -or [Runtime.InteropServices.RuntimeInformation]::ProcessArchitecture -ne 'X64') {
        throw 'The default module directory requires Windows x64 PowerShell. Supply -ModuleDirectory to stage the package elsewhere.'
    }
    $documents = [Environment]::GetFolderPath('MyDocuments')
    if (!$documents) { throw 'Specify -ModuleDirectory when the Documents directory is unavailable.' }
    $ModuleDirectory = Join-Path $documents 'PowerShell/Modules'
}

$source = [IO.File]::OpenRead((Resolve-Path -LiteralPath $Archive).ProviderPath)
try {
    if ([Convert]::ToHexString([Security.Cryptography.SHA256]::HashData($source)) -ine $ArchiveSha256) {
        throw 'PowerShell ZIP archive SHA-256 does not match.'
    }
    $source.Position = 0
    $zip = [IO.Compression.ZipArchive]::new($source, [IO.Compression.ZipArchiveMode]::Read, $true)
    try {
        $required = @(
            "module/$moduleName.psd1", "module/$moduleName.psm1", 'module/cli-build.json', 'module/bin/zsvirt.exe',
            'module/private/Connection.ps1', 'module/private/Inventory.ps1', 'module/private/Catalog.ps1',
            'module/private/Lifecycle.ps1', 'module/private/Process.ps1', 'module/private/Storage.ps1', 'module/private/Jobs.ps1',
            "compatibility/$moduleName.Compatibility.psd1", "compatibility/$moduleName.Compatibility.psm1",
            'LICENSE', 'README.md', 'README.zh-CN.md'
        )
        $entries = [Collections.Generic.Dictionary[string,IO.Compression.ZipArchiveEntry]]::new([StringComparer]::Ordinal)
        foreach ($entry in $zip.Entries) {
            if ($entry.FullName -cnotin ($required + 'Install-Offline.ps1') -or !$entries.TryAdd($entry.FullName, $entry)) {
                throw 'PowerShell ZIP archive contains an unexpected or duplicate file.'
            }
        }
        foreach ($name in $required) {
            if (!$entries.ContainsKey($name)) { throw "PowerShell ZIP archive is missing $name." }
        }

        $reader = [IO.StreamReader]::new($entries['module/cli-build.json'].Open())
        try { $identity = ConvertFrom-Json -InputObject $reader.ReadToEnd() -AsHashtable -NoEnumerate }
        finally { $reader.Dispose() }
        $moduleVersion = $null
        if ($identity -isnot [Collections.IDictionary] -or $identity.version -isnot [string] -or
            $identity.version -cnotmatch '\A(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\z' -or
            ![version]::TryParse($identity.version, [ref]$moduleVersion) -or
            $identity.commit -isnot [string] -or $identity.commit -cnotmatch '\A[a-f0-9]{40}\z' -or
            $identity.sha256 -isnot [string] -or $identity.sha256 -notmatch '\A[a-fA-F0-9]{64}\z') {
            throw 'Offline installation requires a stable version and valid bundled CLI identity.'
        }

        $root = [IO.Path]::GetFullPath($ModuleDirectory, (Get-Location).ProviderPath)
        $null = [IO.Directory]::CreateDirectory($root)
        $stage = Join-Path $root ('.zsvirt-offline-' + [guid]::NewGuid().ToString('N'))
        $null = [IO.Directory]::CreateDirectory($stage)
        try {
            foreach ($name in $required) {
                $file = Join-Path $stage ($name -creplace '^module/', '')
                $null = [IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($file))
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entries[$name], $file)
            }
            foreach ($manifest in @("$moduleName.psd1", "compatibility/$moduleName.Compatibility.psd1")) {
                $data = Import-PowerShellDataFile -LiteralPath (Join-Path $stage $manifest)
                if ($data.ModuleVersion -cne $identity.version -or $data.RootModule -cne ([IO.Path]::GetFileNameWithoutExtension($manifest) + '.psm1')) {
                    throw 'The module manifests do not match the bundled CLI version and layout.'
                }
            }
            if ((Get-FileHash -LiteralPath (Join-Path $stage 'bin/zsvirt.exe') -Algorithm SHA256).Hash -ine $identity.sha256) {
                throw 'The bundled CLI SHA-256 does not match its build identity.'
            }

            $parent = [IO.Directory]::CreateDirectory((Join-Path $root $moduleName))
            if ($parent.Attributes.HasFlag([IO.FileAttributes]::ReparsePoint)) {
                throw 'The module destination is a link. Choose a different module directory.'
            }
            $target = Join-Path $parent.FullName $identity.version
            if (Test-Path -LiteralPath $target) { throw 'The module version is already installed.' }
            [IO.Directory]::Move($stage, $target)
            Join-Path $target "$moduleName.psd1"
        } finally {
            if ([IO.Directory]::Exists($stage)) { [IO.Directory]::Delete($stage, $true) }
        }
    } finally { $zip.Dispose() }
} finally { $source.Dispose() }
