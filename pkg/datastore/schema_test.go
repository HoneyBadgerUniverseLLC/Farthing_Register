// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package datastore

import (
	"database/sql"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
)

// TestSQLiteSnapshotConnStrEscapesSpecialCharacters verifies that literal
// '?', '#' and '%' in a snapshot path are percent-escaped so the SQLite URI
// opens the exact file rather than misreading a query or fragment separator.
func TestSQLiteSnapshotConnStrEscapesSpecialCharacters(t *testing.T) {
	name, file := "weird ?#% dir", "snap #1?.db"
	if runtime.GOOS == "windows" {
		name, file = "weird #% dir", "snap #1.db"
	}
	root := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.MkdirAll(root, 0750))
	path := filepath.Join(root, file)

	// The sqlite3 driver itself parses '%' in DSNs, so build the fixture at a
	// plain path and move it into the special-character path.
	plain := filepath.Join(t.TempDir(), "plain.db")
	conn, err := sql.Open("sqlite3", plain)
	require.NoError(t, err)
	_, err = conn.Exec("CREATE TABLE t (id INTEGER PRIMARY KEY)")
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.NoError(t, os.Rename(plain, path))

	connStr, err := sqliteSnapshotConnStr(path)
	require.NoError(t, err)
	if runtime.GOOS != "windows" {
		require.Contains(t, connStr, "%3F")
	}
	require.Contains(t, connStr, "%23") // '#'
	require.Contains(t, connStr, "%25") // '%'
	require.Contains(t, connStr, "%20") // ' '

	// The escaped URI opens the exact staged file and upgrades it in place.
	require.NoError(t, UpgradeSQLiteSnapshot(core.NewNullContext(), path))
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		_, statErr := os.Lstat(path + suffix)
		require.True(t, os.IsNotExist(statErr), "unexpected sidecar %s", suffix)
	}
}

// TestCheckpointComplete accepts only a fully checkpointed WAL result.
func TestCheckpointComplete(t *testing.T) {
	require.NoError(t, checkpointComplete(map[string]string{"busy": "0", "log": "0", "checkpointed": "5"}))
	require.NoError(t, checkpointComplete(map[string]string{"busy": "0", "log": "0", "checkpointed": "0"}))

	require.Error(t, checkpointComplete(map[string]string{"busy": "1", "log": "0", "checkpointed": "0"}))
	require.Error(t, checkpointComplete(map[string]string{"busy": "0", "log": "3", "checkpointed": "3"}))
	require.Error(t, checkpointComplete(map[string]string{"busy": "0", "log": "0", "checkpointed": "-1"}))
	require.Error(t, checkpointComplete(map[string]string{}))
	require.Error(t, checkpointComplete(map[string]string{"busy": "", "log": "0", "checkpointed": "0"}))
	require.Error(t, checkpointComplete(map[string]string{"busy": "0", "log": "0", "checkpointed": "bogus"}))
	require.Error(t, checkpointComplete(map[string]string{"busy": "0", "log": "0", "checkpointed": "-2"}))
}

// TestUpgradeSQLiteSnapshotRefusesToCreateMissingFile verifies that a missing
// snapshot is rejected without creating it.
func TestUpgradeSQLiteSnapshotRefusesToCreateMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.db")
	err := UpgradeSQLiteSnapshot(core.NewNullContext(), missing)
	require.Error(t, err)
	_, statErr := os.Lstat(missing)
	require.True(t, os.IsNotExist(statErr), "snapshot upgrade must not create the file")
}

// TestUpgradeSQLiteSnapshotRejectsNonRegularFile verifies fail-closed handling
// of a path that is not a regular file.
func TestUpgradeSQLiteSnapshotRejectsNonRegularFile(t *testing.T) {
	dir := t.TempDir()
	err := UpgradeSQLiteSnapshot(core.NewNullContext(), dir)
	require.Error(t, err)
	require.Contains(t, err.Error(), "not a regular file")
}
