package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Wei-Shaw/sub2api/migrations"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestCheckMigrationsNilDB(t *testing.T) {
	require.EqualError(t, CheckMigrations(context.Background(), nil), "nil sql db")
}

func TestCheckMigrationsFSCurrent(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	first := "CREATE TABLE first_table(id bigint);"
	second := "ALTER TABLE first_table ADD COLUMN name text;"
	expectReadOnlyMigrationCheck(mock)
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).
			AddRow("001_first.sql", migrationTestChecksum(first)).
			AddRow("002_second.sql", migrationTestChecksum(second)))

	mock.ExpectRollback()
	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
		"001_first.sql":  &fstest.MapFile{Data: []byte(first)},
		"002_second.sql": &fstest.MapFile{Data: []byte(second)},
		"003_empty.sql":  &fstest.MapFile{Data: []byte(" \n\t")},
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSPendingFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	first := "SELECT 1;"
	expectReadOnlyMigrationCheck(mock)
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).
			AddRow("001_first.sql", migrationTestChecksum(first)))

	mock.ExpectRollback()
	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
		"001_first.sql":   &fstest.MapFile{Data: []byte(first)},
		"002_pending.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "1 pending migration")
	require.Contains(t, err.Error(), "002_pending.sql")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSChecksumMismatchFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	expectReadOnlyMigrationCheck(mock)
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).
			AddRow("001_first.sql", "wrong"))

	mock.ExpectRollback()
	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
		"001_first.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "checksum mismatch")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSHistoryReadFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	expectReadOnlyMigrationCheck(mock)
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnError(errors.New("relation does not exist"))

	mock.ExpectRollback()
	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "run migrations before starting in validate mode")
	require.NoError(t, mock.ExpectationsWereMet())
}

func migrationTestChecksum(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func expectReadOnlyMigrationCheck(mock sqlmock.Sqlmock) {
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT pg_try_advisory_xact_lock_shared").WithArgs(migrationsAdvisoryLockID).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(true))
}

func TestCheckMigrationsFSRejectsUnknownHistory(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	expectReadOnlyMigrationCheck(mock)
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).AddRow("999_future.sql", "unknown"))
	mock.ExpectRollback()
	require.ErrorContains(t, checkMigrationsFS(context.Background(), db, fstest.MapFS{}), "unknown applied migration(s): 999_future.sql")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSRetiredForkHistory(test *testing.T) {
	const current = "239_daily_checkins.sql"
	const statement = "SELECT 1;"
	files := fstest.MapFS{current: &fstest.MapFile{Data: []byte(statement)}}
	for _, scenario := range []struct {
		name       string
		corrupt    string
		pending    bool
		unexpected bool
		wantError  string
	}{
		{name: "verified history"},
		{name: "wrong checksum", corrupt: "193_daily_checkins.sql", wantError: "193_daily_checkins.sql checksum mismatch"},
		{name: "cannot replace current migration", pending: true, wantError: "1 pending migration"},
		{name: "unknown filename", unexpected: true, wantError: "unknown applied migration(s): 999_future.sql"},
	} {
		test.Run(scenario.name, func(test *testing.T) {
			database, mock, err := sqlmock.New()
			require.NoError(test, err)
			defer database.Close()
			rows := sqlmock.NewRows([]string{"filename", "checksum"})
			for filename, checksum := range retiredForkMigrationsV0252 {
				if filename == scenario.corrupt {
					checksum = "wrong"
				}
				rows.AddRow(filename, checksum)
			}
			if !scenario.pending {
				rows.AddRow(current, migrationTestChecksum(statement))
			}
			if scenario.unexpected {
				rows.AddRow("999_future.sql", retiredForkMigrationsV0252["193_daily_checkins.sql"])
			}
			expectReadOnlyMigrationCheck(mock)
			mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(rows)
			mock.ExpectRollback()
			err = checkMigrationsFS(context.Background(), database, files)
			if scenario.wantError == "" {
				require.NoError(test, err)
			} else {
				require.ErrorContains(test, err, scenario.wantError)
			}
			require.NoError(test, mock.ExpectationsWereMet())
		})
	}
}

func TestCheckMigrationsFSBusyLock(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT pg_try_advisory_xact_lock_shared").WithArgs(migrationsAdvisoryLockID).WillReturnRows(sqlmock.NewRows([]string{"locked"}).AddRow(false))
	mock.ExpectRollback()
	require.ErrorContains(t, checkMigrationsFS(context.Background(), db, fstest.MapFS{}), "migration is in progress")
	require.NoError(t, mock.ExpectationsWereMet())
}

// Every historical exception must stay bound to actual embedded bytes. Changed
// SQL needs the current row as well; a verified old name alone is insufficient.
func TestCheckMigrationsFSAllForkRenames(t *testing.T) {
	for name, rename := range renamedMigrations {
		t.Run(name, func(t *testing.T) {
			data, err := migrations.FS.ReadFile(name)
			require.NoError(t, err)
			for _, canonical := range []bool{false, true} {
				db, mock, err := sqlmock.New()
				require.NoError(t, err)
				expectReadOnlyMigrationCheck(mock)
				rows := sqlmock.NewRows([]string{"filename", "checksum"}).AddRow(rename.previousName, rename.checksum)
				if canonical {
					rows.AddRow(name, migrationTestChecksum(strings.TrimSpace(string(data))))
				}
				mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(rows)
				mock.ExpectRollback()
				err = checkMigrationsFS(context.Background(), db, fstest.MapFS{name: &fstest.MapFile{Data: data}})
				if rename.equivalent || canonical {
					require.NoError(t, err)
				} else {
					require.ErrorContains(t, err, "pending migration")
				}
				mock.ExpectClose()
				require.NoError(t, db.Close())
				require.NoError(t, mock.ExpectationsWereMet())
			}
		})
	}
}

func TestCheckMigrationsFSHistoricalChecksumAllowlist(t *testing.T) {
	const name = "061_add_usage_log_request_type.sql"
	data, err := migrations.FS.ReadFile(name)
	require.NoError(t, err)
	for checksum := range migrationChecksumCompatibilityRules[name].acceptedChecksums {
		t.Run(checksum, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			expectReadOnlyMigrationCheck(mock)
			mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).AddRow(name, checksum))
			mock.ExpectRollback()
			require.NoError(t, checkMigrationsFS(context.Background(), db, fstest.MapFS{name: &fstest.MapFile{Data: data}}))
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}
