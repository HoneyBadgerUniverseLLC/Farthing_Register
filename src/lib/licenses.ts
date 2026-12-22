// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

export function getLicense(): string {
    return __FARTHING_REGISTER_LICENSE__;
}

export function getThirdPartyLicenses(): LicenseInfo[] {
    return __FARTHING_REGISTER_THIRD_PARTY_LICENSES__ || [];
}
