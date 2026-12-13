// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package core

import (
	"sync"
	"sync/atomic"
)

var restoreAccess sync.RWMutex
var restoreBlocked atomic.Bool

// TryLedgerAccess covers HTTP handlers (including auth) and scheduled jobs.
// An exclusive restore cannot start while another operation is active.
func TryLedgerAccess(exclusive bool) (func(), bool) {
	var unlock func()
	if exclusive {
		if !restoreAccess.TryLock() {
			return nil, false
		}
		unlock = restoreAccess.Unlock
	} else {
		if !restoreAccess.TryRLock() {
			return nil, false
		}
		unlock = restoreAccess.RUnlock
	}
	if restoreBlocked.Load() {
		unlock()
		return nil, false
	}
	return unlock, true
}

// BlockRestoreAccess fails closed until a restart can recover the journal.
func BlockRestoreAccess() { restoreBlocked.Store(true) }
