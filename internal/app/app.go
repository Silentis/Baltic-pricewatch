package app

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/baltic-pricewatch/baltic-pricewatch/internal/config"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/db"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/engine"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/feed"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/matcher"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/report"
)

type Options struct{ ConfigPath, StoresDir string }
type Service struct {
	C      config.App
	DB     *db.DB
	Stores []config.Store
	Client *engine.Client
}

func New(opts Options) (*Service, error) {
	if opts.ConfigPath == "" {
		opts.ConfigPath = "config/app.yaml"
	}
	if opts.StoresDir == "" {
		opts.StoresDir = "config/stores"
	}
	c, err := config.LoadApp(opts.ConfigPath)
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	d, err := db.Open(c.Database)
	if err != nil {
		return nil, err
	}
	stores, err := config.LoadStores(opts.StoresDir)
	if err != nil {
		d.Close()
		return nil, fmt.Errorf("load stores: %w", err)
	}
	for _, s := range stores {
		if err := d.UpsertStore(s.Slug(), s.Name, s.Domain, s.Engine, s.Country, s.Channel, s.Enabled); err != nil {
			d.Close()
			return nil, err
		}
	}
	return &Service{C: c, DB: d, Stores: stores, Client: engine.NewClient(c.RequestTimeout, c.UserAgent, c.MaxBodyBytes)}, nil
}
func (s *Service) Close() { _ = s.DB.Close() }

func Init(dir string) error {
	if dir == "" {
		dir = "."
	}
	for _, p := range []string{"config/stores", "data", "reports", "examples", "docs"} {
		if err := os.MkdirAll(filepath.Join(dir, p), 0755); err != nil {
			return err
		}
	}
	write := func(path, content string) error {
		p := filepath.Join(dir, path)
		if _, err := os.Stat(p); err == nil {
			return nil
		}
		return os.WriteFile(p, []byte(content), 0644)
	}
	if err := write("config/app.yaml", config.SampleAppYAML); err != nil {
		return err
	}
	if err := write("data/products.csv", config.SampleProductsCSV); err != nil {
		return err
	}
	if err := write("config/stores/README.md", "Add one YAML file per retailer. Copy an example from ../../examples and replace the domain and search template. Supported engines: woocommerce, opencart, magento2, prestashop, shopify, bitrix, generic, aggregator and feed. Keep requests polite and only monitor public product information.\n"); err != nil {
		return err
	}
	return nil
}

func (s *Service) ImportProducts(path string) (int, error) {
	if path == "" {
		path = s.C.ProductsFile
	}
	return s.DB.ImportProducts(path)
}

func (s *Service) selfCheckLocal() error {
	if s.Client == nil || s.Client.HTTP == nil {
		return errors.New("HTTP client is unavailable")
	}
	fixture := []byte(`<script type="application/ld+json">{"@type":"Product","name":"Canary 406Z","sku":"406Z","offers":{"price":"12.34","priceCurrency":"EUR"}}</script>`)
	parsed := engine.ExtractProducts(fixture, "https://canary.invalid/product")
	if len(parsed) != 1 || parsed[0].SKU != "406Z" || parsed[0].Price != 12.34 {
		return errors.New("structured-data parser self-test failed")
	}
	return nil
}

func (s *Service) Check(ctx context.Context) error {
	checkCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	fmt.Println("Baltic PriceWatch self-check (10-second live-canary budget)")
	if err := s.selfCheckLocal(); err != nil {
		return err
	}
	fmt.Println("  HTTP client: OK (Go net/http)")
	fmt.Println("  JSON-LD parser: OK (fixture parsed)")
	if len(s.Stores) == 0 {
		fmt.Println("  Store manifests: none configured")
		return nil
	}
	fail := 0
	for _, st := range s.Stores {
		if !st.Enabled {
			fmt.Printf("  %-25s SKIP (disabled)\n", st.Name)
			continue
		}
		if st.Engine == "feed" {
			fmt.Printf("  %-25s INFO (partner feed; run import-feed)\n", st.Name)
			continue
		}
		raw, err := st.SearchURL("test", "test", "", "")
		if err != nil {
			fmt.Printf("  %-25s CONFIG ERROR: %v\n", st.Name, err)
			fail++
			continue
		}
		delay := s.C.DefaultDelay
		if st.DelayMS > 0 {
			delay = time.Duration(st.DelayMS) * time.Millisecond
		}
		r := s.Client.Get(checkCtx, raw, delay, true)
		status := engine.ClassifyHTTP(r)
		if status != "ok" {
			fmt.Printf("  %-25s %s (%s)\n", st.Name, strings.ToUpper(status), raw)
			fail++
			continue
		}
		candidates := engine.ExtractProducts(r.Body, r.URL)
		if len(candidates) == 0 {
			candidates = engine.SearchLinks(r.Body, r.URL)
		}
		n := len(candidates)
		if n == 0 && len(r.Body) > 500 {
			fmt.Printf("  %-25s WARNING: parser found 0 product cards on a non-empty page\n", st.Name)
		} else {
			fmt.Printf("  %-25s OK (HTTP %d, %d candidate cards)\n", st.Name, r.StatusCode, n)
		}
	}
	if fail > 0 {
		return fmt.Errorf("%d store canary(s) need attention", fail)
	}
	return nil
}

