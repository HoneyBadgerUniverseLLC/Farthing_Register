// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
	"github.com/James-HoneyBadger/honey-ledger/pkg/utils"
)

func TestIsPathWithinDirectory(t *testing.T) {
	baseDir := filepath.Join(string(filepath.Separator), "data", "storage")

	assert.True(t, isPathWithinDirectory(baseDir, filepath.Join(baseDir, "avatars", "1.png")))
	assert.False(t, isPathWithinDirectory(baseDir, filepath.Join(string(filepath.Separator), "data", "storage2", "1.png")))
	assert.False(t, isPathWithinDirectory(baseDir, filepath.Join(baseDir, "..", "secret")))
	assert.False(t, isPathWithinDirectory(baseDir, baseDir))
}

func TestResolveBackupPath_RejectsTraversal(t *testing.T) {
	_, err := resolveBackupPath(filepath.Join(string(filepath.Separator), "data", "backups"), ".."+string(filepath.Separator)+"backup_20240101_000000.zip")

	assert.Error(t, err)
}

func TestResolveBackupPath_AcceptsValidName(t *testing.T) {
	backupDir := filepath.Join(string(filepath.Separator), "data", "backups")
	actual, err := resolveBackupPath(backupDir, "backup_20240101_000000.zip")

	assert.Nil(t, err)
	assert.Equal(t, filepath.Join(backupDir, "backup_20240101_000000.zip"), actual)
}

func TestCreateAndRestoreBackup_SQLite(t *testing.T) {
	workingDir := t.TempDir()
	databaseDir := filepath.Join(workingDir, "data")
	storageDir := filepath.Join(workingDir, "storage")

	assert.Nil(t, os.MkdirAll(databaseDir, 0750))
	assert.Nil(t, os.MkdirAll(storageDir, 0750))

	config := &settings.Config{
		WorkingPath: workingDir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(databaseDir, "honey-ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: storageDir,
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	assert.Nil(t, datastore.InitializeDataStore(config))

	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)

	assert.Nil(t, database.Exec(ctx, "CREATE TABLE backup_test (id INTEGER PRIMARY KEY, value TEXT NOT NULL)"))
	assert.Nil(t, database.Exec(ctx, "INSERT INTO backup_test (id, value) VALUES (1, 'before')"))

	storageFilePath := filepath.Join(storageDir, "sample.txt")
	assert.Nil(t, os.WriteFile(storageFilePath, []byte("payload"), 0600))

	backup, err := Backups.CreateBackup(ctx)
	assert.Nil(t, err)
	assert.NotNil(t, backup)

	assert.Nil(t, database.Exec(ctx, "UPDATE backup_test SET value = 'after' WHERE id = 1"))
	assert.Nil(t, os.WriteFile(storageFilePath, []byte("changed"), 0600))

	assert.Nil(t, Backups.RestoreBackup(ctx, backup.FileName))

	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).QueryString("SELECT value FROM backup_test WHERE id = ?", 1)
	assert.Nil(t, err)
	assert.Len(t, rows, 1)
	assert.Equal(t, "before", rows[0]["value"])

	restoredStorageContent, err := os.ReadFile(storageFilePath)
	assert.Nil(t, err)
	assert.Equal(t, "payload", string(restoredStorageContent))
}

