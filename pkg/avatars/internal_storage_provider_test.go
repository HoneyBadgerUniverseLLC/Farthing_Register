// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package avatars

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

func TestInternalStorageAvatarProvider_GetAvatarUrl(t *testing.T) {
	avatarProvider := NewInternalStorageAvatarProvider(&settings.Config{
		RootUrl: "https://foo.bar/",
	})

	expectedValue := "https://foo.bar/avatar/1234567890.jpg"
	actualValue := avatarProvider.GetAvatarUrl(&models.User{
		Uid:              1234567890,
		CustomAvatarType: "jpg",
	})

	assert.Equal(t, expectedValue, actualValue)
}

func TestInternalStorageAvatarProvider_GetAvatarUrl_EmptyCustomAvatarType(t *testing.T) {
	avatarProvider := NewInternalStorageAvatarProvider(&settings.Config{
		RootUrl: "https://foo.bar/",
	})

	expectedValue := ""
	actualValue := avatarProvider.GetAvatarUrl(&models.User{
		Uid:              1234567890,
		CustomAvatarType: "",
	})

	assert.Equal(t, expectedValue, actualValue)
}