func (s *Service) Discover(ctx context.Context, skuFilter string) error {
	if err := s.selfCheckLocal(); err != nil {
		return fmt.Errorf("preflight self-check: %w", err)
	}
	products, err := s.DB.Products()
	if err != nil {
		return err
	}
	if len(products) == 0 {
		return errors.New("product catalogue is empty; run import-products first")
	}
	if skuFilter != "" {
		var filtered []db.Product
		for _, p := range products {
			if strings.EqualFold(p.SKU, skuFilter) {
				filtered = append(filtered, p)
			}
		}
		products = filtered
		if len(products) == 0 {
			return fmt.Errorf("SKU %q not found", skuFilter)
		}
	}
	stores := s.Stores
	if len(stores) == 0 {
		return errors.New("no store manifests configured")
	}
	runID, err := s.DB.StartRun("discover")
	if err != nil {
		return err
	}
	reviewPath := filepath.Join(s.C.ReportsDir, "discovery-review.csv")
	if err := os.MkdirAll(s.C.ReportsDir, 0755); err != nil {
		return err
	}
	rf, err := os.Create(reviewPath)
	if err != nil {
		return err
	}
	defer rf.Close()
	cw := csv.NewWriter(rf)
	defer cw.Flush()
	if st, _ := rf.Stat(); st != nil && st.Size() == 0 {
		_ = cw.Write([]string{"sku", "store", "score", "title", "url", "reasons"})
	}
	found, reviewed, zero, failed, parserWarnings := 0, 0, 0, 0, 0
	for _, p := range products {
		for _, st := range stores {
			if !st.Enabled || st.Engine == "feed" {
				continue
			}
			queries := queryTerms(p)
			for _, extra := range st.ExtraQueries {
				if !containsQuery(queries, extra) {
					queries = append(queries, extra)
				}
			}
			storeFound := false
			storeHealthy := false
			knownAlready := false
			knownURLs, _ := s.DB.URLsForSKU(p.SKU)
			for _, known := range knownURLs {
				if known.Store == st.Slug() && known.URL != "" && known.Status != "broken_url" && known.Status != "parser_zero_cards" && known.Status != "variant_mismatch" {
					knownAlready = true
					break
				}
			}
			if knownAlready {
				fmt.Printf("[URL BOOK] %s / %s already mapped; skipping discovery search\n", p.SKU, st.Name)
				continue
			}
			parserWarning := false
			for _, q := range queries {
				raw, e := st.SearchURL(q, p.SKU, p.EAN, p.Brand)
				if e != nil {
					fmt.Printf("[CONFIG] %s: %v\n", st.Name, e)
					failed++
					break
				}
				delay := s.C.DefaultDelay
				if st.DelayMS > 0 {
					delay = time.Duration(st.DelayMS) * time.Millisecond
				}
				r := s.Client.Get(ctx, raw, delay, true)
				class := engine.ClassifyHTTP(r)
				if class != "ok" {
					fmt.Printf("[%s] %s / %s\n", strings.ToUpper(class), p.SKU, st.Name)
					failed++
					continue
				}
				storeHealthy = true
				candidates := engine.ExtractProducts(r.Body, r.URL)
				if len(candidates) == 0 {
					candidates = engine.SearchLinks(r.Body, r.URL)
				}
				if len(candidates) == 0 && len(r.Body) > 500 {
					parserWarning = true
					fmt.Printf("[PARSER WARNING] %s / %s: non-empty search page produced zero cards\n", p.SKU, st.Name)
				}
				for _, c := range candidates {
					if c.URL == "" || !sameStoreDomain(c.URL, st.Domain) {
						continue
					}
					m := matcher.Match(p, c)
					accepted, hasDecision, e := s.DB.Decision(p.SKU, st.Slug(), c.URL)
					if e != nil {
						continue
					}
					if hasDecision && !accepted {
						continue
					}
					if hasDecision && accepted {
						m.Accepted = true
					}
					if m.Accepted {
						if err := s.DB.AddURL(p.SKU, st.Slug(), c.URL, "verified"); err == nil {
							found++
							storeFound = true
							fmt.Printf("[VERIFIED] %s → %s (%d; %s)\n", p.SKU, st.Name, m.Score, c.URL)
						}
						break
					}
					if m.Score >= 12 && !hasDecision {
						reviewed++
						_ = cw.Write([]string{p.SKU, st.Name, fmt.Sprint(m.Score), c.Title, c.URL, strings.Join(m.Reasons, "; ")})
					}
				}
				if storeFound {
					break
				}
			}
			if parserWarning {
				parserWarnings++
			}
			if !storeFound && storeHealthy {
				status := "genuine_zero"
				if parserWarning {
					status = "parser_zero_cards"
				}
				zero++
				_ = s.DB.RecordObservation(db.Observation{SKU: p.SKU, Store: st.Slug(), URL: "", Title: p.Title, Status: status, Source: "discovery", ObservedAt: time.Now().UTC()})
			}
		}
	}
	cw.Flush()
	summary := fmt.Sprintf("verified=%d review=%d no_match=%d parser_warnings=%d failures=%d", found, reviewed, zero, parserWarnings, failed)
	_ = s.DB.EndRun(runID, "completed", summary)
	fmt.Printf("\nDiscovery complete: %s\nReview queue: %s\n", summary, reviewPath)
	fmt.Println("Review possible matches with: pricewatch confirm --sku SKU --store DOMAIN --url URL")
	return nil
}

