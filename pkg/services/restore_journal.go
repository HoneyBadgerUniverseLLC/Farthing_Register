// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

const recoveryPrefix = ".restore-recovery-"
const journalName = "journal.json"
const maxJournalBytes = 16 << 20

var errRestoreCommitUncertain = errors.New("restore journal finalization durability uncertain; restart required")

type restoreOriginal struct {
	Destination string
	Existed     bool
	SHA256      string
}

type restoreJournal struct {
	Version   int
	Originals []restoreOriginal
}

// Windows does not expose portable directory fsync through os.File. File
// contents are synced on every platform; power-loss durability of directory
// operations on Windows must be separately qualified.
func syncRestoreDir(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

// Sync newly created directory entries as well as the final file directory.
func makeRestoreParents(path string) error {
	info, err := os.Stat(path)
	if err == nil {
		if !info.IsDir() {
			return fmt.Errorf("restore parent is not a directory")
		}
		return nil
	}
	if !os.IsNotExist(err) {
		return err
	}
	parent := filepath.Dir(path)
	if parent == path {
		return err
	}
	if err := makeRestoreParents(parent); err != nil {
		return err
	}
	if err := os.Mkdir(path, 0750); err != nil && !os.IsExist(err) {
		return err
	}
	return syncRestoreDir(parent)
}

func copyRestoreFile(source, destination string) error {
	info, err := os.Lstat(source)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular recovery file")
	}
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	return atomicReplaceFile(file, destination, nil)
}

func pendingRestoreDirs(backupDir string) ([]string, error) {
	entries, err := os.ReadDir(backupDir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), recoveryPrefix) {
			continue
		}
		if !entry.IsDir() {
			return nil, fmt.Errorf("unsafe recovery directory")
		}
		path := filepath.Join(backupDir, entry.Name())
		info, err := os.Lstat(filepath.Join(path, journalName))
		if os.IsNotExist(err) {
			continue
		} // Preparation never changes live files.
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("unsafe restore journal")
		}
		pending = append(pending, path)
	}
	return pending, nil
}

func hasPendingRestore(backupDir string) bool {
	pending, err := pendingRestoreDirs(backupDir)
	return err != nil || len(pending) != 0
}

func finishRestore(recovery string) error {
	parent := filepath.Dir(recovery)
	finished := filepath.Join(parent, ".restore-finished-"+strings.TrimPrefix(filepath.Base(recovery), recoveryPrefix))
	// Retire the whole journal atomically, before deleting any originals.
	if err := os.Rename(recovery, finished); err != nil {
		return err
	}
	if err := syncRestoreDir(parent); err != nil {
		return errors.Join(errRestoreCommitUncertain, err)
	}
	// A crash during cleanup cannot turn a finished journal into a pending one.
	_ = os.RemoveAll(finished)
	return nil
}

func readRestoreJournal(recovery string) (restoreJournal, error) {
	var journal restoreJournal
	f, err := os.Open(filepath.Join(recovery, journalName))
	if err != nil {
		return journal, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxJournalBytes+1))
	if err != nil {
		return journal, err
	}
	if len(data) > maxJournalBytes {
		return journal, fmt.Errorf("restore journal too large")
	}
	if err := json.Unmarshal(data, &journal); err != nil {
		return journal, err
	}
	if journal.Version != 1 || len(journal.Originals) == 0 {
		return journal, fmt.Errorf("invalid restore journal")
	}
	return journal, nil
}

