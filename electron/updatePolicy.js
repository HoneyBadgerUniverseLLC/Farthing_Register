// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

'use strict';

// Only the currently supported Linux AppImage update feed is eligible.
// Unsigned or unqualified Windows/macOS feeds must not be contacted.
function shouldAutoUpdate({ isPackaged, platform, env }) {
    return isPackaged === true &&
        platform === 'linux' &&
        Boolean(env.APPIMAGE) &&
        env.HONEY_DISABLE_UPDATE_CHECK !== '1' &&
        env.RATEL_DISABLE_UPDATE_CHECK !== '1';
}

module.exports = { shouldAutoUpdate };
