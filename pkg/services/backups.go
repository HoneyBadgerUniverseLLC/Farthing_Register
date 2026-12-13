// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/datastore"
	"github.com/James-HoneyBadger/honey-ledger/pkg/errs"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

const backupDirName = "backups"
const backupFileExtension = ".zip"
const backupFileNameTimeFormat = "20060102_150405"

var validBackupFileNamePattern = regexp.MustCompile(`^(auto_)?backup_\d{8}_\d{6}\.zip$`)

// BackupService represents backup service
type BackupService struct {
	ServiceUsingConfig
}

// Backups is the backup service singleton
var Backups = &BackupService{
	ServiceUsingConfig: ServiceUsingConfig{
		container: settings.Container,
	},
}

// GetBackupDir returns the absolute path of the backup directory
func (s *BackupService) GetBackupDir() (string, error) {
	config := s.CurrentConfig()
	backupDir := filepath.Join(config.WorkingPath, backupDirName)

	if err := os.MkdirAll(backupDir, 0750); err != nil {
		return "", err
	}

	if info, err := os.Lstat(backupDir); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", fmt.Errorf("backup directory is not a real directory")
	}

	if err := os.Chmod(backupDir, 0750); err != nil {
		return "", err
	}

	return backupDir, nil
}

// ListBackups returns all backup files
func (s *BackupService) ListBackups(c core.Context) ([]*models.BackupListResponse, error) {
	backupDir, err := s.GetBackupDir()

	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(backupDir)

	if err != nil {
		return nil, err
	}

	var backups []*models.BackupListResponse

	for _, entry := range entries {
		if entry.IsDir() || !isValidBackupFileName(entry.Name()) {
			continue
		}

		info, err := entry.Info()

		if err != nil || !info.Mode().IsRegular() {
			continue
		}

		backups = append(backups, &models.BackupListResponse{
			FileName:  entry.Name(),
			FileSize:  info.Size(),
			CreatedAt: info.ModTime().Unix(),
		})
	}

	// Sort by newest first
	sort.Slice(backups, func(i, j int) bool {
		return backups[i].CreatedAt > backups[j].CreatedAt
	})

	return backups, nil
}

// CreateBackup creates a new backup archive containing the database and storage files
func (s *BackupService) CreateBackup(c core.Context) (*models.BackupListResponse, error) {
	return s.createBackup(c, false)
}

// CreateAutomaticBackup marks scheduled backups separately from manual copies.
func (s *BackupService) CreateAutomaticBackup(c core.Context) (*models.BackupListResponse, error) {
	return s.createBackup(c, true)
}

func (s *BackupService) createBackup(c core.Context, automatic bool) (*models.BackupListResponse, error) {
	config := s.CurrentConfig()

	if config.DatabaseConfig == nil || config.DatabaseConfig.DatabaseType != settings.Sqlite3DbType || config.DatabaseConfig.DatabasePath == "" {
		return nil, errs.ErrBackupDatabaseTypeNotSupported
	}

	backupDir, err := s.GetBackupDir()

	if err != nil {
		return nil, err
	}

	zipFile, err := os.CreateTemp(backupDir, ".backup-stage-")
	if err != nil {
		return nil, err
	}
	defer os.Remove(zipFile.Name())
	defer zipFile.Close()
	zipWriter := zip.NewWriter(zipFile)
	defer zipWriter.Close()

	// Use SQLite's online backup mechanism instead of copying a live database file.
	snapshotPath, err := s.createDatabaseSnapshot(c, backupDir)

	if err != nil {
		return nil, fmt.Errorf("failed to snapshot database: %w", err)
	}

	defer os.RemoveAll(filepath.Dir(snapshotPath))
	if err := validateSQLiteSnapshot(snapshotPath, nil); err != nil {
		return nil, fmt.Errorf("backup database failed validation: %w", err)
	}

	if err := addFileToZip(zipWriter, snapshotPath, "database/"+filepath.Base(config.DatabaseConfig.DatabasePath)); err != nil {
		return nil, fmt.Errorf("failed to backup database: %w", err)
	}

	if config.LocalFileSystemPath != "" {
		info, statErr := os.Lstat(config.LocalFileSystemPath)

		if statErr == nil && info.IsDir() {
			if err := addDirectoryToZip(zipWriter, config.LocalFileSystemPath, "storage"); err != nil {
				return nil, fmt.Errorf("failed to backup storage: %w", err)
			}
		} else if statErr != nil && !os.IsNotExist(statErr) {
			return nil, fmt.Errorf("failed to access storage directory: %w", statErr)
		} else if statErr == nil {
			return nil, fmt.Errorf("storage root is not a real directory")
		}
	}

	if err := zipWriter.Close(); err != nil {
		return nil, err
	}

	if err := zipFile.Sync(); err != nil {
		return nil, err
	}
	if err := zipFile.Close(); err != nil {
		return nil, err
	}

	fileName, backupPath, err := publishBackupFile(backupDir, zipFile.Name(), automatic)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(backupPath)

	if err != nil {
		return nil, err
	}

	return &models.BackupListResponse{
		FileName:  fileName,
		FileSize:  info.Size(),
		CreatedAt: info.ModTime().Unix(),
	}, nil
}

