# OpenGrid installer for Windows 10/11. Installs a ready-made build; Go and Node.js are not needed.
#   irm https://raw.githubusercontent.com/mrevds/opengrid/main/scripts/install.ps1 | iex
# A specific version:  $env:OPENGRID_VERSION = "1.2.3"; irm ... | iex
# Run it again to update; settings and files are kept.
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$Repo = 'mrevds/opengrid'
$Dir = Join-Path $env:LOCALAPPDATA 'Programs\OpenGrid'

$Version = $env:OPENGRID_VERSION
if (-not $Version) {
    $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers @{ 'User-Agent' = 'OpenGrid-Installer' }
    $Version = $rel.tag_name
}
$Version = $Version.TrimStart('v')
$Name = "opengrid_${Version}_windows_amd64.zip"
$Base = "https://github.com/$Repo/releases/download/v$Version"

$Tmp = Join-Path ([IO.Path]::GetTempPath()) ("opengrid-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $Tmp | Out-Null
try {
    Write-Host "==> Скачиваю OpenGrid $Version"
    Invoke-WebRequest -Uri "$Base/$Name" -OutFile (Join-Path $Tmp $Name) -UseBasicParsing
    try {
        Invoke-WebRequest -Uri "$Base/SHA256SUMS" -OutFile (Join-Path $Tmp 'SHA256SUMS') -UseBasicParsing
        $want = (Get-Content (Join-Path $Tmp 'SHA256SUMS') | Where-Object { $_ -match " $([regex]::Escape($Name))$" } | Select-Object -First 1).Split(' ')[0]
        $got = (Get-FileHash (Join-Path $Tmp $Name) -Algorithm SHA256).Hash.ToLower()
        if ($want -ne $got) { throw "Контрольная сумма не совпала — файл повреждён или подменён" }
        Write-Host '==> Контрольная сумма совпала'
    } catch [System.Net.WebException] {
        Write-Warning 'SHA256SUMS не найден — контрольная сумма не проверена'
    }

    if (Get-Process -Name opengrid -ErrorAction SilentlyContinue) {
        throw 'OpenGrid запущен. Закройте программу и повторите.'
    }
    Expand-Archive -Path (Join-Path $Tmp $Name) -DestinationPath $Tmp -Force
    if (Test-Path $Dir) { Remove-Item -Recurse -Force $Dir }
    New-Item -ItemType Directory -Path $Dir | Out-Null
    Copy-Item -Recurse -Force (Join-Path $Tmp 'OpenGrid\*') $Dir
    $Exe = Join-Path $Dir 'opengrid.exe'

    # Start menu shortcut.
    $Lnk = Join-Path ([Environment]::GetFolderPath('Programs')) 'OpenGrid.lnk'
    $sh = New-Object -ComObject WScript.Shell
    $s = $sh.CreateShortcut($Lnk)
    $s.TargetPath = $Exe
    $s.WorkingDirectory = $Dir
    $s.Save()

    # "opengrid" in a terminal.
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (($userPath -split ';') -notcontains $Dir) {
        [Environment]::SetEnvironmentVariable('Path', ($userPath.TrimEnd(';') + ";$Dir"), 'User')
    }

    # "Open with" for spreadsheet files (no default association is changed).
    $app = 'HKCU:\Software\Classes\Applications\opengrid.exe'
    New-Item -Path "$app\shell\open\command" -Force | Out-Null
    Set-ItemProperty -Path "$app\shell\open\command" -Name '(default)' -Value "`"$Exe`" `"%1`""
    New-Item -Path "$app\SupportedTypes" -Force | Out-Null
    foreach ($ext in '.xlsx', '.xlsm', '.xls', '.ods', '.csv', '.tsv') {
        Set-ItemProperty -Path "$app\SupportedTypes" -Name $ext -Value ''
        New-Item -Path "HKCU:\Software\Classes\$ext\OpenWithList\opengrid.exe" -Force | Out-Null
    }

    # Apps & features entry.
    $un = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\OpenGrid'
    New-Item -Path $un -Force | Out-Null
    Set-ItemProperty -Path $un -Name DisplayName -Value 'OpenGrid'
    Set-ItemProperty -Path $un -Name DisplayVersion -Value $Version
    Set-ItemProperty -Path $un -Name Publisher -Value 'mrevds'
    Set-ItemProperty -Path $un -Name DisplayIcon -Value $Exe
    Set-ItemProperty -Path $un -Name InstallLocation -Value $Dir
    Set-ItemProperty -Path $un -Name URLInfoAbout -Value "https://github.com/$Repo"
    Set-ItemProperty -Path $un -Name NoModify -Value 1 -Type DWord
    Set-ItemProperty -Path $un -Name NoRepair -Value 1 -Type DWord
    Set-ItemProperty -Path $un -Name UninstallString -Value "powershell.exe -NoProfile -ExecutionPolicy Bypass -File `"$Dir\uninstall.ps1`""

    Write-Host "==> Готово: $Exe (меню Пуск → OpenGrid)"
    Write-Host '    Обновить: запустите эту же команду ещё раз. Удалить: Параметры → Приложения → OpenGrid'
} finally {
    Remove-Item -Recurse -Force $Tmp -ErrorAction SilentlyContinue
}
