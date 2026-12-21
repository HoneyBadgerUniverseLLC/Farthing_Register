// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';
const path = require('node:path');
const fs = require('node:fs');

function configureProfile(app) {
    const explicit = app.commandLine.getSwitchValue('user-data-dir');
    const profile = explicit ? path.resolve(explicit) : path.join(app.getPath('appData'), 'Honey Ledger');
    fs.mkdirSync(profile, { recursive: true, mode: 0o700 });
    app.setName('Farthing Register');
    app.setPath('userData', profile);
    app.setPath('sessionData', profile);
}

module.exports = { configureProfile };
