# SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later
. (Join-Path $PSScriptRoot 'resolve-qa-uninstaller.ps1')

$ErrorActionPreference = 'Stop'
$root = Join-Path ([IO.Path]::GetTempPath()) ('farthing-qa-regression-' + [guid]::NewGuid().ToString('N'))
try {
    New-Item -ItemType Directory -Path $root | Out-Null
    $expected = Join-Path $root 'Uninstall Farthing Register.exe'
    New-Item -ItemType File -Path $expected | Out-Null
    foreach ($value in @($expected, ('"' + $expected + '"'), ($expected + ' /currentuser'), ('"' + $expected + '" /currentuser'))) {
        $result = Resolve-QaUninstaller $value $root
        if ($result.Path -ne $expected -or $result.Arguments[0] -ne '/S') { throw 'Incorrect resolved command' }
        $wantMode = $value.EndsWith(' /currentuser')
        if (($result.Arguments -contains '/currentuser') -ne $wantMode) { throw 'Mode not preserved' }
    }
    foreach ($value in @('C:\Windows\System32\cmd.exe', ('"' + $expected + '" /allusers'), ('"' + $expected + '" & whoami'), ($expected + '.bak'), (Join-Path $root '..\Uninstall Farthing Register.exe'))) {
        $rejected = $false
        try { Resolve-QaUninstaller $value $root | Out-Null } catch { $rejected = $true }
        if (!$rejected) { throw "Unexpected acceptance: $value" }
    }
    Remove-Item -LiteralPath $expected
    $rejected = $false
    try { Resolve-QaUninstaller $expected $root | Out-Null } catch { $rejected = $true }
    if (!$rejected) { throw 'Accepted missing uninstaller' }
    Write-Output 'PASS: 4 accepted registrations, 5 rejected registrations, missing executable rejected'
} finally {
    Remove-Item -LiteralPath $root -Recurse -Force
}
