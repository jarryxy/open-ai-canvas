param([Parameter(Mandatory=$true)][string]$Server,
      [string]$BinDir = "$env:USERPROFILE\.local\bin",
      [string]$SkillsDir = "$env:USERPROFILE\.agents\skills")
$ErrorActionPreference = 'Stop'
$Version = '__YINGCE_VERSION__'
$Origin = [Uri]$Server
if (!$Origin.IsAbsoluteUri -or ($Origin.Scheme -ne 'https' -and !($Origin.Scheme -eq 'http' -and $Origin.IsLoopback)) -or $Origin.AbsolutePath -ne '/' -or $Origin.Query -or $Origin.Fragment -or $Origin.UserInfo) { throw 'Server must be an HTTPS origin (HTTP only on loopback)' }
$Server = $Server.TrimEnd('/')
$Arch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
if ($Arch -ne 'AMD64') { throw 'This release supports Windows x64 only' }
$Name = "yingce-$Version-windows-amd64"
$Temp = Join-Path ([IO.Path]::GetTempPath()) ([Guid]::NewGuid().ToString())
$Changes = @()
New-Item -ItemType Directory -Path $Temp | Out-Null
try {
    $Base = "$Server/cli/releases/$Version"
    Invoke-WebRequest -UseBasicParsing "$Base/SHA256SUMS" -OutFile "$Temp\SHA256SUMS"
    Invoke-WebRequest -UseBasicParsing "$Base/$Name.zip" -OutFile "$Temp\package.zip"
    $Line = @(Get-Content "$Temp\SHA256SUMS" | Where-Object { $_ -match ('^[a-f0-9]{64}  ' + [regex]::Escape("$Name.zip") + '$') })
    # Use framework APIs so PowerShell 5.1 launched from PowerShell 7 does not
    # depend on the parent's incompatible module search path.
    $Hasher = [Security.Cryptography.SHA256]::Create()
    $Stream = [IO.File]::OpenRead("$Temp\package.zip")
    try { $Digest = [BitConverter]::ToString($Hasher.ComputeHash($Stream)).Replace('-', '').ToLowerInvariant() }
    finally { $Stream.Dispose(); $Hasher.Dispose() }
    if ($Line.Count -ne 1 -or $Digest -ne $Line[0].Substring(0,64)) { throw 'Package checksum mismatch' }
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::ExtractToDirectory("$Temp\package.zip", "$Temp\package")
    $Package = "$Temp\package\$Name"
    foreach ($Skill in @('yingce-canvas','yingce-drama')) {
        if (!(Test-Path "$Package\skills\$Skill\SKILL.md")) { throw "Missing Skill: $Skill" }
        if ((Test-Path "$SkillsDir\$Skill") -and (!(Test-Path "$SkillsDir\$Skill\.yingce-managed.json") -or ((Get-Item "$SkillsDir\$Skill").Attributes -band [IO.FileAttributes]::ReparsePoint))) { throw "Refusing to overwrite unmanaged Skill: $Skill" }
        Set-Content "$Package\skills\$Skill\.yingce-managed.json" ('{"version":"' + $Version + '"}')
    }
    New-Item -ItemType Directory -Force $BinDir,$SkillsDir | Out-Null
    $Targets = @(@{ Source="$Package\yingce.exe"; Target="$BinDir\yingce.exe" }, @{ Source="$Package\skills\yingce-canvas"; Target="$SkillsDir\yingce-canvas" }, @{ Source="$Package\skills\yingce-drama"; Target="$SkillsDir\yingce-drama" })
    foreach ($Item in $Targets) {
        $Backup = $Item.Target + '.' + [Guid]::NewGuid().ToString() + '.backup'
        $HadPrevious = Test-Path $Item.Target
        if ($HadPrevious) { Move-Item $Item.Target $Backup }
        $Changes += @{ Target=$Item.Target; Backup=$Backup; HadPrevious=$HadPrevious }
        Copy-Item -Recurse $Item.Source $Item.Target
    }
    & "$BinDir\yingce.exe" version --json
    if ($LASTEXITCODE -ne 0) { throw 'CLI verification failed' }
} catch {
    [array]::Reverse($Changes)
    foreach ($Item in $Changes) {
        Remove-Item -Recurse -Force $Item.Target -ErrorAction SilentlyContinue
        if ($Item.HadPrevious) { Move-Item $Item.Backup $Item.Target }
    }
    throw
} finally {
    Remove-Item -Recurse -Force $Temp
}
foreach ($Item in $Changes) { if ($Item.HadPrevious) { Remove-Item -Recurse -Force $Item.Backup } }
$env:PATH = "$BinDir;$env:PATH"
Write-Output "Installed CLI: $BinDir\yingce.exe"
Write-Output "Skills: $SkillsDir"
Write-Output "Add $BinDir to your user PATH for future terminals."
$LocalFlag = if ($Origin.Scheme -eq 'http') { ' --allow-local-http' } else { '' }
Write-Output "Next: yingce auth login --server $Server$LocalFlag"
