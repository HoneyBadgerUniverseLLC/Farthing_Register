// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package avatars

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
)

// NullAvatarProvider represents the null avatar provider
type NullAvatarProvider struct {
}

// NewNullAvatarProvider returns a new null avatar provider
func NewNullAvatarProvider() *NullAvatarProvider {
	return &NullAvatarProvider{}
}

// GetAvatarUrl returns an empty url
func (p *NullAvatarProvider) GetAvatarUrl(user *models.User) string {
	return ""
}
