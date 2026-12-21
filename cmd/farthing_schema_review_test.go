// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"archive/zip"
	"context"
	"database/sql"
	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/services"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

func TestMalformedFullSchemaRefusesBeforeCommit(t *testing.T) {
	root := t.TempDir()
	fixture := filepath.Join(root, "live")
	require.NoError(t, os.MkdirAll(filepath.Join(fixture, "data"), 0700))
	require.NoError(t, os.MkdirAll(filepath.Join(fixture, "storage"), 0700))
	cfg := &settings.Config{WorkingPath: fixture, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: filepath.Join(fixture, "data", "honey-ledger.db"), MaxIdleConnection: 1, MaxOpenConnection: 1}, LocalFileSystemPath: filepath.Join(fixture, "storage")}
	prior := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(cfg)
	require.NoError(t, datastore.InitializeDataStore(cfg))
	defer func() { require.NoError(t, datastore.Container.Close()); settings.SetCurrentConfig(prior) }()
	ctx := core.WrapCilContext(context.Background(), nil)
	require.NoError(t, updateAllDatabaseTablesStructure(ctx))
	db := datastore.Container.UserDataStore.Choose(0)
	tables, err := db.NewSession(ctx).QueryString("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
	require.NoError(t, err)
	require.Len(t, tables, 20)
	require.NoError(t, db.Exec(ctx, "INSERT INTO account (account_id,uid,deleted,category,type,parent_account_id,name,display_order,icon,color,currency,balance,comment,hidden) VALUES (1,1,0,1,1,0,'live-cash',0,1,'FFFFFF','USD',888888,'synthetic',0)"))
	attachment := filepath.Join(cfg.LocalFileSystemPath, "fixture.bin")
	require.NoError(t, os.WriteFile(attachment, []byte("LIVE"), 0600))
	backupDir, err := services.Backups.GetBackupDir()
	require.NoError(t, err)

	check := func(name, balance string, content []byte) {
		d := datastore.Container.UserDataStore.Choose(0)
		actual, err := d.NewSession(ctx).QueryString("SELECT name,balance FROM account WHERE account_id=1")
		require.NoError(t, err)
		require.Len(t, actual, 1)
		require.Equal(t, name, actual[0]["name"])
		require.Equal(t, balance, actual[0]["balance"])
		current, err := d.NewSession(ctx).QueryString("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
		require.NoError(t, err)
		require.Equal(t, tables, current)
		migrations, err := d.NewSession(ctx).QueryString("SELECT migration_id FROM schema_migration")
		require.NoError(t, err)
		require.Len(t, migrations, 1)
		require.Equal(t, "20261030_01_split_direction", migrations[0]["migration_id"])
		integrity, err := d.NewSession(ctx).QueryString("PRAGMA integrity_check")
		require.NoError(t, err)
		require.Len(t, integrity, 1)
		require.Equal(t, "ok", integrity[0]["integrity_check"])
		file, err := os.ReadFile(attachment)
		require.NoError(t, err)
		require.Equal(t, content, file)
	}

	for _, scenario := range []struct{ name, change string }{
		{"missing-key-column", "DROP TABLE account; CREATE TABLE account (id INTEGER PRIMARY KEY, balance TEXT NOT NULL); INSERT INTO account VALUES (1, 'corrupt')"},
		{"missing-primary-key", "ALTER TABLE account RENAME TO old_account; CREATE TABLE account AS SELECT * FROM old_account; DROP TABLE old_account"},
		{"invalid-integer-storage", "UPDATE account SET balance='not-an-integer' WHERE account_id=1"},
		{"fractional-integer-storage", "UPDATE account SET balance=1.25 WHERE account_id=1"},
		{"integer-narrowing", "UPDATE account SET display_order=2147483648 WHERE account_id=1"},
		{"unsigned-negative", "UPDATE account SET category=-1 WHERE account_id=1"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			snapshot := filepath.Join(t.TempDir(), "malformed.db")
			require.NoError(t, datastore.Container.UserDataStore.Choose(0).VacuumInto(ctx, snapshot))
			conn, err := sql.Open("sqlite3", snapshot)
			require.NoError(t, err)
			_, err = conn.Exec(scenario.change)
			require.NoError(t, err)
			require.NoError(t, conn.Close())
			data, err := os.ReadFile(snapshot)
			require.NoError(t, err)
			out, err := os.Create(filepath.Join(backupDir, "backup_20240101_000004.zip"))
			require.NoError(t, err)
			zw := zip.NewWriter(out)
			dbEntry, err := zw.Create("database/honey-ledger.db")
			require.NoError(t, err)
			_, err = dbEntry.Write(data)
			require.NoError(t, err)
			attEntry, err := zw.Create("storage/fixture.bin")
			require.NoError(t, err)
			_, err = attEntry.Write([]byte("MALFORMED REPLACEMENT"))
			require.NoError(t, err)
			require.NoError(t, zw.Close())
			require.NoError(t, out.Close())
			err = services.Backups.RestoreBackup(ctx, "backup_20240101_000004.zip")
			require.Error(t, err)
			require.Contains(t, err.Error(), "backup schema validation failed")
			check("live-cash", "888888", []byte("LIVE"))
			account, err := services.Accounts.GetAccountByAccountId(ctx, 1, 1)
			require.NoError(t, err)
			require.Equal(t, int64(888888), account.Balance)
		})
	}
}
