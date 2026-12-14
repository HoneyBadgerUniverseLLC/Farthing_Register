// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package httpclient

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
)

const (
	logHandleKey = "log_handler"
)

// HttpResponseLogHandlerFunc represents the http response log handler function
type HttpResponseLogHandlerFunc func([]byte)

// httpRequestContext represents the context for http request
type httpRequestContext struct {
	core.Context
	logHandler HttpResponseLogHandlerFunc
}

// Value returns the value associated with key
func (c *httpRequestContext) Value(key any) any {
	if key == logHandleKey {
		return c.logHandler
	}

	return c.Context.Value(key)
}

// CustomHttpResponseLog returns a context with http response log handler
func CustomHttpResponseLog(c core.Context, responseLogHandler HttpResponseLogHandlerFunc) core.Context {
	return &httpRequestContext{
		Context:    c,
		logHandler: responseLogHandler,
	}
}
