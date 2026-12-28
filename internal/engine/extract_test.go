package engine

import "testing"

func TestExtractJSONLDProduct(t *testing.T) {
	page := []byte(`<html><head><script type="application/ld+json">{"@context":"https://schema.org","@type":"Product","name":"Lock 406Z 45/72","sku":"406Z","gtin13":"4750000000000","offers":{"@type":"Offer","price":"24.90","priceCurrency":"EUR","availability":"https://schema.org/InStock"}}</script></head></html>`)
	got := ExtractProducts(page, "https://shop.example/p/lock")
	if len(got) != 1 {
		t.Fatalf("expected 1 product, got %d", len(got))
	}
	if got[0].SKU != "406Z" || got[0].Price != 24.90 || got[0].Currency != "EUR" {
		t.Fatalf("unexpected candidate: %+v", got[0])
	}
}

func TestSearchLinksExtractsAnchorTextWithoutPanic(t *testing.T) {
	page := []byte(`<html><body><div class="product"><a href="/product/406Z">Kurzemes Atslēga ZV45 406Z iemontējamā slēdzene 45/72</a></div></body></html>`)
	got := SearchLinks(page, "https://shop.example/search?q=406Z")
	if len(got) != 1 {
		t.Fatalf("expected 1 link candidate, got %d: %+v", len(got), got)
	}
	if got[0].URL != "https://shop.example/product/406Z" {
		t.Fatalf("unexpected canonical URL: %q", got[0].URL)
	}
	if got[0].Title != "Kurzemes Atslēga ZV45 406Z iemontējamā slēdzene 45/72" {
		t.Fatalf("unexpected anchor text: %q", got[0].Title)
	}
}

func TestExtractProductsHTMLLinkFallback(t *testing.T) {
	page := []byte(`<html><body><div class="product"><a href="/product/406Z">Iemontējamā slēdzene 406Z 45/72</a></div></body></html>`)
	got := ExtractProducts(page, "https://shop.example/search?q=406Z")
	if len(got) != 1 || got[0].Source != "search-link" {
		t.Fatalf("expected one search-link candidate, got %+v", got)
	}
}

func TestWooCommerceStoreAPIVariablePriceRange(t *testing.T) {
	body := []byte(`[{
		"name":"Lock family 406Z",
		"sku":"",
		"permalink":"https://mfr.lv/product/lock-family-406z/",
		"prices":{"price":"","currency_code":"EUR","currency_minor_unit":2,"price_range":{"min_amount":"2490","max_amount":"3890"}}
	}]`)
	got := ExtractProducts(body, "https://mfr.lv/wp-json/wc/store/v1/products?search=406Z")
	if len(got) != 1 {
		t.Fatalf("expected one variable product, got %+v", got)
	}
	if got[0].SKU != "" || got[0].Price != 24.90 || got[0].PriceMin != 24.90 || got[0].PriceMax != 38.90 || got[0].Currency != "EUR" {
		t.Fatalf("variable price range was not preserved: %+v", got[0])
	}
}

func TestWooCommerceStoreAPIMinorUnitPrice(t *testing.T) {
	body := []byte(`[{"name":"Lock 406C","sku":"406C","permalink":"/product/406c/","prices":{"price":"1250","currency_code":"EUR","currency_minor_unit":2}}]`)
	got := ExtractProducts(body, "https://mfr.lv/wp-json/wc/store/v1/products?search=406C")
	if len(got) != 1 || got[0].Price != 12.50 {
		t.Fatalf("minor-unit price conversion failed: %+v", got)
	}
}
