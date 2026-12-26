#!/usr/bin/env bash
# SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
# SPDX-License-Identifier: GPL-3.0-or-later
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
mode="${1:-}"
sha="${2:-$(cat apps/sunrise.upstream)}"
[[ "$sha" =~ ^[0-9a-f]{40}$ ]] || { echo "Invalid upstream SHA" >&2; exit 1; }
git fetch --no-tags https://github.com/HoneyBadgerUniverseLLC/HB_SunRise.git "$sha"
upstream_tree=$(git rev-parse "$sha^{tree}")
if [[ "$mode" == verify ]]; then
    actual_tree=$(git rev-parse HEAD:apps/sunrise)
    if [[ "$actual_tree" != "$upstream_tree" ]]; then
        echo "SunRise mirror differs from pinned upstream $sha: expected tree $upstream_tree, found $actual_tree. Restore the exact upstream snapshot; do not edit apps/sunrise directly." >&2
        exit 1
    fi
    python3 scripts/check-money-engine.py --peer apps/sunrise
    echo "Verified exact SunRise tree at $sha"
    exit 0
fi
[[ "$mode" == update ]] || { echo "Usage: $0 verify|update [upstream SHA]" >&2; exit 1; }
git diff --quiet && git diff --cached --quiet || { echo "Tracked working tree must be clean" >&2; exit 1; }
# Only import ordinary files. A linked directory could redirect a mirror write.
if git ls-tree -r "$upstream_tree" | grep -E '^(120000|160000) ' >&2; then
    echo "SunRise snapshot contains a symlink or submodule" >&2
    exit 1
fi
python3 scripts/check-money-engine.py
git rm -qr apps/sunrise
git read-tree --prefix=apps/sunrise/ -u "$upstream_tree"
test "$(git rev-parse "$(git write-tree):apps/sunrise")" = "$upstream_tree"
printf '%s\n' "$sha" > apps/sunrise.upstream
# Mirror only the shared Go files declared in the reviewed upstream manifest.
# Keep Ledger-specific importer adapters untouched.
python3 - <<'PY'
import json
from pathlib import Path
import subprocess
source = Path("apps/sunrise")
root = Path("pkg/converters/msmoney")
manifest = Path("scripts/money-engine-manifest.json")
previous = json.loads(manifest.read_text())
updated = json.loads((source / manifest).read_text())
adapters = {
    "microsoft_money.go",
    "microsoft_money_transaction_data_file_importer.go",
    "microsoft_money_transaction_data_file_importer_test.go",
    "microsoft_money_transaction_data_table.go",
    "microsoft_money_transaction_data_table_test.go",
}
for name in set(previous) | set(updated):
    p = Path(name)
    if p.as_posix() != name or p.is_absolute() or ".." in p.parts or p.suffix != ".go" or name in adapters:
        raise SystemExit(f"Unexpected shared file: {name}")
    if any(parent.is_symlink() for parent in (root / p).parents):
        raise SystemExit(f"Linked destination directory: {name}")
for name in sorted(set(previous) - set(updated)):
    subprocess.run(["git", "rm", "--", str(root / name)], check=True)
for name in sorted(updated):
    src = source / root / name
    dst = root / name
    if src.is_symlink() or dst.is_symlink():
        raise SystemExit(f"Unexpected symlink: {name}")
    if name not in previous and dst.exists():
        raise SystemExit(f"New shared file collides with Ledger code: {name}")
    dst.parent.mkdir(parents=True, exist_ok=True)
    dst.write_bytes(src.read_bytes().replace(
        b'"github.com/James-HoneyBadger/hb-sunrise/',
        b'"github.com/James-HoneyBadger/honey-ledger/'))
    subprocess.run(["git", "add", "--", str(dst)], check=True)
manifest.write_text(json.dumps(updated, indent=2, sort_keys=True) + "\n")
PY
git add -- apps/sunrise.upstream scripts/money-engine-manifest.json
python3 scripts/check-money-engine.py --peer apps/sunrise
git diff --cached --check
