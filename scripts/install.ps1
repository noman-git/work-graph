# Install or update Work Graph on Windows: the work-graph helper and the Herdr mod.
#
#   irm https://raw.githubusercontent.com/noman-git/work-graph/main/scripts/install.ps1 | iex
#   scripts\install.ps1 --from-source     in a clone: build the helper with Go, copy the mod
#   -Setup / -NoSetup                     set up Claude Code (work-graph setup) without asking, or skip it
#
# It asks before it sets up Claude Code: the plan rules in ~\.claude\CLAUDE.md, the gate hook in
# ~\.claude\settings.json and the /plan command. `work-graph setup --undo` removes them.
# It never edits Herdr layouts.
# Environment:
#   WORK_GRAPH_VERSION       release to install, such as 0.1.0 (default: the latest)
#   WORK_GRAPH_REPO          GitHub repo (default: noman-git/work-graph)
#   WORK_GRAPH_RELEASES_URL  where releases are (default: https://github.com/<repo>/releases)
#   WORK_GRAPH_BIN           folder for the helper (default: ~\.local\bin)
#   HERDR_APP_HOME           Herdr's folder (default: ~\.config\herdr-app)
#   WORK_GRAPH_SETUP         yes or no: answer the Claude Code question without asking (for "irm | iex")

