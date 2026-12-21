// SPDX-FileCopyrightText: 2020-2026 Honey Badger Universe LLC
// SPDX-License-Identifier: GPL-3.0-or-later

package datastore

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"xorm.io/xorm"

	"github.com/James-HoneyBadger/honey-ledger/pkg/core"
	"github.com/James-HoneyBadger/honey-ledger/pkg/models"
	"github.com/James-HoneyBadger/honey-ledger/pkg/settings"
)

// maintainStructure mirrors the startup schema maintenance performed by
// cmd.updateAllDatabaseTablesStructure for SQLite: it syncs every model and
// applies pending migrations. SQLite does not enforce VARCHAR lengths, so the
// startup credential-column widening is a no-op here. Keep the model list in
// sync with the startup function.
func maintainStructure(ctx core.Context, db *Database) error {
	store, err := NewDataStore(db)
	if err != nil {
		return err
	}
	// All models live in the same SQLite database, so a single store is enough.
	beans := []any{
		new(models.User), new(models.TwoFactor), new(models.TwoFactorRecoveryCode),
		new(models.TokenRecord),
		new(models.Account), new(models.Transaction), new(models.TransactionCategory),
		new(models.TransactionTagGroup), new(models.TransactionTag), new(models.TransactionTagIndex),
		new(models.TransactionTemplate), new(models.TransactionPictureInfo),
		new(models.UserCustomExchangeRate), new(models.UserApplicationCloudSetting),
		new(models.UserExternalAuth), new(models.InsightsExplorer),
		new(models.TransactionSplit), new(models.SharedExpenseSettlement),
		new(models.TransactionReviewDismissal),
	}
	if err := store.SyncStructs(beans...); err != nil {
		return err
	}
	// Sync2 may warn rather than error on incompatible primary keys.
	// A staged snapshot must have the model key contract before installation.
	for _, bean := range beans {
		expected, err := db.engineGroup.Master().TableInfo(bean)
		if err != nil {
			return err
		}
		actual, err := db.tableMeta(expected.Name)
		if err != nil {
			return err
		}
		if actual == nil || !slices.Equal(actual.PrimaryKeys, expected.PrimaryKeys) {
			return fmt.Errorf("snapshot primary key mismatch for table %s", expected.Name)
		}
	}

	if _, err := runMigrations(ctx, db, migrations); err != nil {
		return err
	}

	// SQLite integrity_check and compatible table keys do not establish that
	// values can be decoded by the application: e.g. an INTEGER affinity
	// column can contain arbitrary text. Exercise the same model decoding
	// used by normal queries, one row at a time, in the detached snapshot.
	// Do not expose potentially sensitive cell contents in validation errors.
	for _, bean := range beans {
		table, err := db.engineGroup.Master().TableInfo(bean)
		if err != nil {
			return err
		}
		// Xorm can silently narrow a REAL to an integer during decoding.
		// Check the actual SQLite storage class and representable range for
		// the integral Go model fields before exercising the decoder.
		var invalid []string
		modelType := reflect.TypeOf(bean).Elem()
		for _, col := range table.Columns() {
			fieldType := modelType.FieldByIndex(col.FieldIndex).Type
			for fieldType.Kind() == reflect.Pointer {
				fieldType = fieldType.Elem()
			}
			kind := fieldType.Kind()
			if (kind < reflect.Int || kind > reflect.Int64) &&
				(kind < reflect.Uint || kind > reflect.Uint64) {
				continue
			}
			name := quoteSQLiteIdentifier(col.Name)
			allowed := "'integer'"
			if col.Nullable {
				allowed += ",'null'"
			}
			invalid = append(invalid, fmt.Sprintf("typeof(%s) NOT IN (%s)", name, allowed))
			bits := fieldType.Bits()
			if kind >= reflect.Uint && kind <= reflect.Uint64 {
				invalid = append(invalid, name+" < 0")
				if bits < 64 {
					invalid = append(invalid, fmt.Sprintf("%s > %d", name, (uint64(1)<<bits)-1))
				}
			} else if bits < 64 {
				bound := int64(1) << (bits - 1)
				invalid = append(invalid, fmt.Sprintf("%s < %d OR %s > %d", name, -bound, name, bound-1))
			}
		}
		if len(invalid) > 0 {
			session := db.NewSession(ctx)
			rows, queryErr := session.QueryString("SELECT 1 AS invalid FROM " +
				quoteSQLiteIdentifier(table.Name) + " WHERE " + strings.Join(invalid, " OR ") + " LIMIT 1")
			closeErr := session.Close()
			if queryErr != nil || closeErr != nil || len(rows) != 0 {
				return fmt.Errorf("snapshot contains incompatible integer data for table %s", table.Name)
			}
		}
		session := db.NewSession(ctx)
		scanErr := session.Iterate(bean, func(_ int, _ interface{}) error { return nil })
		closeErr := session.Close()
		if scanErr != nil || closeErr != nil {
			return fmt.Errorf("snapshot contains data incompatible with table %s", table.Name)
		}
	}
	return nil
}