func (s *BackupService) createDatabaseSnapshot(c core.Context, backupDir string) (string, error) {
	dir, err := os.MkdirTemp(backupDir, ".snapshot-")
	if err != nil {
		return "", err
	}

	snapshotPath := filepath.Join(dir, "database.db")
	if err := datastore.Container.UserDataStore.Choose(0).VacuumInto(c, snapshotPath); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	if err := os.Chmod(snapshotPath, 0600); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}

	return snapshotPath, nil
}

// IsAutomaticBackupName deliberately excludes legacy names, whose origin
// cannot be determined. Retention must never guess which copies are manual.
func IsAutomaticBackupName(name string) bool {
	return isValidBackupFileName(name) && strings.HasPrefix(name, "auto_backup_")
}

// Publish only after the archive is closed and synced; a hard link makes the
// final name visible atomically without replacing an existing backup.
func publishBackupFile(backupDir, staged string, automatic bool) (string, string, error) {
	prefix := "backup_"
	if automatic {
		prefix = "auto_backup_"
	}
	for attempt := 0; attempt < 5; attempt++ {
		timestamp := time.Now().Add(time.Duration(attempt) * time.Second).Format(backupFileNameTimeFormat)
		fileName := prefix + timestamp + backupFileExtension
		backupPath := filepath.Join(backupDir, fileName)
		if err := os.Link(staged, backupPath); err == nil {
			return fileName, backupPath, nil
		} else if !os.IsExist(err) {
			return "", "", err
		}
	}
	return "", "", fmt.Errorf("failed to allocate a unique backup file name")
}

// GetBackupFileContent reads and returns the backup file content
func (s *BackupService) GetBackupFileContent(c core.Context, fileName string) ([]byte, error) {
	if !isValidBackupFileName(fileName) {
		return nil, errs.ErrBackupInvalidFileName
	}

	backupDir, err := s.GetBackupDir()

	if err != nil {
		return nil, err
	}

	backupPath, err := resolveBackupPath(backupDir, fileName)

	if err != nil {
		return nil, err
	}

	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return nil, errs.ErrBackupNotFound
	}

	return os.ReadFile(backupPath)
}

// RestoreBackup restores from a backup archive
func (s *BackupService) RestoreBackup(c core.Context, fileName string) (err error) {
	config := s.CurrentConfig()

	if config.DatabaseConfig == nil || config.DatabaseConfig.DatabaseType != settings.Sqlite3DbType || config.DatabaseConfig.DatabasePath == "" {
		return errs.ErrBackupDatabaseTypeNotSupported
	}

	backupDir, err := s.GetBackupDir()

	if err != nil {
		return err
	}

	backupPath, err := resolveBackupPath(backupDir, fileName)

	if err != nil {
		return err
	}

	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return errs.ErrBackupNotFound
	}

	reader, err := zip.OpenReader(backupPath)
	if err != nil {
		return fmt.Errorf("failed to read backup archive: %w", err)
	}
	defer reader.Close()

	stage, err := os.MkdirTemp(backupDir, ".restore-stage-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	// Validate every entry and the full database before closing the live
	// connection pool. A valid magic string or ZIP directory is not enough.
	rows, err := datastore.Container.UserDataStore.Choose(0).NewSession(c).QueryString(
		"SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")
	if err != nil {
		return err
	}
	requiredTables := make([]string, 0, len(rows))
	for _, row := range rows {
		requiredTables = append(requiredTables, row["name"])
	}
	entries, err := stageBackupRestore(&reader.Reader, stage, config.DatabaseConfig.DatabasePath, config.LocalFileSystemPath, requiredTables)
	if err != nil {
		return fmt.Errorf("backup validation failed: %w", err)
	}

	// The SQLite file cannot be replaced while the connection pool is open.
	// Reopen it as soon as the restore finishes, including on failure paths.
	closeErr := datastore.Container.Close()

	defer func() {
		if reopenErr := datastore.InitializeDataStore(config); reopenErr != nil && err == nil {
			err = fmt.Errorf("failed to reopen database after restore: %w", reopenErr)
		}
	}()

	if closeErr != nil {
		return fmt.Errorf("failed to close database before restore: %w", closeErr)
	}

	return applyStagedRestore(entries, backupDir, atomicReplaceFile)
}