// TestRestoreBackup_CorruptDatabaseLeavesLiveDatabaseIntact restores an archive
// whose database entry is not a SQLite file and verifies the live database is
// untouched and still usable.
func TestRestoreBackup_CorruptDatabaseLeavesLiveDatabaseIntact(t *testing.T) {
	workingDir := t.TempDir()
	databaseDir := filepath.Join(workingDir, "data")

	assert.Nil(t, os.MkdirAll(databaseDir, 0750))

	databasePath := filepath.Join(databaseDir, "honey-ledger.db")
	config := &settings.Config{
		WorkingPath: workingDir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      databasePath,
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	assert.Nil(t, datastore.InitializeDataStore(config))

	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	}()

	ctx := core.NewNullContext()
	assert.Nil(t, datastore.Container.UserDataStore.Choose(0).Exec(ctx, "CREATE TABLE backup_test (id INTEGER PRIMARY KEY)"))

	backupPath := filepath.Join(workingDir, "backups", "backup_20240101_000000.zip")
	assert.Nil(t, os.MkdirAll(filepath.Dir(backupPath), 0750))

	archive, err := os.Create(backupPath)
	assert.Nil(t, err)

	zipWriter := zip.NewWriter(archive)
	databaseEntry, err := zipWriter.Create("database/honey-ledger.db")
	assert.Nil(t, err)
	_, err = databaseEntry.Write([]byte("this is not a sqlite database"))
	assert.Nil(t, err)
	assert.Nil(t, zipWriter.Close())
	assert.Nil(t, archive.Close())

	before, err := os.ReadFile(databasePath)
	assert.Nil(t, err)
	assert.True(t, bytes.HasPrefix(before, sqliteFileHeader))

	err = Backups.RestoreBackup(ctx, "backup_20240101_000000.zip")
	assert.Error(t, err)

	after, err := os.ReadFile(databasePath)
	assert.Nil(t, err)
	assert.True(t, bytes.HasPrefix(after, sqliteFileHeader), "the live database keeps its SQLite header after a failed restore")

	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).QueryString("SELECT name FROM sqlite_master WHERE type='table' AND name='backup_test'")
	assert.Nil(t, err)
	assert.Len(t, rows, 1, "the live database stays usable after a failed restore")
}

func TestAtomicReplaceFile(t *testing.T) {
	workingDir := t.TempDir()
	destPath := filepath.Join(workingDir, "target.db")
	assert.Nil(t, os.WriteFile(destPath, []byte("original"), 0600))

	validate := func(file *os.File) error {
		header := make([]byte, len(sqliteFileHeader))

		if _, err := file.ReadAt(header, 0); err != nil {
			return err
		}

		if !bytes.Equal(header, sqliteFileHeader) {
			return fmt.Errorf("not a sqlite file")
		}

		return nil
	}

	err := atomicReplaceFile(strings.NewReader("corrupt"), destPath, validate)
	assert.Error(t, err)

	content, err := os.ReadFile(destPath)
	assert.Nil(t, err)
	assert.Equal(t, "original", string(content), "a rejected replacement must leave the file untouched")

	valid := append(append([]byte{}, sqliteFileHeader...), []byte("payload")...)
	assert.Nil(t, atomicReplaceFile(bytes.NewReader(valid), destPath, validate))

	content, err = os.ReadFile(destPath)
	assert.Nil(t, err)
	assert.Equal(t, valid, content)

	entries, err := os.ReadDir(workingDir)
	assert.Nil(t, err)
	assert.Len(t, entries, 1, "no temporary or backup files are left behind")

	info, err := os.Stat(destPath)
	assert.Nil(t, err)

	if runtime.GOOS != "windows" {
		// Windows has no POSIX permission bits; the mode it reports carries
		// only the read-only bit, so the private-permission guarantee is
		// checked where the bits exist.
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm(), "restored files keep private permissions")
	}
}

