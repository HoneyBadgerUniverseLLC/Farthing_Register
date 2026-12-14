// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

package mail

// MailMessage represents an email entity
type MailMessage struct {
	To      string
	Subject string
	Body    string
}
