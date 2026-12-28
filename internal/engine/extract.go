package engine

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type Candidate struct {
	URL, Title, SKU, EAN, Brand, Currency, Availability, Source string
	Price                                                       float64
	PriceMin, PriceMax                                          float64
}

var pricePattern = regexp.MustCompile(`(?i)(?:€\s*)?([0-9]{1,6}(?:[.,][0-9]{1,2})?)\s*(?:€|eur)?`)
var scriptJSONLD = regexp.MustCompile(`(?is)<script[^>]*type\s*=\s*["']application/ld\+json["'][^>]*>(.*?)</script\s*>`)
var anchorRE = regexp.MustCompile(`(?is)<a\b([^>]*?)href\s*=\s*["']([^"']+)["']([^>]*)>(.*?)</a\s*>`)
var tagRE = regexp.MustCompile(`(?is)<[^>]+>`)
var titleRE = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title\s*>`)
var attrRE = regexp.MustCompile(`(?i)([a-z_:][-a-z0-9_:.]*)\s*=\s*["']([^"']*)["']`)

func ExtractProducts(body []byte, pageURL string) []Candidate {
	text := string(body)
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[") {
		var apiData any
		if json.Unmarshal([]byte(trimmed), &apiData) == nil {
			if apiProducts := extractAPIProducts(apiData, pageURL); len(apiProducts) > 0 {
				return dedupe(apiProducts)
			}
		}
	}
	var out []Candidate
	for _, m := range scriptJSONLD.FindAllStringSubmatch(text, -1) {
		var data any
		if json.Unmarshal([]byte(strings.TrimSpace(m[1])), &data) == nil {
			walkJSONLD(data, pageURL, &out)
		}
	}
	if len(out) > 0 {
		return dedupe(out)
	}
	// Microdata/meta fallback. This path is intentionally conservative.
	lower := strings.ToLower(text)
	if strings.Contains(lower, "itemtype") && strings.Contains(lower, "product") {
		c := Candidate{URL: pageURL, Source: "html-microdata"}
		c.Title = metaValue(text, "itemprop", "name")
		if c.Title == "" {
			c.Title = metaValue(text, "property", "og:title")
		}
		c.SKU = metaValue(text, "itemprop", "sku")
		c.EAN = firstNonEmpty(metaValue(text, "itemprop", "gtin13"), metaValue(text, "itemprop", "gtin"))
		c.Brand = metaValue(text, "itemprop", "brand")
		c.Price = parsePrice(firstNonEmpty(metaValue(text, "itemprop", "price"), metaValue(text, "property", "product:price:amount")))
		c.Currency = firstNonEmpty(metaValue(text, "itemprop", "priceCurrency"), metaValue(text, "property", "product:price:currency"))
		c.Availability = metaValue(text, "itemprop", "availability")
		if v := metaValue(text, "itemprop", "url"); v != "" {
			c.URL = Canonicalize(pageURL, v)
		}
		if c.Title != "" {
			out = append(out, c)
		}
	}
	if len(out) > 0 {
		return dedupe(out)
	}
	// Product card fallback: extract anchors and their nearby text. This catches common storefronts
	// without binding the core parser to a particular CSS framework.
	return SearchLinks(body, pageURL)
}

func ExtractPageTitle(body []byte) string {
	m := titleRE.FindStringSubmatch(string(body))
	if len(m) > 1 {
		return cleanText(m[1])
	}
	return metaValue(string(body), "property", "og:title")
}

func extractAPIProducts(v any, pageURL string) []Candidate {
	var out []Candidate
	var walk func(any)
	walk = func(value any) {
		switch x := value.(type) {
		case []any:
			for _, item := range x {
				walk(item)
			}
		case map[string]any:
			name := firstNonEmpty(strVal(x["name"]), strVal(x["title"]))
			sku := firstNonEmpty(strVal(x["sku"]), strVal(x["mpn"]), strVal(x["product_code"]))
			urlValue := firstNonEmpty(strVal(x["permalink"]), strVal(x["product_url"]), strVal(x["url"]), strVal(x["link"]))
			if urlValue == "" && strVal(x["handle"]) != "" {
				urlValue = "/products/" + strVal(x["handle"])
			}
			priceValue := firstNonEmpty(strVal(x["price"]), strVal(x["sale_price"]))
			currency := firstNonEmpty(strVal(x["currency"]), strVal(x["currency_code"]), strVal(x["priceCurrency"]))
			availability := firstNonEmpty(strVal(x["availability"]), strVal(x["stock_status"]))
			if inStock, ok := x["is_in_stock"].(bool); ok {
				if inStock {
					availability = "InStock"
				} else {
					availability = "OutOfStock"
				}
			}
			priceMin, priceMax := 0.0, 0.0
			if prices, ok := x["prices"].(map[string]any); ok {
				rawStorePrice := firstNonEmpty(strVal(prices["price"]), priceValue)
				priceValue = rawStorePrice
				currency = firstNonEmpty(strVal(prices["currency_code"]), currency)
				minor := 0
				if n := strVal(prices["currency_minor_unit"]); n != "" {
					minor, _ = strconv.Atoi(n)
				}
				if priceRange, ok := prices["price_range"].(map[string]any); ok {
					priceMin = minorPrice(strVal(priceRange["min_amount"]), minor)
					priceMax = minorPrice(strVal(priceRange["max_amount"]), minor)
				}
				if rawStorePrice != "" && minor > 0 {
					priceValue = strconv.FormatFloat(minorPrice(rawStorePrice, minor), 'f', 2, 64)
				} else if rawStorePrice == "" && priceMin > 0 {
					priceValue = strconv.FormatFloat(priceMin, 'f', 2, 64)
				}
			}
			if name != "" && (urlValue != "" || sku != "" || priceValue != "") {
				c := Candidate{Title: name, SKU: sku, URL: pageURL, Currency: currency, Availability: availability, Source: "store-json-api", Price: parsePrice(priceValue), PriceMin: priceMin, PriceMax: priceMax}
				if urlValue != "" {
					c.URL = Canonicalize(pageURL, urlValue)
				}
				if brand, ok := x["brand"].(map[string]any); ok {
					c.Brand = strVal(brand["name"])
				} else {
					c.Brand = strVal(x["brand"])
				}
				c.EAN = firstNonEmpty(strVal(x["gtin"]), strVal(x["gtin13"]), strVal(x["ean"]))
				out = append(out, c)
			}
			for key, child := range x {
				if key != "prices" {
					walk(child)
				}
			}
		}
	}
	walk(v)
	return dedupe(out)
}

func SearchLinks(body []byte, pageURL string) []Candidate {
	t := string(body)
	matches := anchorRE.FindAllStringSubmatchIndex(t, -1)
	var out []Candidate
	for _, m := range matches {
		href := htmlUnescape(t[m[4]:m[5]])
		anchorText := cleanText(t[m[8]:m[9]])
		if href == "" || anchorText == "" || len(anchorText) < 4 {
			continue
		}
		full := Canonicalize(pageURL, href)
		if full == "" {
			continue
		}
		lo := m[0] - 900
		if lo < 0 {
			lo = 0
		}
		hi := m[1] + 900
		if hi > len(t) {
			hi = len(t)
		}
		context := cleanText(t[lo:hi])
		l := strings.ToLower(anchorText)
		if contains(l, "privacy", "cookie", "contact", "kontakt", "login", "cart", "account", "search") {
			continue
		}
		c := Candidate{URL: full, Title: anchorText, Source: "search-link"}
		if p := pricePattern.FindStringSubmatch(context); len(p) > 1 {
			c.Price = parsePrice(p[1])
			c.Currency = "EUR"
		}
		if contains(strings.ToLower(context), "outofstock", "nav pieejams", "išparduota", "läbi müüdud") {
			c.Availability = "OutOfStock"
		}
		out = append(out, c)
	}
	return dedupe(out)
}

func metaValue(doc, attrName, attrValue string) string {
	for _, tag := range regexp.MustCompile(`(?is)<(?:meta|link)\b[^>]*>`).FindAllString(doc, -1) {
		attrs := map[string]string{}
		for _, a := range attrRE.FindAllStringSubmatch(tag, -1) {
			attrs[strings.ToLower(a[1])] = htmlUnescape(a[2])
		}
		if strings.EqualFold(attrs[attrName], attrValue) {
			for _, key := range []string{"content", "href", "value"} {
				if attrs[key] != "" {
					return attrs[key]
				}
			}
		}
	}
	return ""
}

func walkJSONLD(v any, pageURL string, out *[]Candidate) {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			walkJSONLD(item, pageURL, out)
		}
	case map[string]any:
		if isProductType(x["@type"]) {
			c := Candidate{URL: pageURL, Source: "json-ld"}
			c.Title = strVal(x["name"])
			c.SKU = strVal(x["sku"])
			c.EAN = firstNonEmpty(strVal(x["gtin13"]), strVal(x["gtin"]), strVal(x["gtin8"]))
			if u := strVal(x["url"]); u != "" {
				c.URL = Canonicalize(pageURL, u)
			}
			if b, ok := x["brand"].(map[string]any); ok {
				c.Brand = strVal(b["name"])
			} else {
				c.Brand = strVal(x["brand"])
			}
			if offers, ok := x["offers"]; ok {
				readOffer(offers, &c)
			}
			if c.Title != "" {
				*out = append(*out, c)
			}
		}
		for k, item := range x {
			if k == "@graph" || k == "mainEntity" || k == "itemListElement" || k == "hasVariant" || k == "mainEntityOfPage" {
				walkJSONLD(item, pageURL, out)
			}
		}
	}
}
func readOffer(v any, c *Candidate) {
	var m map[string]any
	switch x := v.(type) {
	case map[string]any:
		m = x
	case []any:
		if len(x) > 0 {
			m, _ = x[0].(map[string]any)
		}
	}
	if m == nil {
		return
	}
	c.Price = parsePrice(strVal(m["price"]))
	c.Currency = strVal(m["priceCurrency"])
	c.Availability = strVal(m["availability"])
}
func isProductType(v any) bool {
	switch x := v.(type) {
	case string:
		x = strings.TrimSuffix(strings.TrimSpace(x), "/")
		return strings.EqualFold(x, "Product") || strings.HasSuffix(strings.ToLower(x), "/product") || strings.HasSuffix(strings.ToLower(x), "#product")
	case []any:
		for _, i := range x {
			if isProductType(strVal(i)) {
				return true
			}
		}
	}
	return false
}
func strVal(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return string(x)
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case map[string]any:
		return strVal(x["name"])
	}
	return ""
}
func minorPrice(value string, minor int) float64 {
	n := parsePrice(value)
	for i := 0; i < minor; i++ {
		n /= 10
	}
	return n
}

func parsePrice(s string) float64 {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, ",", ".")
	m := pricePattern.FindStringSubmatch(s)
	if len(m) > 1 {
		s = m[1]
	}
	n, _ := strconv.ParseFloat(s, 64)
	return n
}
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
func dedupe(in []Candidate) []Candidate {
	seen := map[string]bool{}
	out := make([]Candidate, 0, len(in))
	for _, c := range in {
		key := strings.ToLower(c.URL + "|" + c.Title)
		if !seen[key] {
			seen[key] = true
			out = append(out, c)
		}
	}
	return out
}
func cleanText(s string) string {
	s = tagRE.ReplaceAllString(s, " ")
	s = htmlUnescape(s)
	return strings.Join(strings.Fields(s), " ")
}
func htmlUnescape(s string) string { return html.UnescapeString(s) }

func contains(s string, vals ...string) bool {
	for _, v := range vals {
		if strings.Contains(s, v) {
			return true
		}
	}
	return false
}

func SameHost(urlA, urlB string) bool {
	a, e1 := url.Parse(urlA)
	b, e2 := url.Parse(urlB)
	return e1 == nil && e2 == nil && strings.EqualFold(a.Hostname(), b.Hostname())
}

func ValidateProductURL(u string) error {
	x, e := url.ParseRequestURI(u)
	if e != nil {
		return e
	}
	if x.Scheme != "https" && x.Scheme != "http" {
		return fmt.Errorf("only http(s) product URLs are supported")
	}
	return nil
}