// DeleteBackup deletes a backup file
func (s *BackupService) DeleteBackup(c core.Context, fileName string) error {
	if !isValidBackupFileName(fileName) {
		return errs.ErrBackupInvalidFileName
	}

	backupDir, err := s.GetBackupDir()

	if err != nil {
		return err
	}

	backupPath, err := resolveBackupPath(backupDir, fileName)

	if err != nil {
		return err
	}

	if _, err := os.Stat(backupPath); os.IsNotExist(err) {
		return errs.ErrBackupNotFound
	}

	return os.Remove(backupPath)
}

func resolveBackupPath(backupDir string, fileName string) (string, error) {
	if !isValidBackupFileName(fileName) {
		return "", errs.ErrBackupInvalidFileName
	}

	backupPath := filepath.Join(backupDir, fileName)

	if !isPathWithinDirectory(backupDir, backupPath) {
		return "", errs.ErrBackupInvalidFileName
	}

	if info, err := os.Lstat(backupPath); err == nil {
		if !info.Mode().IsRegular() {
			return "", errs.ErrBackupInvalidFileName
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}

	return backupPath, nil
}

func isPathWithinDirectory(baseDir string, targetPath string) bool {
	absBaseDir, err := filepath.Abs(baseDir)

	if err != nil {
		return false
	}

	absTargetPath, err := filepath.Abs(targetPath)

	if err != nil {
		return false
	}

	relativePath, err := filepath.Rel(absBaseDir, absTargetPath)

	if err != nil || relativePath == "." || relativePath == ".." {
		return false
	}

	return !strings.HasPrefix(relativePath, ".."+string(os.PathSeparator)) && !filepath.IsAbs(relativePath)
}

func isValidBackupFileName(fileName string) bool {
	return validBackupFileNamePattern.MatchString(fileName)
}

func addFileToZip(zipWriter *zip.Writer, filePath string, nameInZip string) error {
	info, err := os.Lstat(filePath)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("backup source is not a regular file: %s", nameInZip)
	}
	file, err := os.Open(filePath)

	if err != nil {
		return err
	}

	defer file.Close()

	info, err = file.Stat()

	if err != nil {
		return err
	}

	header, err := zip.FileInfoHeader(info)

	if err != nil {
		return err
	}

	header.Name = nameInZip
	header.Method = zip.Deflate

	writer, err := zipWriter.CreateHeader(header)

	if err != nil {
		return err
	}

	_, err = io.Copy(writer, file)
	return err
}

func addDirectoryToZip(zipWriter *zip.Writer, dirPath string, prefixInZip string) error {
	return filepath.Walk(dirPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() {
			return nil
		}

		relPath, err := filepath.Rel(dirPath, path)

		if err != nil {
			return err
		}

		nameInZip := filepath.Join(prefixInZip, relPath)

		// Normalize path separators for zip
		nameInZip = strings.ReplaceAll(nameInZip, string(os.PathSeparator), "/")

		return addFileToZip(zipWriter, path, nameInZip)
	})
}

func restoreFileFromZip(f *zip.File, destPath string) error {
	rc, err := f.Open()

	if err != nil {
		return err
	}

	defer rc.Close()

	return atomicReplaceFile(rc, destPath, nil)
}

// sqliteFileHeader is the magic every SQLite database begins with.
var sqliteFileHeader = []byte("SQLite format 3\x00")

type stagedRestoreFile struct {
	staged      string
	destination string
}

