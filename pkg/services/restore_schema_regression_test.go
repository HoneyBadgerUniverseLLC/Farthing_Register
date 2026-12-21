// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

// accountCreateCurrent creates the real current Account schema (from the model)
// and one synthetic row, so tests exercise the live side at the schema the
// application actually uses.
func accountCreateCurrent(t *testing.T, ctx core.Context, database *datastore.Database, balance, name string) {
	t.Helper()
	require.NoError(t, datastore.Container.UserDataStore.SyncStructs(new(models.Account)))
	require.NoError(t, database.Exec(ctx, "INSERT INTO account ("+
		"account_id, uid, deleted, category, type, parent_account_id, name, display_order, icon, color, currency, balance, comment, hidden) "+
		"VALUES (1, 1, 0, 1, 1, 0, ?, 0, 1, 'FFFFFF', 'USD', ?, '', 0)", name, balance))
}

// writeCraftedBackup builds a backup archive whose database member is the
// provided SQLite bytes, at the standard file name inside the backup dir.
func writeCraftedBackup(t *testing.T, config *settings.Config, databaseBytes []byte) {
	t.Helper()
	backupDir, err := Backups.GetBackupDir()
	require.NoError(t, err)

	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	entry, err := writer.Create("database/" + filepath.Base(config.DatabaseConfig.DatabasePath))
	require.NoError(t, err)
	_, err = entry.Write(databaseBytes)
	require.NoError(t, err)
	require.NoError(t, writer.Close())

	require.NoError(t, os.WriteFile(filepath.Join(backupDir, "backup_20240101_000000.zip"), archive.Bytes(), 0600))
}

// sqliteDatabaseBytes creates a detached SQLite database with the supplied DDL
// and returns its on-disk bytes after a clean close.
func sqliteDatabaseBytes(t *testing.T, ddl string, insert string) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.db")
	conn, err := sql.Open("sqlite3", path)
	require.NoError(t, err)
	_, err = conn.Exec(ddl)
	require.NoError(t, err)
	if insert != "" {
		_, err = conn.Exec(insert)
		require.NoError(t, err)
	}
	require.NoError(t, conn.Close())
	bytesOut, err := os.ReadFile(path)
	require.NoError(t, err)
	return bytesOut
}

// The shared NOT NULL column subset of models.Account, used to build an older
// but legitimate schema. Nullable columns (extend and the timestamps) are
// omitted, matching a release before those columns existed.
const accountLegacyColumns = "account_id INTEGER PRIMARY KEY, uid INTEGER NOT NULL, deleted INTEGER NOT NULL, " +
	"category INTEGER NOT NULL, type INTEGER NOT NULL, parent_account_id INTEGER NOT NULL, " +
	"name VARCHAR(64) NOT NULL, display_order INTEGER NOT NULL, icon INTEGER NOT NULL, " +
	"color VARCHAR(6) NOT NULL, currency VARCHAR(3) NOT NULL, balance INTEGER NOT NULL, " +
	"comment VARCHAR(255) NOT NULL, hidden INTEGER NOT NULL"

// TestRestoreBackup_RefreshesStaleSchema restores a known older backup into a
// database at the current schema. The staged snapshot must be upgraded in
// place, so the restored live database has the old data on the current schema.
func TestRestoreBackup_RefreshesStaleSchema(t *testing.T) {
	dir := t.TempDir()
	config := &settings.Config{
		WorkingPath: dir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(dir, "data", "ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: filepath.Join(dir, "storage"),
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(config.DatabaseConfig.DatabasePath), 0750))
	require.NoError(t, os.MkdirAll(config.LocalFileSystemPath, 0750))

	previous := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.NoError(t, datastore.InitializeDataStore(config))
	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previous)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)

	// Live side is the current schema, not the legacy schema being restored.
	accountCreateCurrent(t, ctx, database, "1000", "current-cash")

	// A known older backup: the same table without the nullable columns.
	legacyDB := sqliteDatabaseBytes(t, "CREATE TABLE account ("+accountLegacyColumns+")",
		"INSERT INTO account (account_id, uid, deleted, category, type, parent_account_id, name, display_order, icon, color, currency, balance, comment, hidden) "+
			"VALUES (1, 1, 0, 1, 1, 0, 'old-cash', 0, 1, 'FFFFFF', 'USD', 500, '', 0)")
	writeCraftedBackup(t, config, legacyDB)

	require.NoError(t, Backups.RestoreBackup(ctx, "backup_20240101_000000.zip"))

	// The restored data is the older backup's data, on the current schema:
	// nullable columns that did not exist in the backup are present again.
	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).
		QueryString("SELECT name, balance, created_unix_time, updated_unix_time, deleted_unix_time FROM account WHERE account_id = ?", 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "old-cash", rows[0]["name"])
	require.Equal(t, "500", rows[0]["balance"])
}

// TestRestoreBackup_SchemaFailureLeavesLiveUntouched verifies that a snapshot
// whose schema cannot be upgraded is rejected before the live database is
// closed or replaced: the live data and attachments stay byte-for-byte intact,
// the pool remains open, and no journal or WAL sidecar is left behind.
func TestRestoreBackup_SchemaFailureLeavesLiveUntouched(t *testing.T) {
	dir := t.TempDir()
	config := &settings.Config{
		WorkingPath: dir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(dir, "data", "ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: filepath.Join(dir, "storage"),
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(config.DatabaseConfig.DatabasePath), 0750))
	require.NoError(t, os.MkdirAll(config.LocalFileSystemPath, 0750))

	previous := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.NoError(t, datastore.InitializeDataStore(config))
	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previous)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)
	accountCreateCurrent(t, ctx, database, "1000", "live-cash")

	attachment := filepath.Join(config.LocalFileSystemPath, "receipt.bin")
	require.NoError(t, os.WriteFile(attachment, []byte("original-attachment"), 0600))

	// A malformed snapshot: valid SQLite with the right table name but a
	// primary key that does not match the model, so the staged upgrade fails.
	badDB := sqliteDatabaseBytes(t, "CREATE TABLE account (id INTEGER PRIMARY KEY, balance TEXT NOT NULL)",
		"INSERT INTO account (id, balance) VALUES (1, 'backup-value')")
	writeCraftedBackup(t, config, badDB)

	err := Backups.RestoreBackup(ctx, "backup_20240101_000000.zip")
	require.Error(t, err)
	require.Contains(t, err.Error(), "backup schema validation failed")

	// No journal was created: there is nothing to recover.
	backupDir, err := Backups.GetBackupDir()
	require.NoError(t, err)
	require.False(t, hasPendingRestore(backupDir))

	// The restore staging directory was cleaned up after the early rejection.
	entries, err := os.ReadDir(backupDir)
	require.NoError(t, err)
	for _, entry := range entries {
		require.False(t,
			strings.HasPrefix(entry.Name(), ".restore-stage-") || strings.HasPrefix(entry.Name(), recoveryPrefix),
			"unexpected restore leftover %s", entry.Name())
	}

	// The live database stayed open and unchanged, and the attachment intact.
	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).
		QueryString("SELECT name, balance FROM account WHERE account_id = ?", 1)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "live-cash", rows[0]["name"])
	require.Equal(t, "1000", rows[0]["balance"])
	content, err := os.ReadFile(attachment)
	require.NoError(t, err)
	require.Equal(t, "original-attachment", string(content))
}
