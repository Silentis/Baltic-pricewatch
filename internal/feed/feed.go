package feed

import (
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Item struct {
	SKU, EAN, URL, Title, Currency, Availability string
	Price                                        float64
}

func Read(path string) ([]Item, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv":
		return readCSV(path)
	case ".xml":
		return readXML(path)
	default:
		return nil, fmt.Errorf("unsupported feed format %q (use CSV or XML)", ext)
	}
}
func readCSV(path string) ([]Item, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.TrimLeadingSpace = true
	headers, e := r.Read()
	if e != nil {
		return nil, e
	}
	idx := map[string]int{}
	for i, h := range headers {
		idx[strings.ToLower(strings.TrimSpace(h))] = i
	}
	get := func(row []string, keys ...string) string {
		for _, k := range keys {
			if i, ok := idx[k]; ok && i < len(row) {
				return strings.TrimSpace(row[i])
			}
		}
		return ""
	}
	var out []Item
	for {
		row, e := r.Read()
		if e == io.EOF {
			break
		}
		if e != nil {
			return out, e
		}
		p := strings.ReplaceAll(get(row, "price", "amount"), ",", ".")
		price, _ := strconv.ParseFloat(p, 64)
		it := Item{SKU: get(row, "sku", "mpn", "product_code"), EAN: get(row, "ean", "gtin", "gtin13"), URL: get(row, "url", "link", "product_url"), Title: get(row, "title", "name", "product_name"), Currency: get(row, "currency", "price_currency"), Availability: get(row, "availability", "stock", "in_stock"), Price: price}
		if it.SKU != "" && it.URL != "" {
			out = append(out, it)
		}
	}
	return out, nil
}

type node struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []node     `xml:",any"`
}

func readXML(path string) ([]Item, error) {
	b, e := os.ReadFile(path)
	if e != nil {
		return nil, e
	}
	var root node
	if e = xml.Unmarshal(b, &root); e != nil {
		return nil, e
	}
	var found []node
	walk(root, &found)
	var out []Item
	for _, n := range found {
		values := map[string]string{}
		collect(n, values)
		it := Item{SKU: first(values, "sku", "mpn", "product_code", "id"), EAN: first(values, "ean", "gtin", "gtin13"), URL: first(values, "url", "link", "product_url"), Title: first(values, "title", "name", "product_name"), Currency: first(values, "currency", "price_currency"), Availability: first(values, "availability", "stock", "in_stock")}
		p := strings.ReplaceAll(first(values, "price", "amount", "sale_price"), ",", ".")
		it.Price, _ = strconv.ParseFloat(p, 64)
		if it.SKU != "" && it.URL != "" {
			out = append(out, it)
		}
	}
	return out, nil
}
func walk(n node, out *[]node) {
	name := strings.ToLower(n.XMLName.Local)
	if name == "item" || name == "product" {
		*out = append(*out, n)
		return
	}
	for _, c := range n.Children {
		walk(c, out)
	}
}
func collect(n node, m map[string]string) {
	name := strings.ToLower(n.XMLName.Local)
	if n.Text != "" {
		if _, ok := m[name]; !ok {
			m[name] = strings.TrimSpace(n.Text)
		}
	}
	for _, a := range n.Attrs {
		if strings.EqualFold(a.Name.Local, "href") || strings.EqualFold(a.Name.Local, "url") {
			m[name] = a.Value
		}
	}
	for _, c := range n.Children {
		collect(c, m)
	}
}
func first(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if m[k] != "" {
			return m[k]
		}
	}
	return ""
}