func sameStoreDomain(rawURL, domain string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	domain = strings.TrimPrefix(strings.ToLower(domain), "www.")
	return host == domain || strings.HasSuffix(host, "."+domain)
}

func containsQuery(queries []string, value string) bool {
	for _, q := range queries {
		if strings.EqualFold(strings.TrimSpace(q), strings.TrimSpace(value)) {
			return true
		}
	}
	return false
}

func queryTerms(p db.Product) []string {
	vals := []string{p.Brand, p.Family, p.BaseCode, p.SKU, p.EAN}
	seen := map[string]bool{}
	var out []string
	for _, v := range vals {
		v = strings.TrimSpace(v)
		if v != "" && !seen[strings.ToLower(v)] {
			seen[strings.ToLower(v)] = true
			out = append(out, v)
		}
	}
	return out
}

func (s *Service) Track(ctx context.Context, skuFilter string) error {
	if err := s.selfCheckLocal(); err != nil {
		return fmt.Errorf("preflight self-check: %w", err)
	}
	urls, err := s.DB.URLs()
	if err != nil {
		return err
	}
	if skuFilter != "" {
		var filtered []db.URLRecord
		for _, u := range urls {
			if strings.EqualFold(u.SKU, skuFilter) {
				filtered = append(filtered, u)
			}
		}
		urls = filtered
	}
	if len(urls) == 0 {
		return errors.New("no verified URLs found; run discover and confirm product URLs first")
	}
	products := map[string]db.Product{}
	for _, p := range mustProducts(s.DB) {
		products[p.SKU] = p
	}
	runID, err := s.DB.StartRun("track")
	if err != nil {
		return err
	}
	ok, restricted, broken, parserZero := 0, 0, 0, 0
	for _, u := range urls {
		p, exists := products[u.SKU]
		if !exists {
			continue
		}
		st, exists := s.storeBySlug(u.Store)
		if !exists {
			fmt.Printf("[SKIP] manifest missing for %s\n", u.Store)
			continue
		}
		if st.Engine == "feed" {
			fmt.Printf("[SKIP] %s is a partner feed; refresh it with import-feed\n", st.Name)
			continue
		}
		delay := s.C.DefaultDelay
		if st.DelayMS > 0 {
			delay = time.Duration(st.DelayMS) * time.Millisecond
		}
		r := s.Client.Get(ctx, u.URL, delay, false)
		status := engine.ClassifyHTTP(r)
		if status != "ok" {
			s.DB.MarkChecked(u.SKU, u.Store, status)
			_ = s.DB.RecordObservation(db.Observation{SKU: u.SKU, Store: u.Store, URL: u.URL, Title: "", Status: status, Source: "tracking"})
			switch status {
			case "access_restricted":
				restricted++
			case "broken_url":
				broken++
			}
			fmt.Printf("[%s] %s / %s\n", strings.ToUpper(status), u.SKU, st.Name)
			continue
		}
		cs := engine.ExtractProducts(r.Body, r.URL)
		if len(cs) == 0 {
			parserZero++
			s.DB.MarkChecked(u.SKU, u.Store, "parser_zero_cards")
			_ = s.DB.RecordObservation(db.Observation{SKU: u.SKU, Store: u.Store, URL: u.URL, Status: "parser_zero_cards", Source: "tracking"})
			fmt.Printf("[PARSER WARNING] %s / %s: no product cards parsed on non-empty page\n", u.SKU, st.Name)
			continue
		}
		best := -10000
		var chosen engine.Candidate
		variantMismatch := false
		confirmed, hasDecision, _ := s.DB.Decision(u.SKU, u.Store, u.URL)
		for _, c := range cs {
			m := matcher.Match(p, c)
			if m.HardMismatch {
				if hasDecision && confirmed {
					// An explicit human confirmation is the only supported override
					// for a strict variant guard.
					m.HardMismatch = false
					if m.Score < 15 {
						m.Score = 15
					}
				} else {
					variantMismatch = true
					continue
				}
			}
			if m.Score > best {
				best = m.Score
				chosen = c
			}
		}
		if best < 15 {
			parserZero++
			status := "parser_zero_cards"
			if variantMismatch {
				status = "variant_mismatch"
			}
			s.DB.MarkChecked(u.SKU, u.Store, status)
			_ = s.DB.RecordObservation(db.Observation{SKU: u.SKU, Store: u.Store, URL: u.URL, Title: engine.ExtractPageTitle(r.Body), Status: status, Source: "tracking"})
			if variantMismatch {
				fmt.Printf("[VARIANT MISMATCH] %s / %s: parsed page failed full-code/spec guards\n", u.SKU, st.Name)
			} else {
				fmt.Printf("[PARSER WARNING] %s / %s: page parsed but product identity not found\n", u.SKU, st.Name)
			}
			continue
		}
		availability := normalizeAvailability(chosen.Availability)
		obs := db.Observation{SKU: u.SKU, Store: u.Store, URL: u.URL, Title: chosen.Title, Price: chosen.Price, Currency: firstCurrency(chosen.Currency, s.C.Currency), Availability: availability, Status: "ok", Source: chosen.Source, ObservedAt: time.Now().UTC()}
		if chosen.Price <= 0 {
			obs.Status = "price_missing"
		}
		if strings.EqualFold(availability, "out_of_stock") {
			obs.Status = "genuine_zero_stock"
		}
		_ = s.DB.RecordObservation(obs)
		s.DB.MarkChecked(u.SKU, u.Store, obs.Status)
		ok++
		fmt.Printf("[TRACKED] %s / %s: %s %.2f %s\n", u.SKU, st.Name, availability, chosen.Price, obs.Currency)
		if obs.Price > 0 {
			if p.Price4 > 0 && obs.Price < p.Price4 {
				_ = s.DB.AddAlert(u.SKU, u.Store, "undercut_4cena", fmt.Sprintf("%s is below 4.cena (%.2f < %.2f)", u.SKU, obs.Price, p.Price4), obs.Price)
			} else {
				_ = s.DB.ResolveAlert(u.SKU, u.Store, "undercut_4cena")
			}
			if p.MFRPrice > 0 && obs.Price < p.MFRPrice {
				_ = s.DB.AddAlert(u.SKU, u.Store, "undercut_mfr", fmt.Sprintf("%s is below mfr.lv reference (%.2f < %.2f)", u.SKU, obs.Price, p.MFRPrice), obs.Price)
			} else {
				_ = s.DB.ResolveAlert(u.SKU, u.Store, "undercut_mfr")
			}
			if strings.Contains(strings.ToLower(u.Store), "mfr") && p.MFRPrice > 0 && abs(obs.Price-p.MFRPrice) > 0.01 {
				_ = s.DB.AddAlert(u.SKU, u.Store, "website_drift", fmt.Sprintf("%s differs from master mfr.lv price (%.2f vs %.2f)", u.SKU, obs.Price, p.MFRPrice), obs.Price)
			} else {
				_ = s.DB.ResolveAlert(u.SKU, u.Store, "website_drift")
			}
		}
	}
	summary := fmt.Sprintf("tracked=%d restricted=%d broken=%d parser_warnings=%d", ok, restricted, broken, parserZero)
	_ = s.DB.EndRun(runID, "completed", summary)
	fmt.Printf("\nTracking complete: %s\n", summary)
	return nil
}
func mustProducts(d *db.DB) []db.Product { p, _ := d.Products(); return p }
func (s *Service) storeBySlug(slug string) (config.Store, bool) {
	for _, x := range s.Stores {
		if x.Slug() == slug {
			return x, true
		}
	}
	return config.Store{}, false
}
func normalizeAvailability(s string) string {
	v := strings.ToLower(s)
	if strings.Contains(v, "outofstock") || strings.Contains(v, "out_of_stock") || strings.Contains(v, "soldout") || strings.Contains(v, "nav pieejams") || strings.Contains(v, "išparduota") || strings.Contains(v, "läbi müüdud") || strings.Contains(v, "false") {
		return "out_of_stock"
	}
	if strings.Contains(v, "instock") || strings.Contains(v, "in_stock") || strings.Contains(v, "in stock") || strings.Contains(v, "pieejams") || strings.Contains(v, "turime") || strings.Contains(v, "laos") {
		return "in_stock"
	}
	if v == "" {
		return "unknown"
	}
	return v
}
func firstCurrency(v, def string) string {
	if strings.TrimSpace(v) != "" {
		return strings.ToUpper(v)
	}
	return def
}
func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func (s *Service) Confirm(sku, store, url string, accepted bool, reason string) error {
	if sku == "" || store == "" || url == "" {
		return errors.New("sku, store and url are required")
	}
	if err := s.DB.EnsureProductExists(sku); err != nil {
		return err
	}
	slug := store
	if !strings.Contains(store, "_") {
		for _, st := range s.Stores {
			if strings.EqualFold(st.Domain, store) || strings.EqualFold(st.Name, store) {
				slug = st.Slug()
				break
			}
		}
	}
	if !accepted {
		return s.DB.SaveDecision(db.Decision{SKU: sku, Store: slug, URL: url, Accepted: false, Reason: reason})
	}
	if err := engine.ValidateProductURL(url); err != nil {
		return err
	}
	if err := s.DB.SaveDecision(db.Decision{SKU: sku, Store: slug, URL: url, Accepted: true, Reason: reason}); err != nil {
		return err
	}
	return s.DB.AddURL(sku, slug, url, "verified")
}

