// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package datastore

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

func TestSQLiteProcessLock(t *testing.T) {
	configFor := func(path string) *settings.Config {
		return &settings.Config{DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType: settings.Sqlite3DbType, DatabasePath: path}}
	}
	if path := os.Getenv("HB_TEST_SQLITE_LOCK_PATH"); path != "" {
		handle, err := AcquireSQLiteProcessLock(configFor(path))
		if err != nil {
			os.Exit(84)
		}
		_ = handle.Close()
		os.Exit(0)
	}
	path := filepath.Join(t.TempDir(), "ledger.db")
	handle, err := AcquireSQLiteProcessLock(configFor(path))
	if err != nil {
		t.Fatal(err)
	}
	defer handle.Close()
	child := func() error {
		cmd := exec.Command(os.Args[0], "-test.run=^TestSQLiteProcessLock$")
		cmd.Env = append(os.Environ(), "HB_TEST_SQLITE_LOCK_PATH="+path)
		return cmd.Run()
	}
	if err := child(); err == nil {
		t.Fatal("second process acquired active lock")
	} else if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 84 {
		t.Fatal(err)
	}
	if err := handle.Close(); err != nil {
		t.Fatal(err)
	}
	if err := child(); err != nil {
		t.Fatalf("lock was not released: %v", err)
	}
}