// stageBackupRestore verifies every ZIP member, including CRCs, and checks the
// SQLite database on a disposable copy. No live file is changed in this phase.
func stageBackupRestore(reader *zip.Reader, stage, databasePath, storagePath string, requiredTables []string) ([]stagedRestoreFile, error) {
	expectedDatabase := "database/" + filepath.Base(databasePath)
	seen := make(map[string]bool)
	directories := make(map[string]bool)
	var files []stagedRestoreFile
	var database stagedRestoreFile
	for index, entry := range reader.File {
		name := entry.Name
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\\\:") || !entry.Mode().IsRegular() {
			return nil, fmt.Errorf("invalid backup entry: %q", name)
		}
		key := strings.ToLower(name)
		if seen[key] {
			return nil, fmt.Errorf("duplicate backup entry: %q", name)
		}
		if directories[key] {
			return nil, fmt.Errorf("conflicting backup entry: %q", name)
		}
		for parent := key; strings.Contains(parent, "/"); {
			parent = parent[:strings.LastIndex(parent, "/")]
			if seen[parent] {
				return nil, fmt.Errorf("conflicting backup entry: %q", name)
			}
			directories[parent] = true
		}
		seen[key] = true
		var destination string
		if name == expectedDatabase {
			destination = databasePath
		} else if strings.HasPrefix(name, "storage/") && storagePath != "" {
			relative := strings.TrimPrefix(name, "storage/")
			local, err := filepath.Localize(relative)
			if err != nil || !fs.ValidPath(relative) || relative == "." {
				return nil, fmt.Errorf("invalid storage path: %q", name)
			}
			destination = filepath.Join(storagePath, local)
			if err := checkRestoreStoragePath(storagePath, destination); err != nil {
				return nil, err
			}
		} else {
			return nil, fmt.Errorf("unexpected backup entry: %q", name)
		}
		staged := filepath.Join(stage, fmt.Sprintf("entry-%d", index))
		if err := restoreFileFromZip(entry, staged); err != nil {
			return nil, fmt.Errorf("cannot read backup entry %q: %w", name, err)
		}
		item := stagedRestoreFile{staged: staged, destination: destination}
		if name == expectedDatabase {
			if err := validateSQLiteSnapshot(staged, requiredTables); err != nil {
				return nil, err
			}
			database = item
		} else {
			files = append(files, item)
		}
	}
	if database.staged == "" {
		return nil, fmt.Errorf("backup archive does not contain the database")
	}
	// The database is published last. A storage failure cannot replace the
	// ledger itself, though multi-file publication still needs rollback.
	return append(files, database), nil
}

// applyStagedRestore preserves every existing destination before replacing any
// file. On a reported write failure it restores the attempted destinations in
// reverse order, including the failed destination. Recovery copies survive a
// rollback failure. This is not a crash-atomic multi-file transaction.
func applyStagedRestore(entries []stagedRestoreFile, backupDir string,
	replace func(io.Reader, string, func(*os.File) error) error) error {
	recovery, err := os.MkdirTemp(backupDir, ".restore-recovery-")
	if err != nil {
		return err
	}
	keepRecovery := false
	defer func() {
		if !keepRecovery {
			_ = os.RemoveAll(recovery)
		}
	}()

	type original struct {
		path    string
		existed bool
	}
	originals := make([]original, len(entries))
	copyFile := func(source, destination string) error {
		file, err := os.Open(source)
		if err != nil {
			return err
		}
		defer file.Close()
		return atomicReplaceFile(file, destination, nil)
	}
	for index, entry := range entries {
		info, err := os.Lstat(entry.destination)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("restore destination is not a regular file: %s", entry.destination)
		}
		path := filepath.Join(recovery, fmt.Sprintf("original-%d", index))
		if err := copyFile(entry.destination, path); err != nil {
			return fmt.Errorf("cannot preserve restore destination: %w", err)
		}
		originals[index] = original{path: path, existed: true}
	}

	for index, entry := range entries {
		file, err := os.Open(entry.staged)
		if err == nil {
			err = replace(file, entry.destination, nil)
			_ = file.Close()
		}
		if err == nil {
			continue
		}
		failure := fmt.Errorf("failed to restore staged file: %w", err)
		var rollbackErr error
		for i := index; i >= 0; i-- {
			destination := entries[i].destination
			var restoreErr error
			if originals[i].existed {
				restoreErr = copyFile(originals[i].path, destination)
			} else {
				info, statErr := os.Lstat(destination)
				switch {
				case os.IsNotExist(statErr):
				case statErr != nil:
					restoreErr = statErr
				case !info.Mode().IsRegular():
					restoreErr = fmt.Errorf("unexpected non-regular destination")
				default:
					restoreErr = os.Remove(destination)
				}
			}
			if restoreErr != nil {
				rollbackErr = errors.Join(rollbackErr, fmt.Errorf("rollback %s: %w", destination, restoreErr))
			}
		}
		if rollbackErr != nil {
			keepRecovery = true
			return errors.Join(failure, fmt.Errorf("rollback incomplete; originals retained at %s: %w", recovery, rollbackErr))
		}
		return failure
	}
	return nil
}

