// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

package mail

// Mailer is email sender interface
type Mailer interface {
	SendMail(message *MailMessage) error
}