// Identifiers originate in the application's own model metadata, not the
// backup. Quote them for SQLite, including reserved table names.
func quoteSQLiteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// sqliteSnapshotConnStr builds a percent-escaped SQLite file URI for an
// existing database file. Literal '?', '#' and '%' in the path are escaped so
// the URI query and fragment separators cannot be misinterpreted, and the
// Windows drive letter is preserved with a leading slash. The file must already
// exist as a regular file; it is never created and nothing else is written.
func sqliteSnapshotConnStr(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("snapshot is not a regular file")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	absolute = filepath.ToSlash(absolute)
	if filepath.VolumeName(path) != "" && !strings.HasPrefix(absolute, "/") {
		absolute = "/" + absolute
	}
	u := url.URL{
		Scheme:   "file",
		Path:     absolute,
		RawQuery: "_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL&mode=rw",
	}
	return u.String(), nil
}

// checkpointComplete reports whether a wal_checkpoint(TRUNCATE) result row
// represents a fully checkpointed WAL: not busy, no frames left in the log,
// and the checkpoint actually completed rather than reporting -1.
func checkpointComplete(row map[string]string) error {
	busy, logFrames, checkpointed := row["busy"], row["log"], row["checkpointed"]
	count, parseErr := strconv.Atoi(checkpointed)
	if busy != "0" || logFrames != "0" || parseErr != nil || count < 0 {
		return fmt.Errorf("wal_checkpoint incomplete (busy=%s log=%s checkpointed=%s)", busy, logFrames, checkpointed)
	}
	return nil
}

// UpgradeSQLiteSnapshot validates and upgrades a detached SQLite database file
// (a staged restore snapshot) before the live database is replaced. It opens a
// short-lived connection to the exact staged file, applies the schema
// maintenance, forces and verifies a full WAL checkpoint, checks integrity,
// checks that the connection closes cleanly, and refuses to return success if
// any -journal/-wal/-shm sidecar remains. A failure here aborts the restore
// before any live file changes.
func UpgradeSQLiteSnapshot(ctx core.Context, path string) error {
	connStr, err := sqliteSnapshotConnStr(path)
	if err != nil {
		return err
	}
	engine, err := xorm.NewEngineGroup(settings.Sqlite3DbType, []string{connStr}, xorm.RoundRobinPolicy())
	if err != nil {
		return err
	}
	engine.SetMaxIdleConns(1)
	engine.SetMaxOpenConns(1)
	db := &Database{databaseType: settings.Sqlite3DbType, engineGroup: engine}

	if err := maintainStructure(ctx, db); err != nil {
		_ = db.Close()
		return err
	}
	// Force a full checkpoint so the snapshot file is complete on disk and the
	// WAL can be discarded before the staged file is renamed into place.
	checkpointSession := db.NewSession(ctx)
	checkpoint, err := checkpointSession.QueryString("PRAGMA wal_checkpoint(TRUNCATE)")
	_ = checkpointSession.Close()
	if err != nil {
		_ = db.Close()
		return err
	}
	if len(checkpoint) != 1 {
		_ = db.Close()
		return fmt.Errorf("unexpected wal_checkpoint result: %d rows", len(checkpoint))
	}
	if err := checkpointComplete(checkpoint[0]); err != nil {
		_ = db.Close()
		return err
	}
	integritySession := db.NewSession(ctx)
	integrity, err := integritySession.QueryString("PRAGMA integrity_check")
	_ = integritySession.Close()
	if err != nil {
		_ = db.Close()
		return err
	}
	if len(integrity) != 1 || integrity[0]["integrity_check"] != "ok" {
		_ = db.Close()
		return fmt.Errorf("snapshot integrity check failed after schema maintenance")
	}
	if err := db.Close(); err != nil {
		return fmt.Errorf("failed to close snapshot database: %w", err)
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		if _, err := os.Lstat(path + suffix); !os.IsNotExist(err) {
			return fmt.Errorf("snapshot schema upgrade left sidecar: %s", suffix)
		}
	}
	return nil
}