func TestStageBackupRestoreRejectsMalformedArchives(t *testing.T) {
	root := t.TempDir()
	databasePath := filepath.Join(root, "live.db")
	storagePath := filepath.Join(root, "storage")
	assert.NoError(t, os.Mkdir(storagePath, 0700))
	assert.NoError(t, os.WriteFile(databasePath, []byte("live ledger"), 0600))
	dbPath := filepath.Join(root, "snapshot.db")
	db, err := sql.Open("sqlite3", dbPath)
	if !assert.NoError(t, err) {
		return
	}
	_, err = db.Exec("CREATE TABLE ledger (id INTEGER PRIMARY KEY)")
	assert.NoError(t, err)
	assert.NoError(t, db.Close())
	valid, err := os.ReadFile(dbPath)
	assert.NoError(t, err)
	type member struct {
		name string
		data []byte
	}
	for _, tc := range []struct {
		name    string
		members []member
	}{
		{"header-only", []member{{"database/live.db", append(append([]byte{}, sqliteFileHeader...), []byte("junk")...)}}},
		{"wrong-schema", []member{{"database/live.db", valid}}},
		{"duplicate", []member{{"database/live.db", valid}, {"database/live.db", valid}}},
		{"traversal", []member{{"database/live.db", valid}, {"storage/../outside", []byte("bad")}}},
		{"unexpected", []member{{"database/live.db", valid}, {"other", []byte("bad")}}},
		{"file-directory-collision", []member{{"database/live.db", valid}, {"storage/file/child", []byte("one")}, {"storage/file", []byte("two")}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var archive bytes.Buffer
			writer := zip.NewWriter(&archive)
			for _, m := range tc.members {
				entry, err := writer.Create(m.name)
				if !assert.NoError(t, err) {
					return
				}
				_, err = entry.Write(m.data)
				assert.NoError(t, err)
			}
			assert.NoError(t, writer.Close())
			reader, err := zip.NewReader(bytes.NewReader(archive.Bytes()), int64(archive.Len()))
			if !assert.NoError(t, err) {
				return
			}
			required := []string{"ledger"}
			if tc.name == "wrong-schema" {
				required = []string{"required_table"}
			}
			_, err = stageBackupRestore(reader, t.TempDir(), databasePath, storagePath, required)
			assert.Error(t, err)
			content, err := os.ReadFile(databasePath)
			assert.NoError(t, err)
			assert.Equal(t, "live ledger", string(content))
		})
	}
}

func TestBackupRejectsStorageSymlink(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "private.txt")
	assert.NoError(t, os.WriteFile(outside, []byte("private"), 0600))
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	var archive bytes.Buffer
	writer := zip.NewWriter(&archive)
	assert.Error(t, addDirectoryToZip(writer, root, "storage"))
	assert.NoError(t, writer.Close())
	assert.Error(t, checkRestoreStoragePath(root, filepath.Join(root, "link")))
}

func TestPublishBackupFileNeverOverwrites(t *testing.T) {
	root := t.TempDir()
	stage := filepath.Join(root, ".backup-stage-test")
	assert.NoError(t, os.WriteFile(stage, []byte("complete"), 0600))
	manual, first, err := publishBackupFile(root, stage, false)
	assert.NoError(t, err)
	assert.False(t, IsAutomaticBackupName(manual))
	second, _, err := publishBackupFile(root, stage, false)
	assert.NoError(t, err)
	assert.NotEqual(t, manual, second)
	auto, _, err := publishBackupFile(root, stage, true)
	assert.NoError(t, err)
	assert.True(t, IsAutomaticBackupName(auto))
	assert.False(t, IsAutomaticBackupName("backup_20240101_000000.zip"))
	assert.False(t, IsAutomaticBackupName("auto_backup_invalid.zip"))
	data, err := os.ReadFile(first)
	assert.NoError(t, err)
	assert.Equal(t, "complete", string(data))
}

func TestApplyStagedRestoreRollsBackEarlierFiles(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "first")
	created := filepath.Join(dir, "new")
	database := filepath.Join(dir, "database")
	assert.NoError(t, os.WriteFile(first, []byte("first-original"), 0600))
	assert.NoError(t, os.WriteFile(database, []byte("database-original"), 0600))
	var entries []stagedRestoreFile
	for i, destination := range []string{first, created, database} {
		staged := filepath.Join(dir, fmt.Sprintf("stage-%d", i))
		assert.NoError(t, os.WriteFile(staged, []byte("replacement"), 0600))
		entries = append(entries, stagedRestoreFile{staged: staged, destination: destination})
	}
	err := applyStagedRestore(entries, dir, func(src io.Reader, dst string, validate func(*os.File) error) error {
		if dst == database {
			// Simulate a replacement that changes the destination then fails.
			assert.NoError(t, os.WriteFile(dst, []byte("partial"), 0600))
			return fmt.Errorf("injected write failure")
		}
		return atomicReplaceFile(src, dst, validate)
	})
	assert.ErrorContains(t, err, "injected write failure")
	for path, expected := range map[string]string{first: "first-original", database: "database-original"} {
		content, err := os.ReadFile(path)
		assert.NoError(t, err)
		assert.Equal(t, expected, string(content))
	}
	_, err = os.Stat(created)
	assert.True(t, os.IsNotExist(err))
	recovery, err := filepath.Glob(filepath.Join(dir, ".restore-recovery-*"))
	assert.NoError(t, err)
	assert.Empty(t, recovery)
}

