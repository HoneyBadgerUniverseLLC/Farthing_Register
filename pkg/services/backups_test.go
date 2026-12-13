// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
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
