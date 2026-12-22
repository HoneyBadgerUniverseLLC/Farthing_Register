// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

import type { VersionInfo } from '@/core/version.ts';

import { getBasePath } from './web.ts';

const clientVersionHolder: VersionInfo = {
    version: __FARTHING_REGISTER_VERSION__,
    commitHash: __FARTHING_REGISTER_BUILD_COMMIT_HASH__,
    buildTime: __FARTHING_REGISTER_BUILD_UNIX_TIME__
};

export function formatDisplayVersion(versionInfo: VersionInfo): string {
    const isRelease = !versionInfo.buildTime;
    const commitHash = versionInfo.commitHash;
    let version = versionInfo.version;

    if (version && (!isRelease || !isProduction())) {
        version += '-dev';
    }

    if (!version) {
        version = 'unknown';
    } else {
        version = 'v' + version;
    }

    if (commitHash) {
        version += ` (${commitHash.substring(0, Math.min(7, commitHash.length))})`;
    }

    return version;
}

export function isProduction(): boolean {
    return __FARTHING_REGISTER_IS_PRODUCTION__;
}

export function getClientVersionInfo(): VersionInfo {
    return clientVersionHolder;
}

export function getClientDisplayVersion(): string {
    return formatDisplayVersion(clientVersionHolder);
}

export function getClientBuildTime(): string {
    return clientVersionHolder.buildTime || '';
}

export function getDesktopVersionPath(): string {
    if (isProduction()) {
        return getBasePath() + '/desktop#/';
    } else {
        return getBasePath() + '/desktop.html#/';
    }
}
