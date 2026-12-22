// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const test = require('node:test');
const { userDataPath, configPathFor } = require('./userDataLayout.js');

test('uses a separate profile and config, without discovering or adopting siblings', () => {
    const root = fs.mkdtempSync(path.join(os.tmpdir(), 'farthing-profile-'));
    try {
        for (const name of ['Honey Ledger', 'Ratel Ledger', 'HB Moxie']) {
            const dir = path.join(root, name, 'conf');
            fs.mkdirSync(dir, { recursive: true });
            fs.writeFileSync(path.join(dir, 'honey-ledger.ini'), 'synthetic marker');
        }
        const profile = userDataPath(root);
        assert.equal(profile, path.join(root, 'Farthing Register'));
        assert.equal(configPathFor(profile), path.join(profile, 'conf', 'farthing-register.ini'));
        assert.equal(fs.existsSync(profile), false);
        for (const name of ['Honey Ledger', 'Ratel Ledger', 'HB Moxie']) {
            assert.equal(fs.readFileSync(path.join(root, name, 'conf', 'honey-ledger.ini'), 'utf8'), 'synthetic marker');
        }
    } finally {
        fs.rmSync(root, { recursive: true, force: true });
    }
});
test('existing Farthing config remains at its independent path', () => {
    assert.equal(configPathFor('/synthetic/farthing'), path.join('/synthetic/farthing','conf','farthing-register.ini'));
});
