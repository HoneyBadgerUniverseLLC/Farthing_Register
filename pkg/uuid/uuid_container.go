// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-FileCopyrightText: 2026 Honey Badger Universe LLC (modifications)
// SPDX-License-Identifier: GPL-3.0-or-later

package uuid

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

// UuidContainer contains the current uuid generator
type UuidContainer struct {
	current UuidGenerator
}

// Initialize a uuid container singleton instance
var (
	Container = &UuidContainer{}
)

// InitializeUuidGenerator initializes the current uuid generator according to the config
func InitializeUuidGenerator(config *settings.Config) error {
	if config.UuidGeneratorType == settings.InternalUuidGeneratorType {
		generator, err := NewInternalUuidGenerator(config)
		Container.current = generator

		return err
	}

	return errs.ErrInvalidUuidMode
}

// GenerateUuid returns a new uuid by the current uuid generator
func (u *UuidContainer) GenerateUuid(uuidType UuidType) int64 {
	if u.current == nil {
		return 0
	}

	return u.current.GenerateUuid(uuidType)
}

// GenerateUuids returns new uuids by the current uuid generator
func (u *UuidContainer) GenerateUuids(uuidType UuidType, count uint16) []int64 {
	if u.current == nil {
		return nil
	}

	return u.current.GenerateUuids(uuidType, count)
}
