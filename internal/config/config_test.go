package config

import (
	"strings"
	"testing"
)

func TestEngineDefaultSearchRoutes(t *testing.T) {
	tests := []struct {
		engine string
		want   string
	}{
		{"woocommerce", "https://shop.example.lv/?s=406Z&post_type=product"},
		{"opencart", "https://shop.example.lv/index.php?route=product/search&search=406Z"},
		{"magento2", "https://shop.example.lv/catalogsearch/result/?q=406Z"},
		{"prestashop", "https://shop.example.lv/search?controller=search&s=406Z"},
		{"shopify", "https://shop.example.lv/search?q=406Z&type=product"},
		{"bitrix", "https://shop.example.lv/search/?q=406Z"},
	}
	for _, tc := range tests {
		t.Run(tc.engine, func(t *testing.T) {
			s := Store{Name: "test", Domain: "shop.example.lv", Engine: tc.engine, Country: "LV"}
			if err := s.Validate(); err != nil {
				t.Fatal(err)
			}
			got, err := s.SearchURL("406Z", "406Z", "", "")
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCustomSearchTemplateOverridesEngineDefault(t *testing.T) {
	s := Store{Name: "test", Domain: "shop.example.lv", Engine: "woocommerce", Country: "LV", SearchTemplate: "https://shop.example.lv/catalog/?term={query}"}
	got, err := s.SearchURL("406Z 45/72", "406Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "term=406Z+45%2F72") {
		t.Fatalf("unexpected URL: %s", got)
	}
}

func TestVerifiedLatvianStoreManifests(t *testing.T) {
	stores, err := LoadStores("../../examples/stores")
	if err != nil {
		t.Fatal(err)
	}
	if len(stores) != 10 {
		t.Fatalf("expected 10 verified manifests, got %d", len(stores))
	}
	byDomain := map[string]Store{}
	for _, store := range stores {
		byDomain[store.Domain] = store
		if !store.Enabled {
			t.Errorf("%s should be enabled after live verification", store.Domain)
		}
		if _, err := store.SearchURL("zv45", "", "", ""); err != nil {
			t.Errorf("%s search URL: %v", store.Domain, err)
		}
	}
	if byDomain["mfr.lv"].Engine != "woocommerce" || len(byDomain["mfr.lv"].ExtraQueries) != 6 || byDomain["mfr.lv"].BulkTemplate == "" {
		t.Errorf("mfr-specific Store API metadata missing: %+v", byDomain["mfr.lv"])
	}
	if byDomain["helmand.lv"].DelayMS != 250 || byDomain["prof.lv"].DelayMS < 1000 || byDomain["kursi.lv"].DelayMS < 2000 {
		t.Error("store-specific polite request pacing was not loaded")
	}
}
