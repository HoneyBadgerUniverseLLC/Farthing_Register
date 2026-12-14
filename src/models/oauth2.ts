// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

export interface OAuth2CallbackLoginRequest {
    readonly password?: string;
    readonly passcode?: string;
    readonly token?: string;
}
