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

$version = (Select-String -Path "$root\internal\app\app.go" -Pattern '^const Version = "(.*)"$').Matches[0].Groups[1].Value
& $iscc.FullName "/Qp" "/DVersion=$version" "$root\tools\installer\installer.iss"
if ($LASTEXITCODE -ne 0) { throw "The installer could not be built ($LASTEXITCODE)" }
$setup = "$root\out\HuntRecorder-Setup.exe"
$info = (Get-Item $setup).VersionInfo
if ("$($info.ProductName)".Trim() -ne "Hunt Recorder" -or -not "$($info.FileVersion)".Trim().StartsWith($version)) { throw "The installer says it is '$($info.ProductName)' '$($info.FileVersion)'" }

$dir = "$env:LOCALAPPDATA\Programs\Hunt Recorder"
$data = "$env:LOCALAPPDATA\HuntRecorder"
$menu = "$env:APPDATA\Microsoft\Windows\Start Menu\Programs\Hunt Recorder.lnk"
$runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
$before = (Get-Item $runKey -ErrorAction SilentlyContinue).Property -join ","

foreach ($lang in "en", "ja", "zh") {
  New-Item -ItemType Directory -Force $data | Out-Null
  Set-Content "$data\settings.json" "{}"
  $p = Start-Process $setup -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/LANG=$lang", "/LOG=$root\out\install-$lang.log" -Wait -PassThru
  if ($p.ExitCode -ne 0) { Get-Content "$root\out\install-$lang.log" -Tail 40; throw "Installing ($lang) ended with $($p.ExitCode)" }
  foreach ($f in "$dir\HuntRecorder.exe", "$dir\LICENSE.txt", "$dir\LICENSES.txt", "$dir\Read me.txt", "$dir\Guide.pdf", $menu) {
    if (-not (Test-Path $f)) { throw "Missing after installing ($lang): $f" }
  }
  $said = (& "$dir\HuntRecorder.exe" --version | Out-String).Trim()
  if ($said -ne $version) { throw "The installed app says '$said', not $version" }
  $after = (Get-Item $runKey -ErrorAction SilentlyContinue).Property -join ","
  if ($after -ne $before) { throw "Something was added to Windows startup: $after" }

  Copy-Item "$dir\HuntRecorder.exe" "$dir\HuntRecorder.old.exe"   # as after an update
  Set-ItemProperty $runKey "Hunt Recorder" "`"$dir\HuntRecorder.exe`" --background"   # as switched on in Settings
  Start-Process "$dir\unins000.exe" -ArgumentList "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART" -Wait
  # The uninstaller goes on in a copy of itself for a moment.
  for ($i = 0; $i -lt 30 -and (Test-Path $dir); $i++) { Start-Sleep -Seconds 1 }
  if (Test-Path $dir) { Get-ChildItem $dir; throw "Files were left after removing ($lang)" }
  if ((Get-Item $runKey).Property -contains "Hunt Recorder") { throw "The entry in Windows startup was left ($lang)" }
  if (Test-Path $menu) { throw "The Start menu entry was left ($lang)" }
  if (-not (Test-Path "$data\settings.json")) { throw "The settings were removed without asking ($lang)" }
  Write-Host "Installed, ran and removed: $lang"
}

# Opens the installer in each language and reads the text on its first page,
# to see that nothing is garbled.
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$expected = @{ en = "Select Additional Tasks"; ja = "追加タスク"; zh = "安裝 - Hunt Recorder|選擇附加工作|要執行哪些附加工作？|下一步|取消" }
foreach ($lang in "en", "ja", "zh") {
  Start-Process $setup -ArgumentList "/LANG=$lang"
  $text = ""
  for ($i = 0; $i -lt 20 -and $text -notlike "*Hunt Recorder*$($expected[$lang].Split('|')[0])*"; $i++) {
    Start-Sleep -Seconds 1
    $w = Get-Process HuntRecorder-Setup* -ErrorAction SilentlyContinue | Where-Object MainWindowHandle -ne 0 | Select-Object -First 1
    if (-not $w) { continue }
    $all = [System.Windows.Automation.AutomationElement]::FromHandle($w.MainWindowHandle).FindAll([System.Windows.Automation.TreeScope]::Subtree, [System.Windows.Automation.Condition]::TrueCondition)
    $text = ($all | ForEach-Object { $_.Current.Name } | Where-Object { $_ } | Select-Object -Unique) -join " | "
  }
  Get-Process HuntRecorder-Setup* -ErrorAction SilentlyContinue | Stop-Process -Force
  Write-Host "On screen ($lang): $text"
  foreach ($e in $expected[$lang].Split("|")) { if (-not $text.Contains($e)) { throw "The installer does not show '$e' ($lang)" } }
}
exit 0
