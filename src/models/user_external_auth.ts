// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

export interface UserExternalAuthUnlinkRequest {
    readonly externalAuthType: string;
    readonly password: string;
}

export interface UserExternalAuthInfoResponse {
    readonly externalAuthCategory: string;
    readonly externalAuthType: string;
    readonly linked: boolean;
    readonly externalUsername?: string;
    readonly createdAt?: number;
}
