// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

export interface VersionInfo {
    readonly version: string;
    readonly commitHash: string;
    readonly buildTime?: string;
}
