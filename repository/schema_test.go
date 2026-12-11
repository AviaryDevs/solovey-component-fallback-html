//go:build !minimal

package repository

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/AviaryDevs/solovey-component-fallback-html/domain"
	"github.com/AviaryDevs/solovey-component-fallback-html/service"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestRepositoryPreservesExistingSchemaAndRollsBackOnTheAdmittedDatabase(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "fallback.db")), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	connection, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if err := db.Exec("CREATE TABLE fallback_html_node_endpoints (id INTEGER PRIMARY KEY)").Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := EnsureSchema(db); err != nil {
			t.Fatal(err)
		}
	}
	migrator := db.Migrator()
	if migrator.HasTable("fallback_html_node_endpoints") || !migrator.HasIndex(&domain.Site{}, "idx_fallback_html_sites_enabled") {
		t.Fatal("the migration did not retain the existing table and index policy")
	}
	store := New(db, nil, nil).WithContext(context.Background())
	var templateCount int64
	if err := db.Model(&domain.TemplateSource{}).Count(&templateCount).Error; err != nil || templateCount != int64(len(domain.BuiltInTemplates())) || templateCount == 0 {
		t.Fatalf("templates after repeated migration = %d, error = %v", templateCount, err)
	}
	for _, definition := range domain.BuiltInTemplates() {
		var seed domain.TemplateSource
		if err := db.Where("template_id = ?", definition.ID).First(&seed).Error; err != nil || !seed.Installed || seed.Name != definition.Name {
			t.Fatalf("seed metadata for %q = %+v, error = %v", definition.ID, seed, err)
		}
	}
	rolledBack := errors.New("cancel site change")
	site := domain.Site{Name: "still private"}
	if err := store.Transaction(func(tx service.Store) error {
		if err := tx.CreateSite(&site); err != nil {
			return err
		}
		return rolledBack
	}); !errors.Is(err, rolledBack) {
		t.Fatalf("transaction returned %v", err)
	}
	if err := store.LoadSite(site.ID, &domain.Site{}); !errors.Is(err, service.ErrRecordNotFound) || !errors.Is(err, gorm.ErrRecordNotFound) {
		t.Fatalf("rolled back site missing classification = %v", err)
	}
	if err := DropSchema(db); err != nil || migrator.HasTable(&domain.Site{}) {
		t.Fatalf("feature schema did not drop: %v", err)
	}
}
