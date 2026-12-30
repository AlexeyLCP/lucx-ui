package database

import (
	"reflect"
	"testing"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestMigrationModelsMatchPanelModels(t *testing.T) {
	names := func(models []any) map[string]bool {
		set := make(map[string]bool, len(models))
		for _, m := range models {
			set[reflect.TypeOf(m).Elem().Name()] = true
		}
		return set
	}
	panel := names(allModels())
	migration := names(migrationModels())

	for name := range panel {
		if !migration[name] {
			t.Errorf("model %s is in allModels but missing from migrationModels: cross-db migration silently drops its rows", name)
		}
	}
	for name := range migration {
		if !panel[name] {
			t.Errorf("model %s is in migrationModels but missing from allModels: its table never exists on a live panel", name)
		}
	}
	for _, required := range []string{"AwgOutbound", "SidecarOutbound"} {
		if !panel[required] || !migration[required] {
			t.Errorf("model %s must be present in both allModels and migrationModels", required)
		}
	}
}

func TestCopyAllModels_IncludesAwgAndSidecarOutbounds(t *testing.T) {
	src, err := gorm.Open(sqlite.Open(t.TempDir()+"/src.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open src: %v", err)
	}
	t.Cleanup(func() { closeGorm(src) })
	for _, m := range allModels() {
		if err := src.AutoMigrate(m); err != nil {
			t.Fatalf("automigrate %T: %v", m, err)
		}
	}
	if err := src.Create(&model.AwgOutbound{Tag: "awg-out-1", Enable: true, Settings: `{"endpoint":"1.2.3.4:51820"}`}).Error; err != nil {
		t.Fatalf("seed AwgOutbound: %v", err)
	}
	if err := src.Create(&model.SidecarOutbound{Tag: "naive-out-1", Protocol: "naive", Enable: true, Settings: `{"host":"example.com","port":443}`}).Error; err != nil {
		t.Fatalf("seed SidecarOutbound: %v", err)
	}

	dst, err := gorm.Open(sqlite.Open(t.TempDir()+"/dst.db"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open dst: %v", err)
	}
	t.Cleanup(func() { closeGorm(dst) })
	if err := copyAllModels(src, dst); err != nil {
		t.Fatalf("copyAllModels: %v", err)
	}

	var awgGot model.AwgOutbound
	if err := dst.Where("tag = ?", "awg-out-1").First(&awgGot).Error; err != nil {
		t.Fatalf("AwgOutbound missing after copyAllModels: %v", err)
	}
	var scGot model.SidecarOutbound
	if err := dst.Where("tag = ?", "naive-out-1").First(&scGot).Error; err != nil {
		t.Fatalf("SidecarOutbound missing after copyAllModels: %v", err)
	}
}