func (s *Service) ImportFeed(path, storeName, country string) error {
	items, err := feed.Read(path)
	if err != nil {
		return err
	}
	if len(items) == 0 {
		return errors.New("feed contained no usable product rows (requires SKU and URL)")
	}
	if storeName == "" {
		storeName = filepath.Base(path)
	}
	if country == "" {
		country = "LV"
	}
	domain := "partner-feed"
	for _, it := range items {
		if u, e := url.Parse(it.URL); e == nil && u.Host != "" {
			domain = u.Host
			break
		}
	}
	st := config.Store{Name: storeName, Domain: domain, Engine: "feed", Country: country, Channel: "partner-feed", Enabled: true}
	if err := s.DB.UpsertStore(st.Slug(), st.Name, st.Domain, st.Engine, st.Country, st.Channel, true); err != nil {
		return err
	}
	for _, it := range items {
		sku := it.SKU
		if sku == "" && it.EAN != "" {
			p, e := s.DB.ProductByEAN(it.EAN)
			if e == nil {
				sku = p.SKU
			}
		}
		if sku == "" {
			fmt.Printf("[FEED] skipped row: no matching SKU / EAN (%s)\n", it.Title)
			continue
		}
		if err := s.DB.EnsureProductExists(sku); err != nil {
			fmt.Printf("[FEED] skipped unknown SKU %s\n", sku)
			continue
		}
		_ = s.DB.AddURL(sku, st.Slug(), it.URL, "verified")
		availability := normalizeAvailability(it.Availability)
		status := "ok"
		if it.Price <= 0 {
			status = "price_missing"
		}
		if availability == "out_of_stock" {
			status = "genuine_zero_stock"
		}
		_ = s.DB.RecordObservation(db.Observation{SKU: sku, Store: st.Slug(), URL: it.URL, Title: it.Title, Price: it.Price, Currency: firstCurrency(it.Currency, s.C.Currency), Availability: availability, Status: status, Source: "partner_feed", ObservedAt: time.Now().UTC()})
	}
	fmt.Printf("Imported %d feed row(s) from %s\n", len(items), storeName)
	return nil
}

