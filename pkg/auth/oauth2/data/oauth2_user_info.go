// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package data

import "github.com/James-HoneyBadger/honey-ledger/pkg/core"

// OAuth2UserInfo represents the user info retrieved from OAuth 2.0 provider
type OAuth2UserInfo struct {
	UserName       string
	Email          string
	NickName       string
	LanguageCode   string
	CurrencyCode   string
	FirstDayOfWeek core.WeekDay
}