func TestApplyStagedRestoreRetainsRecoveryOnRollbackFailure(t *testing.T) {
	dir := t.TempDir()
	destination := filepath.Join(dir, "live", "original")
	assert.NoError(t, os.Mkdir(filepath.Dir(destination), 0700))
	staged := filepath.Join(dir, "replacement")
	assert.NoError(t, os.WriteFile(destination, []byte("original data"), 0600))
	assert.NoError(t, os.WriteFile(staged, []byte("replacement data"), 0600))
	err := applyStagedRestore([]stagedRestoreFile{{staged: staged, destination: destination}}, dir,
		func(src io.Reader, dst string, validate func(*os.File) error) error {
			assert.NoError(t, os.Remove(dst))
			assert.NoError(t, os.Remove(filepath.Dir(dst)))
			assert.NoError(t, os.WriteFile(filepath.Dir(dst), []byte("obstruction"), 0600))
			return fmt.Errorf("injected destination obstruction")
		})
	assert.ErrorContains(t, err, "rollback incomplete")
	recovery, err := filepath.Glob(filepath.Join(dir, ".restore-recovery-*", "original-0"))
	assert.NoError(t, err)
	if assert.Len(t, recovery, 1) {
		content, err := os.ReadFile(recovery[0])
		assert.NoError(t, err)
		assert.Equal(t, "original data", string(content))
	}
}

// TestRestoreWithCorruptedArchive tests a specific case where an archive
// contains a corrupted database that would cause the restore to fail
// but still leave the original database intact.
func TestRestoreWithCorruptedArchive(t *testing.T) {
	dir := t.TempDir()
	databaseDir := filepath.Join(dir, "data")
	storageDir := filepath.Join(dir, "storage")

	require.Nil(t, os.MkdirAll(databaseDir, 0750))
	require.Nil(t, os.MkdirAll(storageDir, 0750))

	config := &settings.Config{
		WorkingPath: dir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(databaseDir, "honey-ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: storageDir,
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.Nil(t, datastore.InitializeDataStore(config))

	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)

	// Create some initial data
	require.Nil(t, database.Exec(ctx, "CREATE TABLE test_table (id INTEGER PRIMARY KEY, value TEXT NOT NULL)"))
	require.Nil(t, database.Exec(ctx, "INSERT INTO test_table (id, value) VALUES (1, 'initial')"))

	// Create a backup with valid content first
	backup, err := Backups.CreateBackup(ctx)
	require.Nil(t, err)
	require.NotNil(t, backup)

	// Now corrupt the backup by modifying its database entry to contain invalid data
	backupDir, err := Backups.GetBackupDir()
	require.NoError(t, err)
	backupPath := filepath.Join(backupDir, backup.FileName)

	// Read the original backup
	originalBackupContent, err := os.ReadFile(backupPath)
	require.NoError(t, err)

	// Create a new backup with corrupted database content (not a valid SQLite file)
	corruptedArchive := &bytes.Buffer{}
	reader, err := zip.NewReader(bytes.NewReader(originalBackupContent), int64(len(originalBackupContent)))
	require.NoError(t, err)

	writer := zip.NewWriter(corruptedArchive)

	for _, file := range reader.File {
		if strings.HasPrefix(file.Name, "database/") {
			// Write corrupted database content instead of valid SQLite data
			entry, err := writer.Create(file.Name)
			require.NoError(t, err)
			_, err = entry.Write([]byte("this is not a sqlite database"))
			require.NoError(t, err)
		} else {
			// Copy other files as they are
			src, err := file.Open()
			require.NoError(t, err)
			entry, err := writer.Create(file.Name)
			require.NoError(t, err)
			_, err = io.Copy(entry, src)
			require.NoError(t, err)
			src.Close()
		}
	}

	require.NoError(t, writer.Close())

	// Write corrupted backup back to file
	err = os.WriteFile(backupPath, corruptedArchive.Bytes(), 0644)
	require.NoError(t, err)

	// Try to restore the corrupted backup - this should fail but leave original database intact
	err = Backups.RestoreBackup(ctx, backup.FileName)
	require.Error(t, err)

	// Verify that the original database is still intact and usable
	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).QueryString("SELECT value FROM test_table WHERE id = ?", 1)
	require.Nil(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, "initial", rows[0]["value"])
}

