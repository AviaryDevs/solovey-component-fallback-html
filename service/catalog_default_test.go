//go:build !minimal

package service

import "testing"

func TestCatalogDefaultAndExplicitOverride(t *testing.T) {
	s := &Service{}
	if got := s.templateCatalogURL(); got != defaultRemoteTemplateCatalogURL {
		t.Fatalf("catalog default = %q", got)
	}
	const override = "https://example.test/catalog.json"
	s.remoteCatalogURL = "  " + override + "  "
	if got := s.templateCatalogURL(); got != override {
		t.Fatalf("explicit catalog = %q", got)
	}
}
