#!/usr/bin/env node
// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

// Verifies that product identity is consistent across the manifests, the
// desktop shell, the admin tool, and the licence.

import { readFileSync } from 'node:fs';
import { createHash } from 'node:crypto';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');

const EXPECTED_NAME = 'honey-ledger';
const EXPECTED_PRODUCT_NAME = 'Farthing Register';
const EXPECTED_APP_ID_PREFIX = 'com.honeybadger.';
const COPYRIGHT_HOLDER = 'Honey Badger Universe LLC';

const read = path => readFileSync(join(root, path), 'utf8');
const failures = [];

function check(description, condition, detail) {
    if (!condition) {
        failures.push(detail ? `${description}: ${detail}` : description);
    }
}

const pkg = JSON.parse(read('package.json'));
const electronPkg = JSON.parse(read('electron/package.json'));
const adminMain = read('admin/main.go');
const licence = read('LICENSE');
const notice = read('NOTICE');
const readme = read('README.md');

check('package.json name', pkg.name === EXPECTED_NAME, `expected "${EXPECTED_NAME}", found "${pkg.name}"`);

check(
    'electron build.productName',
    electronPkg.build?.productName === EXPECTED_PRODUCT_NAME,
    `expected "${EXPECTED_PRODUCT_NAME}", found "${electronPkg.build?.productName}"`
);

const appId = electronPkg.build?.appId ?? '';
check(
    'electron build.appId',
    appId.startsWith(EXPECTED_APP_ID_PREFIX),
    `expected a "${EXPECTED_APP_ID_PREFIX}*" identifier, found "${appId}"`
);

// The admin tool must live in the same reverse-DNS namespace as the app.
const adminIdMatch = adminMain.match(/app\.NewWithID\("([^"]+)"\)/);
check('admin Fyne application ID', adminIdMatch !== null, 'no app.NewWithID call found');

if (appId && adminIdMatch) {
    const expectedAdminId = `${appId}.admin`;
    check(
        'admin Fyne application ID',
        adminIdMatch[1] === expectedAdminId,
        `expected "${expectedAdminId}", found "${adminIdMatch[1]}"`
    );
}

check(
    'version consistency between package.json and electron/package.json',
    pkg.version === electronPkg.version,
    `package.json is ${pkg.version}, electron/package.json is ${electronPkg.version}`
);

// LICENSE holds the verbatim GPL-3.0 text, so the copyright notice lives in NOTICE.
check('LICENSE is the GPL-3.0 text', licence.includes('GNU GENERAL PUBLIC LICENSE') && licence.includes('Version 3, 29 June 2007'));
check('NOTICE copyright holder', notice.includes(COPYRIGHT_HOLDER), `"${COPYRIGHT_HOLDER}" not found`);
check('README copyright holder', readme.includes(COPYRIGHT_HOLDER), `"${COPYRIGHT_HOLDER}" not found`);

const mit = notice.replace(/\r\n/g, '\n').split('The original MIT license follows verbatim:\n\n')[1] ?? '';
check('Original MIT notice intact', createHash('sha256').update(mit).digest('hex') === '25a41a6486f551c0a506054664732d07065683ff017376adf8f5da30d95e6131');
check('Upstream README attribution', readme.includes('MaysWind') && readme.includes('ezBookkeeping'));
check('About attribution', JSON.parse(read('third-party-dependencies.json')).some(entry => entry.name.includes('ezBookkeeping') && entry.copyright.includes('MaysWind')));

check('Microsoft compatibility disclaimer', notice.includes('not affiliated with, endorsed by, or sponsored by Microsoft Corporation') && readme.includes('not affiliated with, endorsed by, or sponsored by Microsoft Corporation'));

// Verify the approved icon assets and their platform dimensions.
const icons = JSON.parse(read('docs/icon-assets-sha256.json'));
for (const [name, hash] of Object.entries(icons)) {
    const bytes = readFileSync(join(root, name));
    check(name + ' SHA-256', createHash('sha256').update(bytes).digest('hex') === hash);
}
for (const [name, size] of [['electron/assets/icon.png', 1024], ['public/img/farthing-register-logo.png', 256], ['public/favicon.png', 32]]) {
    const bytes = readFileSync(join(root, name));
    check(name + ' PNG dimensions', bytes.subarray(0, 8).toString('hex') === '89504e470d0a1a0a' && bytes.readUInt32BE(16) === size && bytes.readUInt32BE(20) === size);
}
for (const [name, expected] of [['electron/assets/icon.ico', [16, 24, 32, 48, 64, 128, 256]], ['public/favicon.ico', [16, 32, 48]]]) {
    const bytes = readFileSync(join(root, name));
    const count = bytes.readUInt16LE(4);
    const sizes = Array.from({ length: count }, (_, i) => bytes[6 + i * 16] || 256).sort((a, b) => a - b);
    check(name + ' ICO sizes', bytes.readUInt32LE(0) === 65536 && JSON.stringify(sizes) === JSON.stringify(expected));
}
const icns = readFileSync(join(root, 'electron/assets/icon.icns'));
check('macOS ICNS container', icns.subarray(0, 4).toString() === 'icns' && icns.readUInt32BE(4) === icns.length);
check('renderer uses approved logo', read('src/consts/asset.ts').includes('/farthing-register-logo.png'));

if (failures.length > 0) {
    console.error('Brand consistency check failed:');

    for (const failure of failures) {
        console.error(`  - ${failure}`);
    }

    process.exit(1);
}

console.log('Brand consistency check passed.');
