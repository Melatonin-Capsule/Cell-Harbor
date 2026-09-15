package db

import (
	"path/filepath"
	"testing"
)

func TestCheckSchema(t *testing.T) {
	if err := Init(filepath.Join(t.TempDir(), "schema.db")); err != nil {
		t.Fatalf("Init: %v", err)
	}
	sqlDB, err := DB.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = sqlDB.Close()
		DB = nil
	})
	if !DB.Migrator().HasTable(&Device{}) {
		t.Fatal("device table missing after initialization")
	}
	if !DB.Migrator().HasColumn(&Device{}, "imei") {
		t.Fatal("device IMEI column missing after initialization")
	}
}
