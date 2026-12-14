// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package middlewares

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

// AmapApiProxyAuthCookie adds amap api proxy auth cookie to cookies in response
func AmapApiProxyAuthCookie(c *core.WebContext, config *settings.Config) {
	token := c.GetTextualToken()
	c.SetTokenStringToCookie(token, int(config.TokenExpiredTime), "/_AMapService", false)
}
