# SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later
# Resolve only the expected per-user NSIS uninstaller registration.
function Resolve-QaUninstaller {
    param([string]$Registration, [string]$Destination)
    $expected = Join-Path $Destination 'Uninstall Farthing Register.exe'
    # NSIS registers a quoted executable, optionally followed by /currentuser.
    # Never execute the registry string as a command or accept arbitrary flags.
    $allowed = @(
        $expected,
        ('"' + $expected + '"'),
        ($expected + ' /currentuser'),
        ('"' + $expected + '" /currentuser')
    )
    if ($Registration.Trim() -notin $allowed) {
        throw "Unexpected NSIS uninstall registration: $Registration"
    }
    $file = Get-Item -LiteralPath $expected -ErrorAction Stop
    if ($file.PSIsContainer -or ($file.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
        throw 'Expected regular uninstaller file inside QA destination'
    }
    $arguments = @('/S')
    if ($Registration.Trim().EndsWith(' /currentuser',[StringComparison]::OrdinalIgnoreCase)) {
        $arguments += '/currentuser'
    }
    [PSCustomObject]@{ Path = $file.FullName; Arguments = $arguments }
}
