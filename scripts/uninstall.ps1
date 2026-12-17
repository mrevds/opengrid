# Removes OpenGrid installed by install.ps1.
#   powershell -File uninstall.ps1          keep settings and version history
#   powershell -File uninstall.ps1 -Purge   also remove settings, autosaves and version history
param([switch]$Purge)
$ErrorActionPreference = 'Stop'

$Dir = Join-Path $env:LOCALAPPDATA 'Programs\OpenGrid'
if (Get-Process -Name opengrid -ErrorAction SilentlyContinue) {
    throw 'OpenGrid is running. Close the application and try again.'
}
Remove-Item -Force (Join-Path ([Environment]::GetFolderPath('Programs')) 'OpenGrid.lnk') -ErrorAction SilentlyContinue
Remove-Item -Recurse -Force 'HKCU:\Software\Classes\Applications\opengrid.exe' -ErrorAction SilentlyContinue
foreach ($ext in '.xlsx', '.xlsm', '.xls', '.ods', '.csv', '.tsv') {
    Remove-Item -Recurse -Force "HKCU:\Software\Classes\$ext\OpenWithList\opengrid.exe" -ErrorAction SilentlyContinue
}
Remove-Item -Recurse -Force 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\OpenGrid' -ErrorAction SilentlyContinue
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if ($userPath) {
    $kept = ($userPath -split ';' | Where-Object { $_ -and $_ -ne $Dir }) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $kept, 'User')
}
if ($Purge) {
    Remove-Item -Recurse -Force (Join-Path $env:APPDATA 'opengrid') -ErrorAction SilentlyContinue
    Remove-Item -Recurse -Force (Join-Path $env:LOCALAPPDATA 'opengrid') -ErrorAction SilentlyContinue
    Write-Host '==> Settings and version history removed'
} else {
    Write-Host '==> Settings and version history kept (to remove: uninstall.ps1 -Purge)'
}
# The script lives in $Dir: remove the folder after this process exits.
Start-Process -WindowStyle Hidden -FilePath cmd.exe -ArgumentList '/c', "timeout /t 2 >nul & rmdir /s /q `"$Dir`""
Write-Host '==> OpenGrid uninstalled. Your spreadsheets were not touched.'
