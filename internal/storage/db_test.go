package storage

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

func TestOpenAndMigrateConfigureSQLite(t *testing.T) {
	db, path := openTestDB(t)

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat database: %v", err)
	}
	if got, want := info.Mode().Perm(), os.FileMode(0o600); got != want {
		t.Errorf("database permissions = %o, want %o", got, want)
	}

	assertIntPragma(t, db, "foreign_keys", 1)
	assertIntPragma(t, db, "busy_timeout", sqliteBusyTimeoutMilliseconds)

	var journalMode string
	if err := db.sqlDB.QueryRow("PRAGMA journal_mode").Scan(&journalMode); err != nil {
		t.Fatalf("read journal mode: %v", err)
	}
	if journalMode != "wal" {
		t.Errorf("journal mode = %q, want wal", journalMode)
	}
	if got := db.sqlDB.Stats().MaxOpenConnections; got != 4 {
		t.Errorf("maximum connections = %d, want 4", got)
	}

	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("second AutoMigrate: %v", err)
	}
	assertStatementColumns(t, db)
	assertStatementTimeIndex(t, db)
}

func TestOpenSupportsRelativePath(t *testing.T) {
	workingDirectory, err := os.Getwd()
	if err != nil {
		t.Fatalf("get working directory: %v", err)
	}
	absolutePath := filepath.Join(t.TempDir(), "state", "monobot.db")
	relativePath, err := filepath.Rel(workingDirectory, absolutePath)
	if err != nil {
		t.Fatalf("make relative database path: %v", err)
	}

	db, err := Open(context.Background(), relativePath)
	if err != nil {
		t.Fatalf("Open() with relative path error: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close() error: %v", err)
		}
	}()
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate() with relative path error: %v", err)
	}
	if _, err := db.ListAccounts(context.Background()); err != nil {
		t.Errorf("query database opened through relative path: %v", err)
	}
}

func TestOpenRejectsEmptyPath(t *testing.T) {
	if _, err := Open(context.Background(), " "); err == nil {
		t.Fatal("Open() succeeded with an empty path")
	}
}

func openTestDB(t *testing.T) (*DB, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "state", "monobot.db")
	db, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close() error: %v", err)
		}
	})
	if err := db.Migrate(context.Background()); err != nil {
		t.Fatalf("Migrate() error: %v", err)
	}
	return db, path
}

func assertIntPragma(t *testing.T, db *DB, name string, want int) {
	t.Helper()

	var got int
	if err := db.sqlDB.QueryRow("PRAGMA " + name).Scan(&got); err != nil {
		t.Fatalf("read PRAGMA %s: %v", name, err)
	}
	if got != want {
		t.Errorf("PRAGMA %s = %d, want %d", name, got, want)
	}
}

func assertStatementColumns(t *testing.T, db *DB) {
	t.Helper()

	rows, err := db.sqlDB.Query("PRAGMA table_info(statement_items)")
	if err != nil {
		t.Fatalf("inspect statement columns: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close statement column rows: %v", err)
		}
	}()

	var got []string
	gotPrimaryKeys := make(map[string]int)
	for rows.Next() {
		var (
			cid        int
			name       string
			columnType string
			notNull    int
			defaultSQL any
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultSQL, &primaryKey); err != nil {
			t.Fatalf("scan statement column: %v", err)
		}
		got = append(got, name)
		if primaryKey > 0 {
			gotPrimaryKeys[name] = primaryKey
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate statement columns: %v", err)
	}

	want := []string{
		"account_id",
		"statement_id",
		"time_unix",
		"description",
		"mcc",
		"original_mcc",
		"hold",
		"amount",
		"operation_amount",
		"currency_code",
		"commission_rate",
		"cashback_amount",
		"balance",
		"comment",
		"receipt_id",
		"invoice_id",
		"counter_edrpou",
		"counter_iban",
		"counter_name",
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("statement columns = %v, want %v", got, want)
	}
	wantPrimaryKeys := map[string]int{"account_id": 1, "statement_id": 2}
	if !reflect.DeepEqual(gotPrimaryKeys, wantPrimaryKeys) {
		t.Errorf("statement primary key columns = %v, want %v", gotPrimaryKeys, wantPrimaryKeys)
	}
}

func assertStatementTimeIndex(t *testing.T, db *DB) {
	t.Helper()

	rows, err := db.sqlDB.Query("PRAGMA index_info(idx_statement_account_time)")
	if err != nil {
		t.Fatalf("inspect statement time index: %v", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close statement index rows: %v", err)
		}
	}()

	var got []string
	for rows.Next() {
		var sequence, columnID int
		var name string
		if err := rows.Scan(&sequence, &columnID, &name); err != nil {
			t.Fatalf("scan statement time index: %v", err)
		}
		got = append(got, name)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate statement time index: %v", err)
	}
	want := []string{"account_id", "time_unix"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("statement time index columns = %v, want %v", got, want)
	}
}
