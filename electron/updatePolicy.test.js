// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';

const assert = require('node:assert/strict');
const test = require('node:test');
const { shouldAutoUpdate } = require('./updatePolicy.js');
const { build } = require('./package.json');

const appImage = { APPIMAGE: '/tmp/honey-ledger.AppImage' };
const cases = [
    ['packaged Linux AppImage', true, 'linux', appImage, true],
    ['Linux package without AppImage', true, 'linux', {}, false],
    ['Linux package with empty AppImage', true, 'linux', { APPIMAGE: '' }, false],
    ['development AppImage', false, 'linux', appImage, false],
    ['Windows installer', true, 'win32', {}, false],
    ['Windows with AppImage variable', true, 'win32', appImage, false],
    ['macOS installer', true, 'darwin', {}, false],
    ['macOS with AppImage variable', true, 'darwin', appImage, false],
    ['current opt-out', true, 'linux', { ...appImage, HONEY_DISABLE_UPDATE_CHECK: '1' }, false],
    ['legacy opt-out', true, 'linux', { ...appImage, RATEL_DISABLE_UPDATE_CHECK: '1' }, false],
    ['explicit false opt-out', true, 'linux', { ...appImage, HONEY_DISABLE_UPDATE_CHECK: '0' }, true],
];

for (const [name, isPackaged, platform, env, expected] of cases) {
    test(name, () => assert.equal(shouldAutoUpdate({ isPackaged, platform, env }), expected));
}

test('packaging includes the actual policy used by the Electron entry point', () => {
    assert.ok(build.files.includes('updatePolicy.js'));
});

test('unqualified platform update metadata is disabled', () => {
    assert.equal(build.mac.publish, null);
    assert.equal(build.win.publish, null);
    assert.ok(build.publish.some(feed => feed.provider === 'github'));
});