# Everything runs in its own scope, so "irm | iex" leaves the user's session as it was, and errors
# throw instead of calling exit, which would close that PowerShell window. @args passes the
# script's own arguments (--from-source, -Setup, -NoSetup) into that scope.
& {
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

function Say($text) { Write-Host "work-graph: $text" }
function Die($text) { throw "work-graph: $text" }
function Or($value, $fallback) { if ($value) { $value } else { $fallback } }

$repo = Or $env:WORK_GRAPH_REPO 'noman-git/work-graph'
$releases = Or $env:WORK_GRAPH_RELEASES_URL "https://github.com/$repo/releases"
$binDir = Or $env:WORK_GRAPH_BIN (Join-Path $HOME '.local\bin')
$appHome = Or $env:HERDR_APP_HOME (Join-Path $HOME '.config\herdr-app')
$modDir = Join-Path $appHome 'mods\work-graph'
$share = Join-Path $HOME '.local\share\work-graph'
$fromSource = $args -contains '--from-source'
$setup = Or $env:WORK_GRAPH_SETUP 'ask'
if ($args -contains '-Setup' -or $args -contains '--setup') { $setup = 'yes' }
if ($args -contains '-NoSetup' -or $args -contains '--no-setup') { $setup = 'no' }

$tmp = Join-Path ([IO.Path]::GetTempPath()) ("work-graph-" + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null

# Replace the helper. Windows does not let a running .exe be overwritten, but it can be renamed,
# so the old one moves aside first.
function Install-Helper($exe) {
  New-Item -ItemType Directory -Force -Path $binDir | Out-Null
  $dest = Join-Path $binDir 'work-graph.exe'
  $old = Join-Path $binDir 'work-graph.old.exe'
  Remove-Item -Force -ErrorAction SilentlyContinue $old
  if (Test-Path $dest) { Move-Item -Force $dest $old }
  Copy-Item $exe $dest
  Remove-Item -Force -ErrorAction SilentlyContinue $old
}

# Copy the mod into place; files the new version no longer has go away.
function Install-Mod($src) {
  New-Item -ItemType Directory -Force -Path $modDir | Out-Null
  $srcRoot = (Resolve-Path $src).Path
  $modRoot = (Resolve-Path $modDir).Path
  $new = Get-ChildItem -Recurse -File $srcRoot | ForEach-Object { $_.FullName.Substring($srcRoot.Length) }
  Get-ChildItem -Recurse -File $modRoot | Where-Object { $_.Name -notlike '*.d.ts' -and $_.Name -ne 'jsconfig.json' } | ForEach-Object {
    if ($new -notcontains $_.FullName.Substring($modRoot.Length)) { Remove-Item -Force $_.FullName }
  }
  foreach ($rel in $new) {
    $dest = Join-Path $modRoot $rel
    New-Item -ItemType Directory -Force -Path (Split-Path $dest) | Out-Null
    Copy-Item -Force (Join-Path $srcRoot $rel) $dest
  }
}

try {
  if ($fromSource) {
    $here = if ($PSScriptRoot) { Split-Path -Parent $PSScriptRoot } else { '' }
    if (-not $here -or -not (Test-Path (Join-Path $here 'helper')) -or -not (Test-Path (Join-Path $here 'mods\work-graph'))) { Die '--from-source runs in a clone of the work-graph repo' }
    if (-not (Get-Command go -ErrorAction SilentlyContinue)) { Die '--from-source needs Go 1.24 or later (https://go.dev/dl)' }
    $commit = (& git -C $here rev-parse --short HEAD 2>$null)
    $version = "dev-$(Or $commit 'local')"
    Push-Location (Join-Path $here 'helper')
    try { & go build -trimpath -ldflags "-X main.version=$version" -o (Join-Path $tmp 'work-graph.exe') . } finally { Pop-Location }
    if ($LASTEXITCODE -ne 0) { Die 'go build failed' }
    Install-Helper (Join-Path $tmp 'work-graph.exe')
    $mod = Join-Path $tmp 'mod'
    Copy-Item -Recurse (Join-Path $here 'mods\work-graph') $mod
    Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $mod 'jsconfig.json'), (Join-Path $mod '*.d.ts')
    Install-Mod $mod
    New-Item -ItemType Directory -Force -Path $share | Out-Null
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue (Join-Path $share 'claude')
    Copy-Item -Recurse (Join-Path $here 'claude') $share
  } else {
    $cpu = Or $env:PROCESSOR_ARCHITEW6432 $env:PROCESSOR_ARCHITECTURE
    switch ($cpu) {
      'AMD64' { $arch = 'amd64' }
      'ARM64' { $arch = 'arm64' }
      default { Die "no release is built for $cpu; build from source: git clone https://github.com/$repo, then work-graph\scripts\install.ps1 --from-source" }
    }
    if (-not (Get-Command tar -ErrorAction SilentlyContinue)) { Die 'tar is needed (it ships with Windows 10 1803 and later)' }

    $version = $env:WORK_GRAPH_VERSION
    if (-not $version) {
      try { $r = Invoke-WebRequest -UseBasicParsing -Uri "$releases/latest" } catch { Die "could not reach $releases" }
      $final = if ($r.BaseResponse.ResponseUri) { $r.BaseResponse.ResponseUri.AbsoluteUri } else { $r.BaseResponse.RequestMessage.RequestUri.AbsoluteUri }
      $version = $final.Split('/')[-1]
    }
    $version = $version -replace '^v', ''
    if ($version -notmatch '^[0-9]') { Die "no release found at $releases" }

    $base = "$releases/download/v$version"
    $helperFile = "work-graph_${version}_windows_${arch}.zip"
    $modFile = "work-graph-mod_${version}.tar.gz"
    Say "downloading $version for windows/$arch"
    foreach ($f in @('checksums.txt', $helperFile, $modFile)) {
      try { Invoke-WebRequest -UseBasicParsing -Uri "$base/$f" -OutFile (Join-Path $tmp $f) } catch { Die "could not download $base/$f" }
    }
    $sums = Get-Content (Join-Path $tmp 'checksums.txt')
    foreach ($f in @($helperFile, $modFile)) {
      $line = $sums | Where-Object { $_ -match "\s$([regex]::Escape($f))$" } | Select-Object -First 1
      if (-not $line) { Die "$f is not in checksums.txt" }
      $want = ($line -split '\s+')[0]
      $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $f)).Hash
      if ($got -ne $want) { Die "$f does not match its checksum; nothing was installed" }
    }

    $helperDir = Join-Path $tmp 'helper'
    $release = Join-Path $tmp 'release'
    New-Item -ItemType Directory -Path $release | Out-Null
    Expand-Archive -Path (Join-Path $tmp $helperFile) -DestinationPath $helperDir
    & tar -xzf (Join-Path $tmp $modFile) -C $release
    if ($LASTEXITCODE -ne 0) { Die "could not unpack $modFile" }
    Install-Helper (Join-Path $helperDir 'work-graph.exe')
    Install-Mod (Join-Path $release 'mods\work-graph')
    New-Item -ItemType Directory -Force -Path $share | Out-Null
    Remove-Item -Recurse -Force -ErrorAction SilentlyContinue (Join-Path $share 'claude')
    Copy-Item -Recurse (Join-Path $release 'claude') $share
  }

  $exe = Join-Path $binDir 'work-graph.exe'
  Say "helper $(& $exe version): $exe"
  Say "mod: $modDir"
  if (Get-Command herdr-app -ErrorAction SilentlyContinue) { & herdr-app check $modDir }
  else { Say 'herdr-app is not on PATH: run "herdr-app check" on the mod folder, or get Herdr from https://herdr.dev' }

  if ($setup -ne 'yes' -and $setup -ne 'no') {
    $setup = 'no'
    if ([Environment]::UserInteractive -and -not [Console]::IsInputRedirected) {
      Write-Host ""
      Write-Host "Set up Claude Code for Work Graph now? It adds the plan rules to ~\.claude\CLAUDE.md,"
      $answer = Read-Host "the gate hook to ~\.claude\settings.json and the /plan command. [Y/n]"
      if (-not $answer -or $answer -match '^[Yy]') { $setup = 'yes' }
    }
  }
  if ($setup -eq 'yes') {
    Write-Host ""
    & $exe setup --from (Join-Path $share 'claude') --bin $exe
    if ($LASTEXITCODE -ne 0) { Say "setup failed; run it again with: $exe setup" }
  } else {
    Say "Claude Code is not set up; to do it later: $exe setup"
  }

  Write-Host ""
  Write-Host "Next step: show the panel: the command palette, ""Work Graph"", or a block in a layout:"
  Write-Host '  { "id": "work-graph", "type": "block", "size": { "px": 420 }, "content": { "mod": "work-graph" } }'
} catch {
  Write-Host $_.Exception.Message -ForegroundColor Red
} finally {
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $tmp
}
} @args