func (s *Service) Report() (string, string, error) { return report.Generate(s.DB, s.C.ReportsDir) }

func (s *Service) DiscoverAggregators(ctx context.Context) error {
	if err := s.selfCheckLocal(); err != nil {
		return fmt.Errorf("preflight self-check: %w", err)
	}
	var aggs []config.Store
	for _, st := range s.Stores {
		if st.Enabled && st.Engine == "aggregator" {
			aggs = append(aggs, st)
		}
	}
	if len(aggs) == 0 {
		fmt.Println("No enabled aggregator manifests; skipping aggregator suggestions.")
		return nil
	}
	products, err := s.DB.Products()
	if err != nil {
		return err
	}
	if len(products) == 0 {
		return errors.New("import product master first")
	}
	path := filepath.Join(s.C.ReportsDir, "store-suggestions.csv")
	_ = os.MkdirAll(s.C.ReportsDir, 0755)
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	w := csv.NewWriter(f)
	defer w.Flush()
	_ = w.Write([]string{"aggregator", "sku", "product_title", "suggested_domain", "sample_product_url", "score"})
	rows := 0
	seen := map[string]bool{}
	for _, p := range products {
		for _, a := range aggs {
			for _, q := range queryTerms(p) {
				raw, e := a.SearchURL(q, p.SKU, p.EAN, p.Brand)
				if e != nil {
					continue
				}
				delay := s.C.DefaultDelay
				if a.DelayMS > 0 {
					delay = time.Duration(a.DelayMS) * time.Millisecond
				}
				r := s.Client.Get(ctx, raw, delay, true)
				if engine.ClassifyHTTP(r) != "ok" {
					continue
				}
				cs := engine.ExtractProducts(r.Body, r.URL)
				if len(cs) == 0 {
					cs = engine.SearchLinks(r.Body, r.URL)
				}
				for _, c := range cs {
					if engine.SameHost(c.URL, "https://"+a.Domain) {
						continue
					}
					u, e := url.Parse(c.URL)
					if e != nil || u.Host == "" {
						continue
					}
					m := matcher.Match(p, c)
					if m.Score < 10 || m.HardMismatch {
						continue
					}
					key := strings.ToLower(p.SKU + "|" + u.Host + "|" + c.URL)
					if seen[key] {
						continue
					}
					seen[key] = true
					_ = w.Write([]string{a.Name, p.SKU, c.Title, u.Host, c.URL, fmt.Sprint(m.Score)})
					rows++
				}
			}
		}
	}
	fmt.Printf("Aggregator scan complete: %d possible retailer listing(s) written to %s\n", rows, path)
	fmt.Println("These are suggestions only. Review each domain and create a store manifest before tracking it.")
	return nil
}

func (s *Service) Status() {
	products, urls, observations, err := s.DB.Counts()
	if err != nil {
		fmt.Println("Status error:", err)
		return
	}
	fmt.Printf("Products: %d | Verified URLs: %d | Price observations: %d | Store manifests: %d\n", products, urls, observations, len(s.Stores))
	names := make([]string, 0, len(s.Stores))
	for _, st := range s.Stores {
		state := "enabled"
		if !st.Enabled {
			state = "disabled"
		}
		names = append(names, st.Name+" ("+st.Engine+", "+state+")")
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Println(" -", n)
	}
}