func checkRestoreStoragePath(root, destination string) error {
	if !isPathWithinDirectory(root, destination) {
		return fmt.Errorf("storage path escapes its root")
	}
	for path := destination; ; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err == nil {
			if info.Mode()&os.ModeSymlink != 0 ||
				(path == destination && !info.Mode().IsRegular()) ||
				(path != destination && !info.IsDir()) {
				return fmt.Errorf("unsafe restore destination: %s", path)
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		if filepath.Clean(path) == filepath.Clean(root) {
			return nil
		}
	}
}

func validateSQLiteSnapshot(path string, requiredTables []string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	header := make([]byte, len(sqliteFileHeader))
	_, err = io.ReadFull(file, header)
	_ = file.Close()
	if err != nil || !bytes.Equal(header, sqliteFileHeader) {
		return fmt.Errorf("backup database has an invalid SQLite header")
	}

	absolute, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	absolute = filepath.ToSlash(absolute)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(absolute, "/") {
		absolute = "/" + absolute
	}
	uri := url.URL{Scheme: "file", Path: absolute, RawQuery: "mode=ro&immutable=1"}
	db, err := sql.Open("sqlite3", uri.String())
	if err != nil {
		return err
	}
	defer db.Close()
	rows, err := db.Query("PRAGMA integrity_check")
	if err != nil {
		return fmt.Errorf("SQLite integrity check failed: %w", err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var result string
		if err := rows.Scan(&result); err != nil {
			return err
		}
		if result != "ok" {
			return fmt.Errorf("SQLite integrity check failed")
		}
		count++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("SQLite integrity check returned no result")
	}
	for _, name := range requiredTables {
		var present int
		if err := db.QueryRow("SELECT count(*) FROM sqlite_master WHERE type='table' AND name=?", name).Scan(&present); err != nil {
			return err
		}
		if present != 1 {
			return fmt.Errorf("backup database is missing required table %q", name)
		}
	}
	return nil
}

// atomicReplaceFile writes src to a temporary file next to destPath and then
// moves it into place, so destPath is never left half-written. The current file
// is kept until the replacement succeeds and is restored if the move fails.
func atomicReplaceFile(src io.Reader, destPath string, validate func(file *os.File) error) error {
	if err := os.MkdirAll(filepath.Dir(destPath), 0750); err != nil {
		return err
	}

	tempFile, err := os.CreateTemp(filepath.Dir(destPath), ".restore-*")

	if err != nil {
		return err
	}

	tempPath := tempFile.Name()

	defer func() {
		_ = os.Remove(tempPath) // No-op after a successful rename.
	}()

	if _, err := io.Copy(tempFile, src); err != nil {
		_ = tempFile.Close()
		return err
	}

	if validate != nil {
		if err := validate(tempFile); err != nil {
			_ = tempFile.Close()
			return err
		}
	}

	if err := tempFile.Sync(); err != nil {
		_ = tempFile.Close()
		return err
	}

	if err := tempFile.Close(); err != nil {
		return err
	}

	// Move the current file out of the way first: os.Rename cannot replace an
	// existing file on Windows.
	previousPath := destPath + ".pre-restore-" + filepath.Base(tempPath)
	renamedPrevious := false

	if err := os.Rename(destPath, previousPath); err == nil {
		renamedPrevious = true
	} else if !os.IsNotExist(err) {
		return err
	}

	if err := os.Rename(tempPath, destPath); err != nil {
		if renamedPrevious {
			_ = os.Rename(previousPath, destPath)
		}

		return err
	}

	if renamedPrevious {
		_ = os.Remove(previousPath)
	}

	return nil
}
