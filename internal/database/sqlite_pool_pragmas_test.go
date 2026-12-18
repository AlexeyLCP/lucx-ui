package database

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// TestSQLitePoolAppliesPragmasToEveryConnection verifies that per-connection
// SQLite PRAGMAs (cache_size, temp_store, busy_timeout) are applied via the
// driver ConnectHook to every connection in the pool, not only the first one,
// and that CloseDB is idempotent while subsequent queries fail gracefully.
func TestSQLitePoolAppliesPragmasToEveryConnection(t *testing.T) {
	t.Setenv("XUI_DB_CACHE_MB", "16")
	t.Setenv("XUI_DB_MMAP_MB", "64")
	dbPath := filepath.Join(t.TempDir(), "pool-pragmas.db")
	if err := InitDB(dbPath); err != nil {
		t.Fatalf("InitDB: %v", err)
	}
	t.Cleanup(func() { _ = CloseDB() })

	sqlDB, err := GetDB().DB()
	if err != nil {
		t.Fatalf("sqlDB: %v", err)
	}

	// Hold 3 distinct pooled connections open simultaneously so database/sql
	// must dial fresh connections beyond the initial one.
	ctx := context.Background()
	conns := make([]*sql.Conn, 3)
	for i := range conns {
		c, err := sqlDB.Conn(ctx)
		if err != nil {
			t.Fatalf("acquire conn %d: %v", i, err)
		}
		conns[i] = c
	}
	defer func() {
		for _, c := range conns {
			if c != nil {
				_ = c.Close()
			}
		}
	}()

	for i, c := range conns {
		var cacheSize int
		if err := c.QueryRowContext(ctx, "PRAGMA cache_size;").Scan(&cacheSize); err != nil {
			t.Fatalf("conn %d PRAGMA cache_size: %v", i, err)
		}
		if cacheSize != -16*1024 {
			t.Errorf("conn %d cache_size = %d, want %d", i, cacheSize, -16*1024)
		}

		var tempStore int
		if err := c.QueryRowContext(ctx, "PRAGMA temp_store;").Scan(&tempStore); err != nil {
			t.Fatalf("conn %d PRAGMA temp_store: %v", i, err)
		}
		if tempStore != 2 { // 2 == MEMORY
			t.Errorf("conn %d temp_store = %d, want 2 (MEMORY)", i, tempStore)
		}

		var busyTimeout int
		if err := c.QueryRowContext(ctx, "PRAGMA busy_timeout;").Scan(&busyTimeout); err != nil {
			t.Fatalf("conn %d PRAGMA busy_timeout: %v", i, err)
		}
		if busyTimeout != 10000 {
			t.Errorf("conn %d busy_timeout = %d, want 10000", i, busyTimeout)
		}
	}

	// Release checked-out connections before closing the DB.
	for i, c := range conns {
		_ = c.Close()
		conns[i] = nil
	}

	if err := CloseDB(); err != nil {
		t.Fatalf("CloseDB: %v", err)
	}
	// Repeated CloseDB must be a safe no-op and queries on the closed pool must
	// return an error rather than panicking with nil dereference.
	if err := CloseDB(); err != nil {
		t.Fatalf("second CloseDB: %v", err)
	}
	var one int
	if err := GetDB().Raw("SELECT 1").Scan(&one).Error; err == nil {
		t.Fatal("expected query after CloseDB to return error")
	}
}
