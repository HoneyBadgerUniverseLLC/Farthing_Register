// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later
package services

import (
	"database/sql"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/stretchr/testify/require"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestRestoreLifecycleSQLiteCrash(t *testing.T) {
	if root := os.Getenv("HB_QA_SQLITE_CRASH_ROOT"); root != "" {
		db := filepath.Join(root, "ledger.db")
		entries := []stagedRestoreFile{{staged: filepath.Join(root, "new-receipt"), destination: filepath.Join(root, "storage", "receipt")}, {staged: filepath.Join(root, "new-extra"), destination: filepath.Join(root, "storage", "extra")}, {staged: filepath.Join(root, "new.db"), destination: db}}
		err := applyStagedRestore(entries, filepath.Join(root, "backups"), func(src io.Reader, dst string, validate func(*os.File) error) error {
			if err := atomicReplaceFile(src, dst, validate); err != nil {
				return err
			}
			if dst == db {
				os.Exit(84)
			}
			return nil
		})
		t.Fatalf("expected interruption: %v", err)
	}
	root := t.TempDir()
	storage := filepath.Join(root, "storage")
	backup := filepath.Join(root, "backups")
	require.NoError(t, os.Mkdir(storage, 0700))
	require.NoError(t, os.Mkdir(backup, 0700))
	db := filepath.Join(root, "ledger.db")
	for path, value := range map[string]string{db: "original", filepath.Join(root, "new.db"): "replacement"} {
		conn, e := sql.Open("sqlite3", path)
		require.NoError(t, e)
		_, e = conn.Exec("CREATE TABLE ledger(id INTEGER PRIMARY KEY, value TEXT); INSERT INTO ledger VALUES (1, ?)", value)
		require.NoError(t, e)
		require.NoError(t, conn.Close())
	}
	for n, v := range map[string]string{"storage/receipt": "old receipt", "new-receipt": "new receipt", "new-extra": "new object"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, filepath.FromSlash(n)), []byte(v), 0600))
	}
	original, e := os.ReadFile(db)
	require.NoError(t, e)
	child := exec.Command(os.Args[0], "-test.run=^TestRestoreLifecycleSQLiteCrash$")
	child.Env = append(os.Environ(), "HB_QA_SQLITE_CRASH_ROOT="+root)
	out, e := child.CombinedOutput()
	exit, ok := e.(*exec.ExitError)
	require.True(t, ok, "child: %v %s", e, out)
	require.Equal(t, 84, exit.ExitCode())
	require.True(t, hasPendingRestore(backup))
	cfg := &settings.Config{WorkingPath: root, LocalFileSystemPath: storage, DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: db}}
	require.NoError(t, RecoverInterruptedRestore(cfg))
	require.NoError(t, RecoverInterruptedRestore(cfg))
	require.False(t, hasPendingRestore(backup))
	actual, e := os.ReadFile(db)
	require.NoError(t, e)
	require.Equal(t, original, actual)
	receipt, e := os.ReadFile(filepath.Join(storage, "receipt"))
	require.NoError(t, e)
	require.Equal(t, "old receipt", string(receipt))
	_, e = os.Stat(filepath.Join(storage, "extra"))
	require.True(t, os.IsNotExist(e))
	conn, e := sql.Open("sqlite3", db)
	require.NoError(t, e)
	defer conn.Close()
	var integrity, value string
	require.NoError(t, conn.QueryRow("PRAGMA integrity_check").Scan(&integrity))
	require.Equal(t, "ok", integrity)
	require.NoError(t, conn.QueryRow("SELECT value FROM ledger WHERE id=1").Scan(&value))
	require.Equal(t, "original", value)
}