// TestRestoreBackup_RejectsPendingJournal verifies that a pending journal blocks another restore.
func TestRestoreBackup_RejectsPendingJournal(t *testing.T) {
	dir := t.TempDir()
	databaseDir := filepath.Join(dir, "data")
	storageDir := filepath.Join(dir, "storage")

	require.Nil(t, os.MkdirAll(databaseDir, 0750))
	require.Nil(t, os.MkdirAll(storageDir, 0750))

	config := &settings.Config{
		WorkingPath: dir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(databaseDir, "honey-ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: storageDir,
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.Nil(t, datastore.InitializeDataStore(config))

	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)

	// Create some initial data
	require.Nil(t, database.Exec(ctx, "CREATE TABLE test_table (id INTEGER PRIMARY KEY, value TEXT NOT NULL)"))
	require.Nil(t, database.Exec(ctx, "INSERT INTO test_table (id, value) VALUES (1, 'initial')"))

	// Create a backup with valid content first
	backup, err := Backups.CreateBackup(ctx)
	require.Nil(t, err)
	require.NotNil(t, backup)

	// Create a pending recovery directory before attempting another restore.
	backupDir, err := Backups.GetBackupDir()
	require.NoError(t, err)

	// Create a fake recovery directory that looks like an incomplete restore
	recoveryDir := filepath.Join(backupDir, ".restore-recovery-test")
	require.NoError(t, os.MkdirAll(recoveryDir, 0750))

	// Create a fake journal file
	journalContent, err := json.Marshal(restoreJournal{Version: 1, Originals: []restoreOriginal{{Destination: filepath.Join(databaseDir, "honey-ledger.db"), Existed: true, SHA256: strings.Repeat("0", 64)}}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(recoveryDir, journalName), journalContent, 0600))

	// Try to restore - this should detect the pending restore and fail appropriately
	err = Backups.RestoreBackup(ctx, backup.FileName)
	require.Error(t, err)
	require.Contains(t, err.Error(), "previous restore requires recovery")
}

func TestRestoreCrashRecovery(t *testing.T) {
	if dir := os.Getenv("HB_TEST_RESTORE_CRASH_DIR"); dir != "" {
		db := filepath.Join(dir, "ledger.db")
		storage := filepath.Join(dir, "storage", "receipt")
		entries := []stagedRestoreFile{
			{staged: filepath.Join(dir, "new-receipt"), destination: storage},
			{staged: filepath.Join(dir, "new-db"), destination: db},
		}
		err := applyStagedRestore(entries, filepath.Join(dir, "backups"),
			func(src io.Reader, dst string, validate func(*os.File) error) error {
				if err := atomicReplaceFile(src, dst, validate); err != nil {
					return err
				}
				if dst == storage {
					os.Exit(83)
				}
				return nil
			})
		t.Fatalf("expected interruption, got %v", err)
	}
	dir := t.TempDir()
	storage := filepath.Join(dir, "storage")
	backup := filepath.Join(dir, "backups")
	assert.NoError(t, os.Mkdir(storage, 0700))
	assert.NoError(t, os.Mkdir(backup, 0700))
	for name, data := range map[string]string{"ledger.db": "old database", "storage/receipt": "old receipt", "new-receipt": "new receipt", "new-db": "new database"} {
		assert.NoError(t, os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(data), 0600))
	}
	child := exec.Command(os.Args[0], "-test.run=^TestRestoreCrashRecovery$")
	child.Env = append(os.Environ(), "HB_TEST_RESTORE_CRASH_DIR="+dir)
	output, err := child.CombinedOutput()
	if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 83 {
		t.Fatalf("child did not terminate at injection point: %v %s", err, output)
	}
	assert.True(t, hasPendingRestore(backup))
	content, err := os.ReadFile(filepath.Join(storage, "receipt"))
	assert.NoError(t, err)
	assert.Equal(t, "new receipt", string(content))
	config := &settings.Config{WorkingPath: dir, LocalFileSystemPath: storage,
		DatabaseConfig: &settings.DatabaseConfig{DatabaseType: settings.Sqlite3DbType, DatabasePath: filepath.Join(dir, "ledger.db")}}
	assert.NoError(t, RecoverInterruptedRestore(config))
	assert.NoError(t, RecoverInterruptedRestore(config))
	assert.False(t, hasPendingRestore(backup))
	for name, expected := range map[string]string{"ledger.db": "old database", "storage/receipt": "old receipt"} {
		content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
		assert.NoError(t, err)
		assert.Equal(t, expected, string(content))
	}
}

