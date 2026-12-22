# SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later
param(
    [Parameter(Mandatory)][string] $Path,
    [Parameter(Mandatory)][int] $Machine
)
$ErrorActionPreference = 'Stop'
$file = Get-Item -LiteralPath $Path
$stream = [IO.File]::OpenRead($file.FullName)
try {
    $reader = [IO.BinaryReader]::new($stream)
    if ($stream.Length -lt 64 -or $reader.ReadUInt16() -ne 0x5a4d) {
        throw "Missing DOS signature: $Path"
    }
    $stream.Position = 0x3c
    $offset = $reader.ReadUInt32()
    if ($offset -gt ($stream.Length - 6)) { throw "Invalid PE offset: $Path" }
    $stream.Position = $offset
    if ($reader.ReadUInt32() -ne 0x4550) { throw "Missing PE signature: $Path" }
    $actual = $reader.ReadUInt16()
    if ($actual -ne $Machine) {
        throw ("Wrong PE machine for {0}: 0x{1:x4}, expected 0x{2:x4}" -f $Path,$actual,$Machine)
    }
    Write-Host ("Verified {0}: PE machine 0x{1:x4}" -f $Path,$actual)
} finally {
    $stream.Dispose()
}
