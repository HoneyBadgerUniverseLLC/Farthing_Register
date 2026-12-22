#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later

set -euo pipefail
out=${1:?package directory required}
release=${2:-0}
root=$(cd "$(dirname "$0")/.." && pwd)
shopt -s nullglob
images=("$out"/*.dmg)
[[ ${#images[@]} -eq 1 ]] || { echo 'Expected exactly one macOS DMG' >&2; exit 1; }
[[ ! -e "$out/latest-mac.yml" ]] || { echo 'Unexpected macOS update manifest' >&2; exit 1; }
mount=$(mktemp -d)
cleanup() { hdiutil detach "$mount" >/dev/null 2>&1 || true; rmdir "$mount" 2>/dev/null || true; }
trap cleanup EXIT
hdiutil verify "${images[0]}"
hdiutil attach -readonly -nobrowse -mountpoint "$mount" "${images[0]}"
app="$mount/Farthing Register.app"
codesign --verify --deep --strict --verbose=2 "$app"
[[ $(lipo -archs "$app/Contents/MacOS/Farthing Register") == arm64 ]]
[[ $(lipo -archs "$app/Contents/Resources/backend/farthing-register") == arm64 ]]
[[ -x "$app/Contents/Resources/backend/farthing-register" ]]
[[ -f "$app/Contents/Resources/backend/public/desktop.html" ]]
grep -Fq "Copyright (c) 2020-2026 MaysWind" "$app/Contents/Resources/NOTICE"
[[ "$(shasum -a 256 "$app/Contents/Resources/NOTICE" | cut -d' ' -f1)" == "$(shasum -a 256 "$root/NOTICE" | cut -d' ' -f1)" ]]
listing=$(cd "$root/electron" && ./node_modules/.bin/asar list "$app/Contents/Resources/app.asar")
[[ ! -e "$app/Contents/Resources/app-update.yml" ]] || { echo 'Unexpected macOS embedded update feed' >&2; exit 1; }
for entry in main.js preload.js userDataLayout.js updatePolicy.js; do
  grep -Fx "/$entry" <<< "$listing" >/dev/null
done
if [[ $release == 1 ]]; then
  codesign -dv --verbose=4 "$app" 2>&1 | grep '^Authority=Developer ID Application:'
  xcrun stapler validate "$app"
  spctl --assess --type execute --verbose=2 "$app"
fi
printf 'macOS DMG validation passed (release=%s)\n' "$release"
