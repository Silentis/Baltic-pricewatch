package matcher

import (
	"testing"

	"github.com/baltic-pricewatch/baltic-pricewatch/internal/db"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/engine"
)

func TestVariantMismatchIsRejected(t *testing.T) {
	p := db.Product{SKU: "406Z", Brand: "Kurzemes Atslēga", Family: "ZV45", BaseCode: "406Z", Title: "Iemontējamā slēdzene 406Z 45/72", Category: "iemontējamā slēdzene", Cylinder: "bez cil.meh.", Backset: "45/72"}
	c := engine.Candidate{Title: "Iemontējamā slēdzene 406C 45/72", URL: "https://shop.example/item"}
	r := Match(p, c)
	if r.Accepted || !r.HardMismatch {
		t.Fatalf("expected 406C to be rejected as a hard mismatch, got %+v", r)
	}
}

func TestExactProductSpecificationMatches(t *testing.T) {
	p := db.Product{SKU: "406Z", Brand: "Kurzemes Atslēga", Family: "ZV45", BaseCode: "406Z", Title: "Iemontējamā slēdzene 406Z 45/72 bez cil.meh.", Category: "iemontējamā slēdzene", Cylinder: "bez cil.meh.", Backset: "45/72"}
	c := engine.Candidate{Title: "Kurzemes Atslēga iemontējamā slēdzene 406Z 45/72 bez cil.meh.", URL: "https://shop.example/item"}
	r := Match(p, c)
	if !r.Accepted {
		t.Fatalf("expected exact product match, got %+v", r)
	}
}

func TestVariantSuffixMustMatchExactly(t *testing.T) {
	tests := []struct {
		name     string
		wantCode string
		gotTitle string
	}{
		{"short code does not match suffixed variant", "406C", "Lock body 406C-35802/2 45/72"},
		{"different letter variant is rejected", "406C", "Lock body 406Z 45/72"},
		{"suffixed code does not match short code", "406C-35802/2", "Lock body 406C 45/72"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := db.Product{SKU: "master", BaseCode: tc.wantCode, Title: "Mortise lock " + tc.wantCode}
			c := engine.Candidate{Title: tc.gotTitle}
			r := Match(p, c)
			if r.Accepted || !r.HardMismatch {
				t.Fatalf("expected hard mismatch for %q vs %q, got %+v", tc.wantCode, tc.gotTitle, r)
			}
		})
	}
}

func TestExactEANOutranksDescriptionAndKitScope(t *testing.T) {
	p := db.Product{SKU: "MFR-406Z", EAN: "4750000000000", BaseCode: "406Z", Title: "Door lock 406Z", KitScope: "kit"}
	c := engine.Candidate{SKU: "retailer-sku", EAN: "4750000000000", Title: "Door lock kit 406Z"}
	r := Match(p, c)
	if !r.Accepted || r.Score < 150 {
		t.Fatalf("expected exact EAN to dominate matching, got %+v", r)
	}
}

func TestCrossLanguageBalticLockTerms(t *testing.T) {
	for _, title := range []string{"įleidžiama spyna 406Z", "süvislukk 406Z", "iemontējamā slēdzene 406Z"} {
		p := db.Product{SKU: "406Z", BaseCode: "406Z", Title: "Mortise lock 406Z"}
		c := engine.Candidate{Title: title}
		if got := Match(p, c); !got.Accepted {
			t.Fatalf("expected cross-language term %q to match, got %+v", title, got)
		}
	}
}

func TestExactSKUIsHighPriority(t *testing.T) {
	p := db.Product{SKU: "MFR-406Z", BaseCode: "406Z", Title: "Mortise lock 406Z", KitScope: "kit"}
	c := engine.Candidate{SKU: "MFR-406Z", Title: "Lock 406Z"}
	r := Match(p, c)
	if !r.Accepted || r.Score < 100 {
		t.Fatalf("expected exact SKU to be high-priority evidence, got %+v", r)
	}
}
