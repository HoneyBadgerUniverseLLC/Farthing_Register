// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

package requestid

// RequestIdGenerator is common request generator interface
type RequestIdGenerator interface {
	GenerateRequestId(clientIpAddr string, clientPort uint16) string
	GetCurrentServerUniqId() uint16
	GetCurrentInstanceUniqId() uint16
}
