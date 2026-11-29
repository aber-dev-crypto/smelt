# Official installer for smelt (https://smeltcli.xyz) on Windows (PowerShell 5.1 / 7+).
# Usage:
#   irm https://smeltcli.xyz/install.ps1 | iex
#
# Optional environment variables:
#   $env:SMELT_VERSION      Version to install (default: "latest", e.g. "v0.5.0")
#   $env:SMELT_BASE_URL     Releases base URL (default: "https://smeltcli.xyz/releases")
#   $env:SMELT_INSTALL_DIR  Destination directory (default: "$HOME\.smelt\bin")

$ErrorActionPreference = "Stop"

$BaseUrl    = if ($env:SMELT_BASE_URL)    { $env:SMELT_BASE_URL.TrimEnd("/") } else { "https://smeltcli.xyz/releases" }
$Version    = if ($env:SMELT_VERSION)     { $env:SMELT_VERSION }               else { "latest" }
$InstallDir = if ($env:SMELT_INSTALL_DIR) { $env:SMELT_INSTALL_DIR }           else { Join-Path $HOME ".smelt\bin" }
$BinName    = "smelt.exe"

function Write-Info([string]$Message) {
    Write-Host "[smelt-install] $Message"
}

function Get-Architecture {
    try {
        $arch = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
    } catch {
        $arch = $env:PROCESSOR_ARCHITECTURE.ToLowerInvariant()
    }
    switch ($arch) {
        "x64"   { return "amd64" }
        "amd64" { return "amd64" }
        "arm64" { return "arm64" }
        default { throw "Unsupported Windows architecture: $arch" }
    }
}

function Verify-Sha256([string]$ArchivePath, [string]$ArchiveName, [string]$ChecksumsPath) {
    $expected = $null
    foreach ($line in Get-Content -Path $ChecksumsPath) {
        $trimmed = $line.Trim()
        if (-not $trimmed) { continue }
        $parts = $trimmed -split "\s+"
        if ($parts.Length -ge 2) {
            $file = $parts[1].TrimStart("*")
            if ($file -eq $ArchiveName) {
                $expected = $parts[0].ToLowerInvariant()
                break
            }
        }
    }
    if (-not $expected) {
        throw "SHA-256 checksum not found for $ArchiveName in checksums.txt"
    }

    $actual = (Get-FileHash -Path $ArchivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actual -ne $expected) {
        throw "Invalid SHA-256 checksum for $ArchiveName (expected: $expected, got: $actual)"
    }
    Write-Info "sha256 verified ($ArchiveName)"
}

function Add-ToUserPath([string]$Dir) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $entries = @()
    if ($userPath) {
        $entries = $userPath -split ";" | Where-Object { $_ -ne "" }
    }
    if ($entries -notcontains $Dir) {
        $newPath = ($entries + $Dir) -join ";"
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        Write-Info "added $Dir to user PATH"
    }
    if (($env:Path -split ";") -notcontains $Dir) {
        $env:Path = "$Dir;$env:Path"
    }
}

$Arch = Get-Architecture
$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("smelt-install-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $TmpDir -Force | Out-Null

try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

    if ($Version -eq "latest") {
        Write-Info "checking latest version at $BaseUrl/latest.txt"
        $Version = (Invoke-RestMethod -Uri "$BaseUrl/latest.txt" -UseBasicParsing).ToString().Trim()
        if (-not $Version) {
            throw "latest.txt is empty"
        }
    }

    $ArchiveName   = "smelt_windows_${Arch}.zip"
    $ArchiveUrl    = "$BaseUrl/$Version/$ArchiveName"
    $ChecksumsUrl  = "$BaseUrl/$Version/checksums.txt"
    $ArchivePath   = Join-Path $TmpDir $ArchiveName
    $ChecksumsPath = Join-Path $TmpDir "checksums.txt"

    Write-Info "installing smelt $Version (windows/$Arch) into $InstallDir"
    Write-Info "downloading $ArchiveUrl"
    Invoke-WebRequest -Uri $ArchiveUrl -OutFile $ArchivePath -UseBasicParsing

    Write-Info "downloading checksums.txt"
    Invoke-WebRequest -Uri $ChecksumsUrl -OutFile $ChecksumsPath -UseBasicParsing
    Verify-Sha256 -ArchivePath $ArchivePath -ArchiveName $ArchiveName -ChecksumsPath $ChecksumsPath

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Expand-Archive -Path $ArchivePath -DestinationPath $TmpDir -Force

    $ExtractedBin = Join-Path $TmpDir $BinName
    if (-not (Test-Path $ExtractedBin)) {
        throw "Downloaded archive does not contain '$BinName'"
    }

    $TargetBin = Join-Path $InstallDir $BinName
    Move-Item -Path $ExtractedBin -Destination $TargetBin -Force
    Add-ToUserPath -Dir $InstallDir

    Write-Info "installed at $TargetBin"
    & $TargetBin version

    Write-Host ""
    Write-Host "Quick start (restart your terminal if PATH does not refresh automatically):"
    Write-Host "  smelt analyze .\contracts                  Audit Solidity -> Gno migrability"
    Write-Host "  smelt convert --idiomatic .\Token.sol      Transpile to idiomatic Gno (GRC-20 / Render)"
    Write-Host "  smelt verify .\out                         Verify with gno test"
    Write-Host "  https://smeltcli.xyz"
    Write-Host ""
} finally {
    if (Test-Path $TmpDir) {
        Remove-Item -Path $TmpDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}
