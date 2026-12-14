// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

export type LineAwesomeIconClassName = string;

export interface IconInfo extends Record<string, unknown> {
    readonly icon: LineAwesomeIconClassName;
}

export interface IconInfoWithId extends IconInfo {
    readonly id: string;
    readonly icon: LineAwesomeIconClassName;
}
