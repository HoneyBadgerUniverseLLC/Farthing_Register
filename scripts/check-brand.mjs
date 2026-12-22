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

const EXPECTED_NAME = 'farthing-register';
const EXPECTED_PRODUCT_NAME = 'Farthing Register';
const EXPECTED_APP_ID_PREFIX = 'com.honeybadger.farthingregister';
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
    appId === EXPECTED_APP_ID_PREFIX,
    `expected "${EXPECTED_APP_ID_PREFIX}" identifier, found "${appId}"`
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
check('Own release repository', electronPkg.homepage === 'https://github.com/HoneyBadgerUniverseLLC/Farthing_Register');
check('No unqualified automatic release feed', electronPkg.build.publish === null);
check('Own backend', electronPkg.build.extraResources.some(item => item.to === 'backend/' && item.filter?.includes('farthing-register.exe')));
check('Own installer artifact', electronPkg.build.artifactName.startsWith('farthing-register-'));
check('Own desktop profile', read('electron/userDataLayout.js').includes("'Farthing Register'"));
check('Own configuration', read('pkg/settings/setting.go').includes('/conf/farthing-register.ini'));
check('Own frontend locale', read('src/locales/en.json').includes('"title": "Farthing Register"'));
check('Upstream README attribution', readme.includes('MaysWind') && readme.includes('ezBookkeeping'));
check('About attribution', JSON.parse(read('third-party-dependencies.json')).some(entry => entry.name.includes('ezBookkeeping') && entry.copyright.includes('MaysWind')));

check('Microsoft compatibility disclaimer', notice.includes('not affiliated with, endorsed by, or sponsored by Microsoft Corporation') && readme.includes('not affiliated with, endorsed by, or sponsored by Microsoft Corporation'));

if (failures.length > 0) {
    console.error('Brand consistency check failed:');

    for (const failure of failures) {
        console.error(`  - ${failure}`);
    }

    process.exit(1);
}

console.log('Brand consistency check passed.');
