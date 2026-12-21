package database

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/xray"
)

// TestCopyAllModelsIntoSQLite exercises the same AutoMigrate + copyTable
// machinery that ExportPostgresToSQLite relies on, but with a SQLite source so
// it needs no external database. The Postgres source path uses identical gorm
// reads (see MigrateData), so this validates the destination-side copy.
func TestCopyAllModelsIntoSQLite(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.db")
	dstPath := filepath.Join(dir, "dst.db")

	src, err := gorm.Open(sqlite.Open(srcPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	defer closeGorm(src)
	for _, m := range migrationModels() {
		if err := src.AutoMigrate(m); err != nil {
			t.Fatalf("automigrate src %T: %v", m, err)
		}
	}

	// Seed a few rows across parent/child tables and a composite-PK table.
	if err := src.Create(&model.User{Username: "admin", Password: "x"}).Error; err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := src.Create(&model.Inbound{UserId: 1, Remark: "in", Port: 443, Protocol: "vless", Tag: "inbound-443"}).Error; err != nil {
		t.Fatalf("seed inbound: %v", err)
	}
	if err := src.Create(&xray.ClientTraffic{InboundId: 1, Email: "a@b.c", Enable: true, Up: 10, Down: 20}).Error; err != nil {
		t.Fatalf("seed traffic: %v", err)
	}

	dst, err := gorm.Open(sqlite.Open(dstPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	defer closeGorm(dst)
	if err := copyAllModels(src, dst); err != nil {
		t.Fatalf("copyAllModels: %v", err)
	}

	for _, tc := range []struct {
		model any
		want  int64
	}{
		{&model.User{}, 1},
		{&model.Inbound{}, 1},
		{&xray.ClientTraffic{}, 1},
	} {
		var got int64
		if err := dst.Model(tc.model).Count(&got).Error; err != nil {
			t.Fatalf("count %T: %v", tc.model, err)
		}
		if got != tc.want {
			t.Errorf("%T: got %d rows, want %d", tc.model, got, tc.want)
		}
	}

	// Spot-check a copied value survived the round-trip.
	var ct xray.ClientTraffic
	if err := dst.Where("email = ?", "a@b.c").First(&ct).Error; err != nil {
		t.Fatalf("read back traffic: %v", err)
	}
	if ct.Up != 10 || ct.Down != 20 || !ct.Enable {
		t.Errorf("traffic mismatch: %+v", ct)
	}
}

// TestDumpAndRestoreSQLiteRoundTrip dumps a seeded SQLite db to .dump text and
// rebuilds it, asserting the row survives.
func TestDumpAndRestoreSQLiteRoundTrip(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.db")
	dumpPath := filepath.Join(dir, "out.dump")
	dstPath := filepath.Join(dir, "rebuilt.db")

	src, err := gorm.Open(sqlite.Open(srcPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	if err := src.AutoMigrate(&model.Setting{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	if err := src.Create(&model.Setting{Key: "secret", Value: "o'brien \"quote\""}).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	if sqlDB, _ := src.DB(); sqlDB != nil {
		sqlDB.Close()
	}

	if err := DumpSQLite(srcPath, dumpPath); err != nil {
		t.Fatalf("DumpSQLite: %v", err)
	}
	if fi, err := os.Stat(dumpPath); err != nil || fi.Size() == 0 {
		t.Fatalf("dump missing/empty: %v", err)
	}
	if err := RestoreSQLite(dumpPath, dstPath); err != nil {
		t.Fatalf("RestoreSQLite: %v", err)
	}

	dst, err := gorm.Open(sqlite.Open(dstPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	defer closeGorm(dst)
	var s model.Setting
	if err := dst.Where("key = ?", "secret").First(&s).Error; err != nil {
		t.Fatalf("read back: %v", err)
	}
	if s.Value != "o'brien \"quote\"" {
		t.Errorf("value mismatch after round-trip: %q", s.Value)
	}
}

// closeGorm closes the underlying *sql.DB so Windows can delete the temp file.
func closeGorm(db *gorm.DB) {
	if db == nil {
		return
	}
	if s, err := db.DB(); err == nil {
		s.Close()
	}
}

func TestRestoreSQLiteWritesNoFileOutsideDestination(t *testing.T) {
	cases := []struct {
		name      string
		statement string
	}{
		{"attach", "ATTACH DATABASE '%s' AS x; CREATE TABLE x.t (a); INSERT INTO x.t VALUES (1);"},
		{"vacuum into", "CREATE TABLE t (a); VACUUM INTO '%s';"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			outside := filepath.Join(t.TempDir(), "outside.db")
			dumpPath := filepath.Join(dir, "in.dump")
			script := "PRAGMA foreign_keys=OFF;\n" + fmt.Sprintf(tc.statement, outside) + "\n"
			if err := os.WriteFile(dumpPath, []byte(script), 0o600); err != nil {
				t.Fatalf("write dump: %v", err)
			}

			err := RestoreSQLite(dumpPath, filepath.Join(dir, "rebuilt.db"))
			if err == nil {
				t.Fatal("RestoreSQLite accepted a dump that writes another database file")
			}
			if !strings.Contains(err.Error(), "too many attached databases") {
				t.Fatalf("restore failed for another reason: %v", err)
			}
			if _, statErr := os.Stat(outside); !os.IsNotExist(statErr) {
				t.Fatalf("restore created %s (stat err %v)", outside, statErr)
			}
		})
	}
}

func TestDumpAndRestoreSQLiteHandlesNulBytesAndPreservesFollowingRows(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "src.db")
	dumpPath := filepath.Join(dir, "out.dump")
	dstPath := filepath.Join(dir, "rebuilt.db")

	src, err := gorm.Open(sqlite.Open(srcPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	sqlDB, err := src.DB()
	if err != nil {
		t.Fatalf("src.DB: %v", err)
	}
	ctx := context.Background()
	if _, err := sqlDB.ExecContext(ctx, `CREATE TABLE blobs (id INTEGER PRIMARY KEY, raw BLOB, note TEXT); CREATE TABLE tail_rows (k TEXT PRIMARY KEY, v TEXT);`); err != nil {
		t.Fatalf("create tables: %v", err)
	}
	wantBlob := []byte("valid-utf8\x00after-nul")
	wantText := "prefix\x00suffix'quote"
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO blobs (id, raw, note) VALUES (1, ?, ?)`, wantBlob, wantText); err != nil {
		t.Fatalf("insert blob: %v", err)
	}
	if _, err := sqlDB.ExecContext(ctx, `INSERT INTO tail_rows (k, v) VALUES ('survives', 'yes')`); err != nil {
		t.Fatalf("insert tail row: %v", err)
	}
	sqlDB.Close()

	dumpBytes, err := DumpSQLiteToBytes(srcPath)
	if err != nil {
		t.Fatalf("DumpSQLiteToBytes: %v", err)
	}
	if bytes.IndexByte(dumpBytes, 0) >= 0 {
		t.Fatal("SQLite dump contains a raw NUL byte that would truncate sqlite3_exec on restore")
	}
	if !bytes.Contains(dumpBytes, []byte("X'")) {
		t.Fatal("SQLite dump must encode BLOB and NUL-bearing TEXT as hex literals")
	}
	if err := os.WriteFile(dumpPath, dumpBytes, 0o600); err != nil {
		t.Fatalf("write dump: %v", err)
	}
	if err := RestoreSQLite(dumpPath, dstPath); err != nil {
		t.Fatalf("RestoreSQLite: %v", err)
	}

	dst, err := gorm.Open(sqlite.Open(dstPath), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	defer closeGorm(dst)
	dstSQL, err := dst.DB()
	if err != nil {
		t.Fatalf("dst.DB: %v", err)
	}
	var gotBlob []byte
	var gotText string
	if err := dstSQL.QueryRowContext(ctx, `SELECT raw, note FROM blobs WHERE id = 1`).Scan(&gotBlob, &gotText); err != nil {
		t.Fatalf("read restored blob: %v", err)
	}
	if !bytes.Equal(gotBlob, wantBlob) {
		t.Fatalf("restored blob = %q, want %q", gotBlob, wantBlob)
	}
	var blobType, textType string
	if err := dstSQL.QueryRowContext(ctx, `SELECT typeof(raw), typeof(note) FROM blobs WHERE id = 1`).Scan(&blobType, &textType); err != nil {
		t.Fatalf("typeof restored columns: %v", err)
	}
	if blobType != "blob" || textType != "text" {
		t.Fatalf("restored storage classes = %s/%s, want blob/text", blobType, textType)
	}
	if gotText != wantText {
		t.Fatalf("restored text = %q, want %q", gotText, wantText)
	}
	var tailVal string
	if err := dstSQL.QueryRowContext(ctx, `SELECT v FROM tail_rows WHERE k = 'survives'`).Scan(&tailVal); err != nil || tailVal != "yes" {
		t.Fatalf("row following NUL-bearing table was lost: val=%q err=%v", tailVal, err)
	}
}
