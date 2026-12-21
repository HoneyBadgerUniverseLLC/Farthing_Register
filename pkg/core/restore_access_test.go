// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package core

import "testing"

func TestRestoreAccessExclusion(t *testing.T) {
	read, ok := TryLedgerAccess(false)
	if !ok {
		t.Fatal("read refused")
	}
	if _, ok := TryLedgerAccess(true); ok {
		t.Fatal("restore allowed during read")
	}
	read()
	restore, ok := TryLedgerAccess(true)
	if !ok {
		t.Fatal("restore refused")
	}
	if _, ok := TryLedgerAccess(false); ok {
		t.Fatal("read allowed during restore")
	}
	if _, ok := TryLedgerAccess(true); ok {
		t.Fatal("second restore allowed")
	}
	restore()
	read, ok = TryLedgerAccess(false)
	if !ok {
		t.Fatal("read not restored")
	}
	read()
}
