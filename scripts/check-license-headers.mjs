#!/usr/bin/env node
// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

// Validate project and inherited source notices against the reviewed provenance inventory.

import { readdirSync, readFileSync } from 'node:fs';
import { dirname, extname, join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

// Generated output and dependencies are not ours to annotate.
const SKIP_DIRS = new Set(['.git', 'node_modules', 'dist', 'build', 'release', 'vendor', 'package']);

const COMMENT_STYLES = {
    '.go': ['// ', ''],
    '.ts': ['// ', ''],
    '.tsx': ['// ', ''],
    '.js': ['// ', ''],
    '.mjs': ['// ', ''],
    '.cjs': ['// ', ''],
    '.sh': ['# ', ''],
    '.ps1': ['# ', ''],
    '.bat': ['REM ', ''],
    '.vue': ['<!-- ', ' -->'],
};

const COPYRIGHT = 'SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC';
const IDENTIFIER = 'SPDX-License-Identifier: GPL-3.0-or-later';
const UPSTREAM = 'SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)';
const MODIFICATIONS = 'SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)';
const provenance = JSON.parse(readFileSync(join(root, 'docs/upstream-source-paths.json'), 'utf8')).files;

function* walk(dir) {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
        if (entry.isDirectory()) {
            if (!SKIP_DIRS.has(entry.name)) {
                yield* walk(join(dir, entry.name));
            }
        } else if (entry.isFile()) {
            yield join(dir, entry.name);
        }
    }
}

const failures = [];
let checked = 0;

for (const path of walk(root)) {
    // Wails generates these bindings and ships its own runtime notice.
    // They are not Honey Badger-authored source.
    if (relative(root, path).split(/[\\/]/).join('/').startsWith('apps/sunrise/desktop/frontend/wailsjs/')) {
        continue;
    }
    const style = COMMENT_STYLES[extname(path)];

    if (style === undefined) {
        continue;
    }

    const [open, close] = style;
    const lines = readFileSync(path, 'utf8').split('\n');
    // A shebang has to stay on line one, so the header follows it.
    const start = lines[0].startsWith('#!') ? 1 : 0;

    checked += 1;

    const relativePath = relative(root, path).split(/[\\/]/).join('/');
    // SunRise is authoritative for its mirror; accept its corrected upstream headers during synchronization.
    const mirroredContext = relativePath === 'apps/sunrise/pkg/core/context.go' || relativePath === 'apps/sunrise/pkg/core/context_null.go';
    const inherited = provenance[relativePath] ?? (mirroredContext && lines[start].includes(UPSTREAM) ? { unmodified: relativePath.endsWith('context_null.go') } : undefined);
    const expected = inherited
        ? [UPSTREAM, ...(inherited.unmodified ? ['SPDX-License-Identifier: MIT'] : [MODIFICATIONS, IDENTIFIER])]
        : [COPYRIGHT, IDENTIFIER];
    if (!expected.every((value, index) => lines[start + index].replace(/\r$/, '') === `${open}${value}${close}`)) {
        failures.push(relative(root, path));
    }
}

for (const file of Object.keys(provenance)) {
    if (!readFileSync(join(root, file), 'utf8').includes(UPSTREAM)) failures.push(file);
}

if (failures.length > 0) {
    console.error('License header check failed; restore the required SPDX copyright and license headers in:');

    for (const file of failures) {
        console.error(`  - ${file}`);
    }

    process.exit(1);
}

console.log(`License header check passed: ${checked} source files.`);
