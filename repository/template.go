//go:build !minimal

package repository

import (
	"time"

	"github.com/AviaryDevs/solovey-component-fallback-html/domain"
	"gorm.io/gorm"
)

func SeedBuiltInTemplateSources(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	now := time.Now().Unix()
	for _, definition := range domain.BuiltInTemplates() {
		source := domain.TemplateSource{TemplateID: definition.ID}
		if err := db.Where("template_id = ?", definition.ID).Assign(domain.TemplateSource{
			TemplateID:         definition.ID,
			Name:               definition.Name,
			Source:             definition.Source,
			License:            definition.License,
			ContentTypeProfile: definition.ContentTypeProfile,
			Installed:          true,
			CreatedAt:          now,
			UpdatedAt:          now,
		}).FirstOrCreate(&source).Error; err != nil {
			return err
		}
	}
	return nil
}