// TestRestoreBackup_PreservesExactBalancesAndAttachments verifies that a
// restore reproduces ledger amounts and storage files byte-for-byte, so a
// backup is a faithful snapshot of financial data and attachments rather than
// an approximation.
func TestRestoreBackup_PreservesExactBalancesAndAttachments(t *testing.T) {
	workingDir := t.TempDir()
	databaseDir := filepath.Join(workingDir, "data")
	storageDir := filepath.Join(workingDir, "storage")

	require.Nil(t, os.MkdirAll(databaseDir, 0750))
	require.Nil(t, os.MkdirAll(storageDir, 0750))

	config := &settings.Config{
		WorkingPath: workingDir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(databaseDir, "honey-ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: storageDir,
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.Nil(t, datastore.InitializeDataStore(config))

	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)

	require.Nil(t, database.Exec(ctx, "CREATE TABLE qa_balance_account (id INTEGER PRIMARY KEY, balance TEXT NOT NULL)"))
	amounts := map[int64]string{
		1: "1234.5678",
		2: "0.0001",
		3: "-98765.4321",
	}
	for id, balance := range amounts {
		require.Nil(t, database.Exec(ctx, "INSERT INTO qa_balance_account (id, balance) VALUES (?, ?)", id, balance))
	}

	attachments := map[string][]byte{
		"avatar.png":    append([]byte{0x89, 'P', 'N', 'G'}, []byte("\x00\x01\x02binary\xffpayload")...),
		"scan.pdf":      []byte("%PDF-1.4 synthetic attachment bytes"),
		"notes-日本語.txt": []byte("ledger attachment with non-ASCII content — 日本語"),
	}
	for name, data := range attachments {
		require.Nil(t, os.WriteFile(filepath.Join(storageDir, name), data, 0600))
	}

	backup, err := Backups.CreateBackup(ctx)
	require.NoError(t, err)
	require.NotNil(t, backup)

	// Mutate every backed-up balance and attachment, then add an unrelated
	// file to verify that restore preserves storage absent from the archive.
	require.Nil(t, database.Exec(ctx, "UPDATE qa_balance_account SET balance = '9999.0000' WHERE id = 1"))
	require.Nil(t, database.Exec(ctx, "UPDATE qa_balance_account SET balance = '0' WHERE id = 2"))
	require.Nil(t, database.Exec(ctx, "UPDATE qa_balance_account SET balance = '16' WHERE id = 3"))
	require.Nil(t, os.WriteFile(filepath.Join(storageDir, "avatar.png"), []byte("tampered"), 0600))
	require.Nil(t, os.Remove(filepath.Join(storageDir, "scan.pdf")))
	require.NoError(t, os.WriteFile(filepath.Join(storageDir, "notes-日本語.txt"), []byte("changed"), 0600))
	require.Nil(t, os.WriteFile(filepath.Join(storageDir, "extra.txt"), []byte("not in backup"), 0600))

	require.Nil(t, Backups.RestoreBackup(ctx, backup.FileName))

	for id, expected := range amounts {
		rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).QueryString("SELECT balance FROM qa_balance_account WHERE id = ?", id)
		require.Nil(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, expected, rows[0]["balance"])
	}
	for name, expected := range attachments {
		actual, err := os.ReadFile(filepath.Join(storageDir, name))
		require.Nil(t, err)
		require.Equal(t, expected, actual)
	}
	// Restore replaces backed-up files without pruning unrelated storage.
	content, err := os.ReadFile(filepath.Join(storageDir, "extra.txt"))
	require.NoError(t, err)
	require.Equal(t, "not in backup", string(content))
}

