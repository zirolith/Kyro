package postgres

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsOrdersByVersion(t *testing.T) {
	fsys := fstest.MapFS{
		"000002_second.sql": {Data: []byte("SELECT 2;")},
		"000001_first.sql":  {Data: []byte("SELECT 1;")},
		"README.md":         {Data: []byte("not a migration")},
	}

	migrations, err := loadMigrations(fsys)
	if err != nil {
		t.Fatalf("loadMigrations() error = %v", err)
	}
	if len(migrations) != 2 {
		t.Fatalf("len(migrations) = %d, want 2", len(migrations))
	}
	if migrations[0].version != 1 || migrations[0].name != "first" {
		t.Errorf("first migration = %+v", migrations[0])
	}
	if migrations[1].version != 2 || migrations[1].name != "second" {
		t.Errorf("second migration = %+v", migrations[1])
	}
	if migrations[0].checksum == "" {
		t.Error("checksum is empty")
	}
}

func TestLoadMigrationsRejectsInvalidFilename(t *testing.T) {
	fsys := fstest.MapFS{
		"bad-name.sql": {Data: []byte("SELECT 1;")},
	}

	_, err := loadMigrations(fsys)
	if err == nil {
		t.Fatal("loadMigrations() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "invalid migration filename") {
		t.Errorf("error = %q", err)
	}
}

func TestLoadMigrationsRejectsDuplicateVersion(t *testing.T) {
	fsys := fstest.MapFS{
		"000001_first.sql": {Data: []byte("SELECT 1;")},
		"000001_again.sql": {Data: []byte("SELECT 2;")},
	}

	_, err := loadMigrations(fsys)
	if err == nil {
		t.Fatal("loadMigrations() error = nil, want error")
	}
	if !strings.Contains(err.Error(), "duplicate migration version") {
		t.Errorf("error = %q", err)
	}
}
