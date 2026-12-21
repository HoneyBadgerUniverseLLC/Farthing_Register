// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

import type { ApplicationCloudSetting } from '@/core/setting.ts';

export interface UserApplicationCloudSettingsUpdateRequest {
    readonly settings: ApplicationCloudSetting[];
    readonly fullUpdate: boolean;
}
