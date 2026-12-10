// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package api

import (
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

func TestFullBackupAuthorization(t *testing.T) {
	config := &settings.Config{
		WorkingPath:  t.TempDir(),
		EnableBackup: true,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
	}
	config.DatabaseConfig.DatabasePath = filepath.Join(config.WorkingPath, "test.db")
	previous := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.NoError(t, datastore.InitializeDataStore(config))
	t.Cleanup(func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previous)
	})
	require.NoError(t, datastore.Container.UserStore.SyncStructs(new(models.User)))
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	ctx := &core.WebContext{Context: c}
	ctx.SetTokenClaims(&core.UserTokenClaims{Uid: 1})
	require.Equal(t, errs.ErrBackupNotAllowed, Backups.authorizeFullBackup(ctx))
	db := datastore.Container.UserStore.Choose(0)
	_, err := db.NewSession(ctx).Insert(&models.User{Uid: 1, Username: "one", Email: "one@example.invalid"})
	require.NoError(t, err)
	require.Nil(t, Backups.authorizeFullBackup(ctx))
	config.EnableBackup = false
	require.Equal(t, errs.ErrBackupNotAllowed, Backups.authorizeFullBackup(ctx))
	_, errAPI := Backups.BackupListHandler(ctx)
	require.Equal(t, errs.ErrBackupNotAllowed, errAPI)
	_, _, errAPI = Backups.BackupDownloadHandler(ctx)
	require.Equal(t, errs.ErrBackupNotAllowed, errAPI)
	_, errAPI = Backups.BackupCreateHandler(ctx)
	require.Equal(t, errs.ErrBackupNotAllowed, errAPI)
	_, errAPI = Backups.BackupRestoreHandler(ctx)
	require.Equal(t, errs.ErrBackupNotAllowed, errAPI)
	_, errAPI = Backups.BackupDeleteHandler(ctx)
	require.Equal(t, errs.ErrBackupNotAllowed, errAPI)
	config.EnableBackup = true
	config.EnableUserRegister = true
	require.Equal(t, errs.ErrBackupNotAllowed, Backups.authorizeFullBackup(ctx))
	config.EnableUserRegister = false
	_, err = db.NewSession(ctx).Insert(&models.User{Uid: 2, Username: "two", Email: "two@example.invalid", Deleted: true})
	require.NoError(t, err)
	require.Equal(t, errs.ErrBackupNotAllowed, Backups.authorizeFullBackup(ctx))
}
