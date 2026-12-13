// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package datastore

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

// AcquireSQLiteProcessLock excludes other Ledger processes for the lifetime of
// the returned handle. The lock file is never unlinked; the OS releases the
// lock even after an abnormal exit. External SQLite tools are not covered.
func AcquireSQLiteProcessLock(config *settings.Config) (*os.File, error) {
	if config.DatabaseConfig == nil || config.DatabaseConfig.DatabaseType != settings.Sqlite3DbType {
		return nil, nil
	}
	if config.DatabaseConfig.DatabasePath == "" {
		return nil, fmt.Errorf("SQLite database path is empty")
	}
	path, err := filepath.Abs(config.DatabaseConfig.DatabasePath)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0750); err != nil {
		return nil, err
	}
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, err
	}
	path = filepath.Join(dir, filepath.Base(path))
	if info, err := os.Lstat(path); err == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("SQLite database is not a regular file")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	lockPath := path + ".ledger-lock"
	if info, err := os.Lstat(lockPath); err == nil {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unsafe SQLite lock path")
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := trySQLiteLock(file); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("another Ledger process may be using this database: %w", err)
	}
	return file, nil
}
