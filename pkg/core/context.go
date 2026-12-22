// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package core

import "context"

// Context is the base context of Farthing Register
type Context interface {
	context.Context
	GetContextId() string
	GetClientLocale() string
}
