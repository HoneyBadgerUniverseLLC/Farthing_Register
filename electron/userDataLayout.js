// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';

const path = require('node:path');

// Farthing Register is independent. Never discover, copy, rename, or adopt
// another application's configuration or financial data on startup.
function userDataPath(appDataDir) {
    return path.join(appDataDir, 'Farthing Register');
}

function configPathFor(profileDir) {
    return path.join(profileDir, 'conf', 'farthing-register.ini');
}

module.exports = { userDataPath, configPathFor };
