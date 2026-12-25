# Builds out\HuntRecorder-Setup.exe from out\HuntRecorder, then installs and
# removes it once without showing anything, to see that both work.
# Runs on GitHub's Windows machine, not on a player's PC.
$ErrorActionPreference = "Stop"
$root = Resolve-Path "$PSScriptRoot\..\.."

function Find-Compiler {
  Get-ChildItem "${env:ProgramFiles(x86)}\Inno Setup *\ISCC.exe", "$env:ProgramFiles\Inno Setup *\ISCC.exe" -ErrorAction SilentlyContinue | Select-Object -Last 1
}
$iscc = Find-Compiler
if (-not $iscc) {
  choco install innosetup --yes --no-progress
  $iscc = Find-Compiler
}
if (-not $iscc) { throw "Inno Setup is not on this machine" }
Write-Host "Inno Setup: $($iscc.FullName)"

& $iscc.FullName "/Qp" "$root\tools\installer\installer.iss"
if ($LASTEXITCODE -ne 0) { throw "The installer could not be built ($LASTEXITCODE)" }
$setup = "$root\out\HuntRecorder-Setup.exe"

$dir = "$env:LOCALAPPDATA\Programs\Hunt Recorder"
$data = "$env:LOCALAPPDATA\HuntRecorder"
$menu = "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Hunt Recorder.lnk"
$version = (Select-String -Path "$root\internal\app\app.go" -Pattern '^const Version = "(.*)"$').Matches[0].Groups[1].Value
$runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
$before = (Get-Item $runKey -ErrorAction SilentlyContinue).Property -join ","

foreach ($lang in "en", "ja", "zh") {
  New-Item -ItemType Directory -Force $data | Out-Null
  Set-Content "$data\settings.json" "{}"
  $p = Start-Process $setup -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/LANG=$lang", "/LOG=$root\out\install-$lang.log" -Wait -PassThru
  if ($p.ExitCode -ne 0) { Get-Content "$root\out\install-$lang.log" -Tail 40; throw "Installing ($lang) ended with $($p.ExitCode)" }
  foreach ($f in "$dir\HuntRecorder.exe", "$dir\LICENSES.txt", "$dir\Read me.txt", "$dir\Guide.pdf", $menu) {
    if (-not (Test-Path $f)) { throw "Missing after installing ($lang): $f" }
  }
  $said = (& "$dir\HuntRecorder.exe" --version | Out-String).Trim()
  if ($said -ne $version) { throw "The installed app says '$said', not $version" }
  $after = (Get-Item $runKey -ErrorAction SilentlyContinue).Property -join ","
  if ($after -ne $before) { throw "Something was added to Windows startup: $after" }

  Copy-Item "$dir\HuntRecorder.exe" "$dir\HuntRecorder.old.exe"   # as after an update
  Start-Process "$dir\unins000.exe" -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART" -Wait
  # The uninstaller goes on in a copy of itself for a moment.
  for ($i = 0; $i -lt 30 -and (Test-Path $dir); $i++) { Start-Sleep -Seconds 1 }
  if (Test-Path $dir) { Get-ChildItem $dir; throw "Files were left after removing ($lang)" }
  if (Test-Path $menu) { throw "The Start menu entry was left ($lang)" }
  if (-not (Test-Path "$data\settings.json")) { throw "The settings were removed without asking ($lang)" }
  Write-Host "Installed, ran and removed: $lang"
}

# Pictures of the first page, to check the text by eye. Never a reason to fail.
try {
  Add-Type -AssemblyName System.Windows.Forms, System.Drawing
  New-Item -ItemType Directory -Force "$root\out\pictures" | Out-Null
  foreach ($lang in "en", "ja", "zh") {
    Start-Process $setup -ArgumentList "/LANG=$lang"
    Start-Sleep -Seconds 4
    $b = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
    $pic = New-Object System.Drawing.Bitmap $b.Width, $b.Height
    [System.Drawing.Graphics]::FromImage($pic).CopyFromScreen(0, 0, 0, 0, $pic.Size)
    $pic.Save("$root\out\pictures\$lang.png")
    Get-Process HuntRecorder-Setup* -ErrorAction SilentlyContinue | Stop-Process -Force
    Start-Sleep -Seconds 1
  }
} catch { Write-Host "No pictures: $_" }
exit 0