// TestRestoreBackup_PreservesEncryptedSecretCiphertext verifies that a backup
// archive carries encrypted-at-rest secrets byte-for-byte: a restore must not
// mangle the ciphertext, which still decrypts under the original key and fails
// under a different key (the documented cross-key limitation).
func TestRestoreBackup_PreservesEncryptedSecretCiphertext(t *testing.T) {
	workingDir := t.TempDir()
	databaseDir := filepath.Join(workingDir, "data")
	storageDir := filepath.Join(workingDir, "storage")

	require.Nil(t, os.MkdirAll(databaseDir, 0750))
	require.Nil(t, os.MkdirAll(storageDir, 0750))

	config := &settings.Config{
		WorkingPath: workingDir,
		DatabaseConfig: &settings.DatabaseConfig{
			DatabaseType:      settings.Sqlite3DbType,
			DatabasePath:      filepath.Join(databaseDir, "honey-ledger.db"),
			MaxIdleConnection: 1,
			MaxOpenConnection: 1,
		},
		LocalFileSystemPath: storageDir,
	}

	previousConfig := settings.Container.GetCurrentConfig()
	settings.SetCurrentConfig(config)
	require.Nil(t, datastore.InitializeDataStore(config))

	defer func() {
		_ = datastore.Container.Close()
		settings.SetCurrentConfig(previousConfig)
	}()

	ctx := core.NewNullContext()
	database := datastore.Container.UserDataStore.Choose(0)

	const secretKey = "synthetic-installation-key"
	ciphertext, err := utils.EncryptSecret("synthetic-2fa-secret", secretKey)
	require.Nil(t, err)

	require.Nil(t, database.Exec(ctx, "CREATE TABLE encrypted_secret (id INTEGER PRIMARY KEY, cipher TEXT NOT NULL)"))
	require.Nil(t, database.Exec(ctx, "INSERT INTO encrypted_secret (id, cipher) VALUES (?, ?)", 1, ciphertext))

	backup, err := Backups.CreateBackup(ctx)
	require.NoError(t, err)
	require.NotNil(t, backup)

	// Corrupt the live ciphertext before restoring.
	require.Nil(t, database.Exec(ctx, "UPDATE encrypted_secret SET cipher = 'tampered' WHERE id = 1"))

	require.Nil(t, Backups.RestoreBackup(ctx, backup.FileName))

	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(ctx).QueryString("SELECT cipher FROM encrypted_secret WHERE id = ?", 1)
	require.Nil(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, ciphertext, rows[0]["cipher"])

	secret, err := utils.DecryptSecret(rows[0]["cipher"], secretKey)
	require.Nil(t, err)
	require.Equal(t, "synthetic-2fa-secret", secret)

	// Cross-key decryption must fail: restoring a backup never re-encrypts
	// data for a different installation key.
	_, err = utils.DecryptSecret(rows[0]["cipher"], "different-key")
	require.Error(t, err)
}
