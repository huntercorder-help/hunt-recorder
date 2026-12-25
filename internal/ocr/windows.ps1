$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Runtime.WindowsRuntime
[void][Windows.Storage.StorageFile, Windows.Storage, ContentType = WindowsRuntime]
[void][Windows.Storage.Streams.IRandomAccessStream, Windows.Storage.Streams, ContentType = WindowsRuntime]
[void][Windows.Graphics.Imaging.BitmapDecoder, Windows.Foundation, ContentType = WindowsRuntime]
[void][Windows.Graphics.Imaging.SoftwareBitmap, Windows.Foundation, ContentType = WindowsRuntime]
[void][Windows.Media.Ocr.OcrEngine, Windows.Foundation, ContentType = WindowsRuntime]
[void][Windows.Globalization.Language, Windows.Foundation, ContentType = WindowsRuntime]

function Send($tag, $text) {
  [Console]::Out.WriteLine($tag + ' ' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([string]$text)))
}

# Windows' newer interfaces answer later; this waits for the answer.
$asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
  $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and
  $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
} | Select-Object -First 1
function Wait-For($operation, [Type]$type) {
  $task = $asTask.MakeGenericMethod($type).Invoke($null, @($operation))
  [void]$task.Wait(20000)
  $task.Result
}

$want = $env:WR_LANG
$available = @([Windows.Media.Ocr.OcrEngine]::AvailableRecognizerLanguages)
$pick = $null
foreach ($l in $available) {
  $tag = $l.LanguageTag
  $isMatch = $tag -like "$want*"
  if ($want -eq 'zh-Hant') { $isMatch = $tag -match '^zh-(Hant|TW|HK|MO)' }
  if ($want -eq 'zh-Hans') { $isMatch = $tag -match '^zh-(Hans|CN|SG)' }
  if ($isMatch) { $pick = $l; break }
}
$info = @{ found = [bool]$pick; languages = @($available | ForEach-Object { $_.LanguageTag }) }
Send 'WR-INFO' (ConvertTo-Json $info -Compress)
if (-not $pick) { return }

$files = @($env:WR_FILES -split '\|' | Where-Object { $_ })
if ($files.Count -eq 0) { return }
$engine = [Windows.Media.Ocr.OcrEngine]::TryCreateFromLanguage($pick)
$i = 0
foreach ($path in $files) {
  $text = ''
  try {
    $file = Wait-For ([Windows.Storage.StorageFile]::GetFileFromPathAsync($path)) ([Windows.Storage.StorageFile])
    $stream = Wait-For ($file.OpenAsync([Windows.Storage.FileAccessMode]::Read)) ([Windows.Storage.Streams.IRandomAccessStream])
    $decoder = Wait-For ([Windows.Graphics.Imaging.BitmapDecoder]::CreateAsync($stream)) ([Windows.Graphics.Imaging.BitmapDecoder])
    $bitmap = Wait-For ($decoder.GetSoftwareBitmapAsync()) ([Windows.Graphics.Imaging.SoftwareBitmap])
    $result = Wait-For ($engine.RecognizeAsync($bitmap)) ([Windows.Media.Ocr.OcrResult])
    $text = $result.Text
    $stream.Dispose()
  } catch { [Console]::Error.WriteLine($_.Exception.Message) }
  Send "WR-TEXT $i" $text
  $i++
}
