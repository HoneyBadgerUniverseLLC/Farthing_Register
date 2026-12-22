// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

export function getBasePath(): string {
    const path = window.location.pathname;
    const lastSlashIndex = path.lastIndexOf('/');

    if (lastSlashIndex < 0) {
        return path;
    }

    return path.substring(0, lastSlashIndex);
}

export function navigateToHomePage(): void {
    if (__FARTHING_REGISTER_IS_PRODUCTION__) {
        window.location.replace(`desktop#/`);
    } else {
        window.location.replace(`desktop.html#/`);
    }
}
