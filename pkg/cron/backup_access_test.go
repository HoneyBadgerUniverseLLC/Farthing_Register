// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later
package cron

import (
	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/stretchr/testify/require"
	"testing"
)

func TestAutoBackupExcludesLedgerAccess(t *testing.T) {
	job := NewAutoBackupJob(&settings.Config{AutoBackupIntervalHours: 1})
	require.True(t, job.ExclusiveLedgerAccess)
	ran := false
	job.Run = func(c *core.CronContext) error {
		ran = true
		_, ok := core.TryLedgerAccess(false)
		require.False(t, ok)
		return nil
	}
	release, ok := core.TryLedgerAccess(false)
	require.True(t, ok)
	job.doRun()
	release()
	require.False(t, ran)
	job.doRun()
	require.True(t, ran)
}
