// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package avatars

import (
	"fmt"
	"strings"

	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/utils"
)

// Reference: https://en.gravatar.com/site/implement/hash/
const gravatarUrlFormat = "https://www.gravatar.com/avatar/%s"

// GravatarAvatarProvider represents the gravatar avatar provider
type GravatarAvatarProvider struct {
}

// NewGravatarAvatarProvider returns a new gravatar avatar provider
func NewGravatarAvatarProvider() *GravatarAvatarProvider {
	return &GravatarAvatarProvider{}
}

// GetAvatarUrl returns the gravatar url
func (p *GravatarAvatarProvider) GetAvatarUrl(user *models.User) string {
	email := user.Email
	email = strings.TrimSpace(email)
	email = strings.ToLower(email)
	emailMd5 := utils.MD5EncodeToString([]byte(email))

	return fmt.Sprintf(gravatarUrlFormat, emailMd5)
}
