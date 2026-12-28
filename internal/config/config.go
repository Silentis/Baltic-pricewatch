package config

import (
	"bufio"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type App struct {
	Database       string
	ProductsFile   string
	ReportsDir     string
	UserAgent      string
	RequestTimeout time.Duration
	DefaultDelay   time.Duration
	MaxBodyBytes   int64
	Currency       string
}

type Store struct {
	Name           string
	Domain         string
	Engine         string
	SearchTemplate string
	BulkTemplate   string
	ExtraQueries   []string
	Country        string
	Channel        string
	Enabled        bool
	DelayMS        int
	UserAgent      string
}

var supportedEngines = map[string]bool{"woocommerce": true, "opencart": true, "magento2": true, "prestashop": true, "shopify": true, "bitrix": true, "generic": true, "aggregator": true, "feed": true}

func parseFlatYAML(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	values := map[string]string{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if i := strings.Index(line, " #"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		parts := strings.SplitN(line, ":", 2)
		if len(parts) != 2 {
			return nil, fmt.Errorf("%s: expected key: value", path)
		}
		key := strings.TrimSpace(parts[0])
		value := strings.TrimSpace(parts[1])
		if key == "" {
			return nil, fmt.Errorf("%s: empty key", path)
		}
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			if value[0] == '"' {
				v, e := strconv.Unquote(value)
				if e == nil {
					value = v
				}
			} else {
				value = value[1 : len(value)-1]
			}
		}
		values[key] = value
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func LoadApp(path string) (App, error) {
	m, err := parseFlatYAML(path)
	if err != nil {
		return App{}, err
	}
	c := App{Database: m["database"], ProductsFile: m["products_file"], ReportsDir: m["reports_dir"], UserAgent: m["user_agent"], Currency: m["currency"]}
	if c.Database == "" {
		c.Database = "data/pricewatch.jsonl"
	}
	if c.ProductsFile == "" {
		c.ProductsFile = "data/products.csv"
	}
	if c.ReportsDir == "" {
		c.ReportsDir = "reports"
	}
	if c.UserAgent == "" {
		c.UserAgent = "BalticPriceWatch/0.1 (contact: replace-with-your-email)"
	}
	if c.Currency == "" {
		c.Currency = "EUR"
	}
	c.RequestTimeout = durationOr(m["request_timeout"], 20*time.Second)
	c.DefaultDelay = durationOr(m["default_delay"], 1500*time.Millisecond)
	if n, e := strconv.ParseInt(m["max_body_bytes"], 10, 64); e == nil && n > 0 {
		c.MaxBodyBytes = n
	} else {
		c.MaxBodyBytes = 8 * 1024 * 1024
	}
	return c, nil
}
func splitCSV(s string) []string {
	var out []string
	for _, v := range strings.Split(s, ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func durationOr(s string, d time.Duration) time.Duration {
	if v, e := time.ParseDuration(s); e == nil && v > 0 {
		return v
	}
	return d
}

func LoadStores(dir string) ([]Store, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var stores []Store
	for _, e := range entries {
		if e.IsDir() || !(strings.HasSuffix(strings.ToLower(e.Name()), ".yaml") || strings.HasSuffix(strings.ToLower(e.Name()), ".yml")) {
			continue
		}
		path := filepath.Join(dir, e.Name())
		m, err := parseFlatYAML(path)
		if err != nil {
			return nil, err
		}
		s := Store{Name: m["name"], Domain: m["domain"], Engine: strings.ToLower(m["engine"]), SearchTemplate: m["search_template"], BulkTemplate: m["bulk_template"], ExtraQueries: splitCSV(m["extra_queries"]), Country: strings.ToUpper(m["country"]), Channel: m["channel"], UserAgent: m["user_agent"]}
		s.Enabled = strings.EqualFold(m["enabled"], "true") || m["enabled"] == "1"
		s.DelayMS, _ = strconv.Atoi(m["delay_ms"])
		if err := s.Validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		stores = append(stores, s)
	}
	return stores, nil
}
func (s Store) Validate() error {
	if strings.TrimSpace(s.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(s.Domain) == "" {
		return errors.New("domain is required")
	}
	if strings.Contains(s.Domain, "/") || strings.Contains(s.Domain, " ") {
		return errors.New("domain must be a hostname, not a URL")
	}
	if _, err := url.ParseRequestURI("https://" + s.Domain); err != nil {
		return fmt.Errorf("invalid domain: %w", err)
	}
	if !supportedEngines[s.Engine] {
		return fmt.Errorf("unsupported engine %q", s.Engine)
	}
	if s.Country != "LV" && s.Country != "LT" && s.Country != "EE" {
		return errors.New("country must be LV, LT or EE")
	}
	if s.DelayMS < 0 {
		return errors.New("delay_ms cannot be negative")
	}
	template := s.SearchTemplate
	if template == "" {
		template = defaultSearchTemplate(s.Engine)
	}
	if template == "" && s.Engine != "feed" {
		return fmt.Errorf("no default search route for engine %q; set search_template", s.Engine)
	}
	if template != "" {
		test := strings.NewReplacer("{query}", "test", "{sku}", "test", "{ean}", "", "{brand}", "", "{domain}", s.Domain).Replace(template)
		u, err := url.Parse(test)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return errors.New("search_template must be an absolute http(s) URL")
		}
		host := strings.ToLower(u.Hostname())
		domain := strings.ToLower(s.Domain)
		if host != domain && !strings.HasSuffix(host, "."+domain) {
			return fmt.Errorf("search_template host %q must match configured domain %q", host, domain)
		}
	}
	return nil
}
func (s Store) Slug() string {
	v := strings.ToLower(strings.TrimPrefix(s.Domain, "www."))
	return strings.NewReplacer(".", "_", "-", "_").Replace(v)
}
func defaultSearchTemplate(engine string) string {
	switch strings.ToLower(engine) {
	case "woocommerce":
		return "https://{domain}/?s={query}&post_type=product"
	case "opencart":
		return "https://{domain}/index.php?route=product/search&search={query}"
	case "magento2":
		return "https://{domain}/catalogsearch/result/?q={query}"
	case "prestashop":
		return "https://{domain}/search?controller=search&s={query}"
	case "shopify":
		return "https://{domain}/search?q={query}&type=product"
	case "bitrix":
		return "https://{domain}/search/?q={query}"
	case "generic", "aggregator":
		return "https://{domain}/search?q={query}"
	default:
		return ""
	}
}

func (s Store) SearchURL(query, sku, ean, brand string) (string, error) {
	template := strings.TrimSpace(s.SearchTemplate)
	if template == "" {
		template = defaultSearchTemplate(s.Engine)
	}
	if template == "" {
		return "", errors.New("search_template is empty and this engine has no default route")
	}
	r := strings.NewReplacer("{query}", url.QueryEscape(query), "{sku}", url.QueryEscape(sku), "{ean}", url.QueryEscape(ean), "{brand}", url.QueryEscape(brand), "{domain}", s.Domain)
	return r.Replace(template), nil
}
