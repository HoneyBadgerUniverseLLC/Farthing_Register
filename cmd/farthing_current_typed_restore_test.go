// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package cmd

import (
	"context"
	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/services"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

func TestCurrentTypedRestorePositive(t *testing.T) {
	fixture := filepath.Join(t.TempDir(), "live")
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
	balances := []int64{-99999999999, 0, 99999999999}
	for i, b := range balances {
		require.NoError(t, db.Exec(ctx, "INSERT INTO account (account_id,uid,deleted,category,type,parent_account_id,name,display_order,icon,color,currency,balance,comment,hidden) VALUES (?,1,0,1,1,0,?,?,1,'FFFFFF','USD',?,'synthetic',0)", i+1, "QA 金額", i, b))
	}
	require.NoError(t, db.Exec(ctx, "INSERT INTO \"transaction\" (transaction_id,uid,deleted,type,category_id,account_id,transaction_time,timezone_utc_offset,amount,related_id,related_account_id,related_account_amount,hide_amount,comment) VALUES (10,1,0,3,1,1,1797800000000,-360,123456789,0,0,0,0,'Synthetic café')"))
	require.NoError(t, db.Exec(ctx, "INSERT INTO transaction_split (split_id,uid,transaction_id,person_name,currency,amount,direction,created_unix_time) VALUES (11,1,10,'QA persona','USD',1234,2,1797800000)"))
	path := filepath.Join(cfg.LocalFileSystemPath, "receipt-金額.bin")
	data := []byte{0, 1, 255, 128, 32, 10, 65}
	require.NoError(t, os.WriteFile(path, data, 0600))
	check := func() {
		for i, b := range balances {
			a, e := services.Accounts.GetAccountByAccountId(ctx, 1, int64(i+1))
			require.NoError(t, e)
			require.Equal(t, b, a.Balance)
			require.Equal(t, "QA 金額", a.Name)
			require.Equal(t, int32(i), a.DisplayOrder)
		}
		tx, e := services.Transactions.GetTransactionByTransactionId(ctx, 1, 10)
		require.NoError(t, e)
		require.Equal(t, int64(123456789), tx.Amount)
		require.Equal(t, int16(-360), tx.TimezoneUtcOffset)
		require.Equal(t, "Synthetic café", tx.Comment)
		require.Equal(t, models.TRANSACTION_DB_TYPE_EXPENSE, tx.Type)
		splits, e := services.TransactionSplits.GetTransactionSplits(ctx, 1, 10)
		require.NoError(t, e)
		require.Equal(t, models.SPLIT_DIRECTION_I_OWE_THEM, splits.Direction)
		require.Len(t, splits.Splits, 1)
		require.Equal(t, int64(1234), splits.Splits[0].Amount)
		require.Equal(t, "USD", splits.Splits[0].Currency)
		d := datastore.Container.UserDataStore.Choose(0)
		actual, e := d.NewSession(ctx).QueryString("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name")
		require.NoError(t, e)
		require.Equal(t, tables, actual)
		integrity, e := d.NewSession(ctx).QueryString("PRAGMA integrity_check")
		require.NoError(t, e)
		require.Len(t, integrity, 1)
		require.Equal(t, "ok", integrity[0]["integrity_check"])
		value, e := os.ReadFile(path)
		require.NoError(t, e)
		require.Equal(t, data, value)
	}
	check()
	backup, err := services.Backups.CreateBackup(ctx)
	require.NoError(t, err)
	require.NotNil(t, backup)
	require.NoError(t, db.Exec(ctx, "UPDATE account SET balance=42"))
	require.NoError(t, db.Exec(ctx, "UPDATE \"transaction\" SET amount=42"))
	require.NoError(t, db.Exec(ctx, "DELETE FROM transaction_split"))
	require.NoError(t, os.WriteFile(path, []byte("changed"), 0600))
	require.NoError(t, services.Backups.RestoreBackup(ctx, backup.FileName))
	check()
	t.Log("Current actual CreateBackup/RestoreBackup; 20-table current startup schema, negative/zero/positive balances, Unicode fields, signed offset, typed transaction/split and binary Unicode-path attachment intact")
}
