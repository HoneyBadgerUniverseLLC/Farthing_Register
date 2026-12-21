// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/stretchr/testify/require"
)

// The pendingRestoreDirs/hasPendingRestore pair must fail closed: whenever an
// interrupted restore cannot be safely resolved, normal operation must stop.
// Only a recovery directory with no journal yet is demonstrably harmless — it
// is the preparation window between os.MkdirTemp and the journal write, during
// which no live file has been touched.

func TestPendingRestoreDirs_NoBackupDir(t *testing.T) {
	dirs, err := pendingRestoreDirs(filepath.Join(t.TempDir(), "missing"))
	require.NoError(t, err)
	require.Empty(t, dirs)
}

func TestPendingRestoreDirs_SkipsUnrelatedEntries(t *testing.T) {
	backupDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(backupDir, "backup_20240101_000000.zip"), []byte("zip"), 0600))
	require.NoError(t, os.Mkdir(filepath.Join(backupDir, "plain-dir"), 0750))

	dirs, err := pendingRestoreDirs(backupDir)
	require.NoError(t, err)
	require.Empty(t, dirs)
}

func TestPendingRestoreDirs_SkipsHarmlessPreparationDir(t *testing.T) {
	// A recovery directory without a journal yet is the preparation window and
	// must be skipped without error, since no live file has been changed.
	backupDir := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(backupDir, ".restore-recovery-prep"), 0750))

	dirs, err := pendingRestoreDirs(backupDir)
	require.NoError(t, err)
	require.Empty(t, dirs)
	require.False(t, hasPendingRestore(backupDir))
}

func TestPendingRestoreDirs_FindsJournalDir(t *testing.T) {
	backupDir := t.TempDir()
	recovery := filepath.Join(backupDir, ".restore-recovery-pending")
	require.NoError(t, os.Mkdir(recovery, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(recovery, "journal.json"), []byte(`{"version":1,"originals":[]}`), 0600))

	dirs, err := pendingRestoreDirs(backupDir)
	require.NoError(t, err)
	require.Equal(t, []string{recovery}, dirs)
	require.True(t, hasPendingRestore(backupDir))
}

func TestPendingRestoreDirs_FailsClosedOnFileEntry(t *testing.T) {
	// A regular file carrying the recovery prefix is an ambiguous, damaged
	// record. It must not be silently skipped.
	backupDir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(backupDir, ".restore-recovery-bad"), []byte("x"), 0600))

	_, err := pendingRestoreDirs(backupDir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsafe recovery directory")
	// hasPendingRestore must also fail closed and block a restore.
	require.True(t, hasPendingRestore(backupDir))
}

func TestPendingRestoreDirs_FailsClosedOnDirectoryJournal(t *testing.T) {
	// A journal entry that is not a regular file cannot be trusted; it is a
	// damaged recovery record and must stop normal operation.
	backupDir := t.TempDir()
	recovery := filepath.Join(backupDir, ".restore-recovery-dirjournal")
	require.NoError(t, os.Mkdir(recovery, 0750))
	require.NoError(t, os.Mkdir(filepath.Join(recovery, "journal.json"), 0750))

	_, err := pendingRestoreDirs(backupDir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsafe restore journal")
	require.True(t, hasPendingRestore(backupDir))
}

func TestPendingRestoreDirs_FailsClosedOnSymlinkJournal(t *testing.T) {
	backupDir := t.TempDir()
	recovery := filepath.Join(backupDir, ".restore-recovery-symlink")
	require.NoError(t, os.Mkdir(recovery, 0750))
	target := filepath.Join(backupDir, "elsewhere.json")
	require.NoError(t, os.WriteFile(target, []byte(`{}`), 0600))
	if err := os.Symlink(target, filepath.Join(recovery, "journal.json")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	_, err := pendingRestoreDirs(backupDir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "unsafe restore journal")
	require.True(t, hasPendingRestore(backupDir))
}

func TestPendingRestoreDirs_FailsClosedOnUnreadableJournalDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permission bits unavailable on Windows")
	}
	backupDir := t.TempDir()
	recovery := filepath.Join(backupDir, ".restore-recovery-locked")
	require.NoError(t, os.Mkdir(recovery, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(recovery, "journal.json"), []byte(`{"version":1,"originals":[]}`), 0600))

	// A recovery directory we cannot inspect is ambiguous: fail closed rather
	// than assume it is safe.
	require.NoError(t, os.Chmod(recovery, 0000))
	defer os.Chmod(recovery, 0750)
	if _, err := os.Lstat(filepath.Join(recovery, "journal.json")); err == nil {
		t.Skip("cannot simulate unreadable recovery directory on this platform/user")
	}

	_, err := pendingRestoreDirs(backupDir)
	require.Error(t, err)
	require.True(t, hasPendingRestore(backupDir))
}

func TestHasPendingRestore_ConcurrentReadsAreStable(t *testing.T) {
	backupDir := t.TempDir()
	recovery := filepath.Join(backupDir, ".restore-recovery-pending")
	require.NoError(t, os.Mkdir(recovery, 0750))
	require.NoError(t, os.WriteFile(filepath.Join(recovery, "journal.json"), []byte(`{"version":1,"originals":[]}`), 0600))

	var wg sync.WaitGroup
	results := make(chan bool, 16)
	for i := 0; i < cap(results); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- hasPendingRestore(backupDir)
		}()
	}
	wg.Wait()
	close(results)
	for pending := range results {
		require.True(t, pending)
	}
}

// TestRecoverInterruptedRestore_RejectsAmbiguousRecords checks the startup
// recovery boundary, not merely the journal-discovery helper.
func TestRecoverInterruptedRestore_RejectsAmbiguousRecords(t *testing.T) {
	for _, tc := range []struct {
		name     string
		journals []string
	}{
		{"malformed", []string{"{"}},
		{"empty", []string{"{}"}},
		{"multiple", []string{`{"Version":1,"Originals":[]}`, `{"Version":1,"Originals":[]}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			backup := filepath.Join(root, backupDirName)
			require.NoError(t, os.Mkdir(backup, 0700))
			db := filepath.Join(root, "ledger.db")
			before := []byte("synthetic pre-recovery database bytes")
			require.NoError(t, os.WriteFile(db, before, 0600))
			for i, journal := range tc.journals {
				recovery := filepath.Join(backup, recoveryPrefix+string(rune('a'+i)))
				require.NoError(t, os.Mkdir(recovery, 0700))
				require.NoError(t, os.WriteFile(filepath.Join(recovery, journalName), []byte(journal), 0600))
			}
			cfg := &settings.Config{WorkingPath: root, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: db}}
			require.Error(t, RecoverInterruptedRestore(cfg))
			require.True(t, hasPendingRestore(backup))
			after, err := os.ReadFile(db)
			require.NoError(t, err)
			require.Equal(t, before, after)
			for i, expected := range tc.journals {
				journal := filepath.Join(backup, recoveryPrefix+string(rune('a'+i)), journalName)
				actual, err := os.ReadFile(journal)
				require.NoError(t, err)
				require.Equal(t, expected, string(actual))
			}
		})
	}
}
