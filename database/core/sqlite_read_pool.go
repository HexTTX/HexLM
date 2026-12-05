package core

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"hexlm/config"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// sqliteReadWritePool separates pure SELECT reads onto a read-only SQLite connection pool while
// keeping all writes, transactions, PRAGMAs, and DDL on the single writer connection.
// In WAL mode SQLite allows concurrent readers alongside one active writer without locking readers
// behind the single writer connection.
type sqliteReadWritePool struct {
	writer *sql.DB
	reader *sql.DB

	closeOnce sync.Once
}

var (
	_ gorm.ConnPool         = (*sqliteReadWritePool)(nil)
	_ gorm.ConnPoolBeginner = (*sqliteReadWritePool)(nil)
	_ gorm.GetDBConnector   = (*sqliteReadWritePool)(nil)
)

func (p *sqliteReadWritePool) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	return p.writer.PrepareContext(ctx, query)
}

func (p *sqliteReadWritePool) ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error) {
	return p.writer.ExecContext(ctx, query, args...)
}

func (p *sqliteReadWritePool) QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error) {
	if p.reader != nil && shouldRouteToSQLiteReadPool(query) {
		return p.reader.QueryContext(ctx, query, args...)
	}
	return p.writer.QueryContext(ctx, query, args...)
}

func (p *sqliteReadWritePool) QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row {
	if p.reader != nil && shouldRouteToSQLiteReadPool(query) {
		return p.reader.QueryRowContext(ctx, query, args...)
	}
	return p.writer.QueryRowContext(ctx, query, args...)
}

func (p *sqliteReadWritePool) BeginTx(ctx context.Context, opts *sql.TxOptions) (gorm.ConnPool, error) {
	return p.writer.BeginTx(ctx, opts)
}

func (p *sqliteReadWritePool) GetDBConn() (*sql.DB, error) {
	return p.writer, nil
}

func (p *sqliteReadWritePool) closeReader() {
	p.closeOnce.Do(func() {
		if p.reader != nil {
			_ = p.reader.Close()
		}
	})
}

// shouldRouteToSQLiteReadPool returns true only for read-only SELECT/WITH queries outside
// transactions that cannot mutate state or return written rows.
func shouldRouteToSQLiteReadPool(query string) bool {
	trimmed := strings.TrimSpace(query)
	if trimmed == "" {
		return false
	}
	upper := strings.ToUpper(trimmed)
	if !strings.HasPrefix(upper, "SELECT") && !strings.HasPrefix(upper, "WITH") {
		return false
	}
	// Reject queries that may mutate state, request row locks, or run PRAGMA/RETURNING clauses.
	for _, kw := range []string{
		"RETURNING", "FOR UPDATE", "INSERT", "UPDATE", "DELETE", "REPLACE",
		"PRAGMA", "VACUUM", "ATTACH", "DETACH", "CREATE ", "DROP ", "ALTER ", "REINDEX",
	} {
		if strings.Contains(upper, kw) {
			return false
		}
	}
	return true
}

func attachSQLiteReadPool(db *gorm.DB, dbCfg config.DatabaseConfig) error {
	if db == nil || !isSQLiteDatabase(dbCfg.Type) {
		return nil
	}
	if sqliteJournalMode(dbCfg.SQLiteJournalMode) != "WAL" {
		return nil
	}
	if _, alreadyWrapped := db.Config.ConnPool.(*sqliteReadWritePool); alreadyWrapped {
		return nil
	}

	basePath := sqliteFileBasePath(db, dbCfg)
	if basePath == "" {
		return nil
	}

	writer, err := db.DB()
	if err != nil {
		return err
	}

	reader, err := sql.Open(sqlite.DriverName, sqliteReadOnlyDSN(basePath, dbCfg))
	if err != nil {
		return fmt.Errorf("open sqlite read pool: %w", err)
	}

	maxReaders := min(4, max(2, runtime.NumCPU()))
	reader.SetMaxOpenConns(maxReaders)
	reader.SetMaxIdleConns(min(2, maxReaders))
	reader.SetConnMaxLifetime(2 * time.Hour)
	reader.SetConnMaxIdleTime(10 * time.Minute)

	if err := reader.Ping(); err != nil {
		_ = reader.Close()
		return fmt.Errorf("ping sqlite read pool: %w", err)
	}

	pool := &sqliteReadWritePool{writer: writer, reader: reader}
	db.Config.ConnPool = pool
	if db.Statement != nil {
		db.Statement.ConnPool = pool
	}
	return nil
}

// sqliteFileBasePath returns the underlying file path for file-backed SQLite databases, or ""
// for in-memory databases where a second read-only connection pool is not applicable.
func sqliteFileBasePath(db *gorm.DB, dbCfg config.DatabaseConfig) string {
	raw := strings.TrimSpace(dbCfg.Path)
	if dialector, ok := db.Dialector.(*sqlite.Dialector); ok && strings.TrimSpace(dialector.DSN) != "" {
		raw = strings.TrimSpace(dialector.DSN)
	} else if raw != "" {
		raw = config.ResolvePath(raw)
	}
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(raw)
	if lower == ":memory:" || strings.Contains(lower, "mode=memory") || strings.Contains(lower, "file::memory:") {
		return ""
	}
	if idx := strings.IndexByte(raw, '?'); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}

func sqliteReadOnlyDSN(basePath string, dbCfg config.DatabaseConfig) string {
	busyTimeoutMS := dbCfg.SQLiteBusyTimeoutMS
	if busyTimeoutMS <= 0 {
		busyTimeoutMS = 5000
	}
	// Keep per-reader pager cache modest (4 MiB) so up to 4 readers fit comfortably inside 384m containers.
	readCacheSize := -4000
	if dbCfg.SQLiteCacheSize < 0 && dbCfg.SQLiteCacheSize > readCacheSize {
		readCacheSize = dbCfg.SQLiteCacheSize
	}

	params := url.Values{}
	params.Add("_pragma", "query_only=ON")
	params.Add("_pragma", fmt.Sprintf("busy_timeout=%d", busyTimeoutMS))
	params.Add("_pragma", fmt.Sprintf("cache_size=%d", readCacheSize))
	return basePath + "?" + params.Encode()
}
