package storage

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	gormlogger "gorm.io/gorm/logger"
)

const sqliteBusyTimeoutMilliseconds = 5000

// DB owns a SQLite connection pool and serializes application writes. WAL mode
// permits readers to use other connections while a write transaction is open.
type DB struct {
	orm     *gorm.DB
	sqlDB   *sql.DB
	writeMu sync.Mutex
}

// Open opens a file-backed SQLite database with foreign keys, WAL, and a busy
// timeout enabled. It does not change the schema; call Migrate before use.
func Open(ctx context.Context, path string) (*DB, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("database path is required")
	}
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("resolve database path: %w", err)
	}
	path = absolutePath
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("create database directory: %w", err)
	}

	orm, err := gorm.Open(sqlite.Open(sqliteDSN(path)), &gorm.Config{
		Logger: gormlogger.Default.LogMode(gormlogger.Silent),
	})
	if err != nil {
		return nil, fmt.Errorf("open SQLite database: %w", err)
	}

	sqlDB, err := orm.DB()
	if err != nil {
		return nil, fmt.Errorf("access SQLite connection pool: %w", err)
	}
	// Multiple connections are required for WAL readers. writeMu permits only
	// one application write transaction at a time.
	sqlDB.SetMaxOpenConns(4)
	sqlDB.SetMaxIdleConns(4)

	if err := sqlDB.PingContext(ctx); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("connect to SQLite database: %w", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = sqlDB.Close()
		return nil, fmt.Errorf("restrict database permissions: %w", err)
	}

	return &DB{orm: orm, sqlDB: sqlDB}, nil
}

func sqliteDSN(path string) string {
	uri := &url.URL{Scheme: "file", Path: path}
	query := uri.Query()
	query.Set("_foreign_keys", "on")
	query.Set("_busy_timeout", fmt.Sprintf("%d", sqliteBusyTimeoutMilliseconds))
	query.Set("_journal_mode", "WAL")
	query.Set("_txlock", "immediate")
	uri.RawQuery = query.Encode()
	return uri.String()
}

// Migrate creates or updates GORM-managed tables. AutoMigrate is safe to run
// repeatedly and never serves as a substitute for backing up financial data.
func (d *DB) Migrate(ctx context.Context) error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()

	return d.orm.WithContext(ctx).AutoMigrate(
		&Account{},
		&StatementItem{},
		&StatementRange{},
	)
}

// Close releases all SQLite connections.
func (d *DB) Close() error {
	return d.sqlDB.Close()
}

func (d *DB) writeTx(ctx context.Context, fn func(*gorm.DB) error) error {
	d.writeMu.Lock()
	defer d.writeMu.Unlock()

	return d.orm.WithContext(ctx).Transaction(fn)
}
