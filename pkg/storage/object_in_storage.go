// SPDX-FileCopyrightText: 2020-2026 MaysWind (i@mayswind.net)
// SPDX-License-Identifier: MIT

package storage

import (
	"io"
)

// ObjectInStorage represents the object instance in the storage
type ObjectInStorage interface {
	io.ReadCloser
	io.Seeker
}
