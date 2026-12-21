// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';
const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');
const { configureProfile } = require('./profileBrand.js');

for (const custom of [false, true]) {
    test(custom ? 'honors isolated user-data-dir override' : 'retains existing Honey Ledger profile and bytes', t => {
        const root = fs.mkdtempSync(path.join(os.tmpdir(), 'farthing-brand-'));
        t.after(() => fs.rmSync(root, { recursive: true, force: true }));
        const profile = path.join(root, custom ? 'synthetic-profile' : 'Honey Ledger');
        fs.mkdirSync(profile);
        fs.writeFileSync(path.join(profile, 'ledger.db'), 'synthetic ledger data');
        const assigned = {};
        configureProfile({
            commandLine: { getSwitchValue: key => {
                assert.equal(key, 'user-data-dir');
                return custom ? profile : '';
            } },
            getPath: key => { assert.equal(key, 'appData'); return root; },
            setName: name => { assigned.name = name; },
            setPath: (key, value) => { assigned[key] = value; }
        });
        assert.deepEqual(assigned, { name: 'Farthing Register', userData: profile, sessionData: profile });
        assert.equal(fs.readFileSync(path.join(profile, 'ledger.db'), 'utf8'), 'synthetic ledger data');
        assert.equal(fs.existsSync(path.join(root, 'Farthing Register')), false);
    });
}