func recoveryDigest(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("invalid recovery file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func rollbackRestore(recovery string, journal restoreJournal) error {
	// Check every original before changing any live destination.
	for i, original := range journal.Originals {
		if !original.Existed {
			continue
		}
		digest, err := recoveryDigest(filepath.Join(recovery, fmt.Sprintf("original-%d", i)))
		if err != nil || digest != original.SHA256 {
			return fmt.Errorf("rollback incomplete; recovery checksum mismatch at %s", recovery)
		}
	}
	var failure error
	for i := len(journal.Originals) - 1; i >= 0; i-- {
		original := journal.Originals[i]
		var err error
		if original.Existed {
			err = copyRestoreFile(filepath.Join(recovery, fmt.Sprintf("original-%d", i)), original.Destination)
		} else {
			info, statErr := os.Lstat(original.Destination)
			switch {
			case os.IsNotExist(statErr):
			case statErr != nil:
				err = statErr
			case !info.Mode().IsRegular():
				err = fmt.Errorf("unexpected non-regular destination")
			default:
				err = os.Remove(original.Destination)
				if err == nil {
					err = syncRestoreDir(filepath.Dir(original.Destination))
				}
			}
		}
		if err != nil {
			failure = errors.Join(failure, fmt.Errorf("rollback %s: %w", original.Destination, err))
		}
	}
	if failure != nil {
		return fmt.Errorf("rollback incomplete; originals retained at %s: %w", recovery, failure)
	}
	return finishRestore(recovery)
}

// RecoverInterruptedRestore runs before opening SQLite or serving requests.
// It rolls back an uncommitted restore, rather than guessing which files won.
func RecoverInterruptedRestore(config *settings.Config) error {
	backupDir := filepath.Join(config.WorkingPath, backupDirName)
	info, err := os.Lstat(backupDir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("unsafe backup directory")
	}
	pending, err := pendingRestoreDirs(backupDir)
	if err != nil || len(pending) == 0 {
		return err
	}
	if len(pending) != 1 || config.DatabaseConfig == nil || config.DatabaseConfig.DatabaseType != settings.Sqlite3DbType {
		return fmt.Errorf("ambiguous interrupted restore; preserve recovery directories and stop")
	}
	journal, err := readRestoreJournal(pending[0])
	if err != nil {
		return err
	}
	db, err := filepath.Abs(config.DatabaseConfig.DatabasePath)
	if err != nil {
		return err
	}
	storage := ""
	if config.LocalFileSystemPath != "" {
		storage, err = filepath.Abs(config.LocalFileSystemPath)
		if err != nil {
			return err
		}
	}
	seen := make(map[string]bool)
	hasDB := false
	// Validate all paths and recovery copies before touching any live file.
	for i, original := range journal.Originals {
		dest := original.Destination
		key := strings.ToLower(dest)
		if !filepath.IsAbs(dest) || filepath.Clean(dest) != dest || seen[key] {
			return fmt.Errorf("unsafe restore journal destination")
		}
		seen[key] = true
		if dest == db {
			if !original.Existed {
				return fmt.Errorf("missing original database in journal")
			}
			hasDB = true
		} else if storage == "" || checkRestoreStoragePath(storage, dest) != nil {
			return fmt.Errorf("restore journal destination outside configured storage")
		}
		if original.Existed {
			info, err := os.Lstat(filepath.Join(pending[0], fmt.Sprintf("original-%d", i)))
			if err != nil || !info.Mode().IsRegular() {
				return fmt.Errorf("missing original recovery file")
			}
		}
	}
	if !hasDB {
		return fmt.Errorf("restore journal has no database")
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if _, err := os.Lstat(db + suffix); !os.IsNotExist(err) {
			return fmt.Errorf("SQLite sidecar exists during interrupted restore recovery: %s", suffix)
		}
	}
	return rollbackRestore(pending[0], journal)
}

func applyStagedRestore(entries []stagedRestoreFile, backupDir string,
	replace func(io.Reader, string, func(*os.File) error) error) error {
	if hasPendingRestore(backupDir) {
		return fmt.Errorf("previous restore requires recovery")
	}
	recovery, err := os.MkdirTemp(backupDir, recoveryPrefix)
	if err != nil {
		return err
	}
	prepared := false
	defer func() {
		if !prepared {
			_ = os.RemoveAll(recovery)
		}
	}()
	journal := restoreJournal{Version: 1}
	for i, entry := range entries {
		destination, err := filepath.Abs(entry.destination)
		if err != nil {
			return err
		}
		original := restoreOriginal{Destination: destination}
		info, err := os.Lstat(destination)
		if err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("restore destination is not a regular file")
			}
			original.Existed = true
			path := filepath.Join(recovery, fmt.Sprintf("original-%d", i))
			if err := copyRestoreFile(destination, path); err != nil {
				return err
			}
			original.SHA256, err = recoveryDigest(path)
			if err != nil {
				return err
			}
		} else if !os.IsNotExist(err) {
			return err
		}
		journal.Originals = append(journal.Originals, original)
	}
	data, err := json.Marshal(journal)
	if err != nil {
		return err
	}
	if len(data) > maxJournalBytes {
		return fmt.Errorf("restore journal too large")
	}
	// Once the journal exists, never clean it up on an error without rollback.
	prepared = true
	if err := atomicReplaceFile(strings.NewReader(string(data)), filepath.Join(recovery, journalName), nil); err != nil {
		return err
	}
	if err := syncRestoreDir(backupDir); err != nil {
		return err
	}
	for _, entry := range entries {
		file, err := os.Open(entry.staged)
		if err == nil {
			err = replace(file, entry.destination, nil)
			_ = file.Close()
		}
		if err != nil {
			failure := fmt.Errorf("failed to restore staged file: %w", err)
			return errors.Join(failure, rollbackRestore(recovery, journal))
		}
	}
	return finishRestore(recovery)
}
