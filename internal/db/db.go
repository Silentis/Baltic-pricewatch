package db

import (
	"bufio"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Product struct {
	SKU, Brand, Family, BaseCode, EAN, Title, Category, Language string
	Finish, Cylinder, Backset, KitScope                          string
	ReferencePrice, MFRPrice, Price4                             float64
	Price4Net, Price4Gross, Price5Net, Price5Gross               float64
}
type URLRecord struct {
	SKU, Store, URL, Status string
	LastChecked             string
}
type Observation struct {
	SKU, Store, URL, Title, Currency, Availability, Status, Source string
	Price                                                          float64
	ObservedAt                                                     time.Time
}
type Decision struct {
	SKU, Store, URL string
	Accepted        bool
	Reason          string
}
type StoreInfo struct {
	Slug, Name, Domain, Engine, Country, Channel string
	Enabled                                      bool
}
type Alert struct {
	SKU, Store, Kind, Message string
	Value                     float64
	CreatedAt                 string
	ResolvedAt                string
}
type Run struct {
	ID                                        int64
	Mode, StartedAt, EndedAt, Status, Summary string
}
type state struct {
	Products     map[string]Product
	Stores       map[string]StoreInfo
	URLs         []URLRecord
	Observations []Observation
	Decisions    map[string]Decision
	Alerts       []Alert
	Runs         []Run
	NextRunID    int64
}
type journalEvent struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}
type DB struct {
	mu   sync.Mutex
	path string
	file *os.File
	data state
}

func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return nil, err
	}
	d := &DB{path: path, data: state{Products: map[string]Product{}, Stores: map[string]StoreInfo{}, Decisions: map[string]Decision{}, NextRunID: 1}}
	if err := d.replay(); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
	if err != nil {
		return nil, err
	}
	d.file = f
	return d, nil
}
func (d *DB) replay() error {
	f, err := os.Open(d.path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	reader := bufio.NewReader(f)
	line := 0
	for {
		chunk, readErr := reader.ReadBytes('\n')
		if len(chunk) > 0 {
			line++
			raw := strings.TrimSpace(string(chunk))
			if raw != "" {
				var ev journalEvent
				if err := json.Unmarshal([]byte(raw), &ev); err != nil {
					// Only tolerate a malformed final fragment without a newline,
					// which can be left by an interrupted append. Corrupt complete
					// records must fail loudly rather than silently losing history.
					if readErr == io.EOF && chunk[len(chunk)-1] != '\n' {
						break
					}
					return fmt.Errorf("journal line %d: %w", line, err)
				}
				if err := d.apply(ev); err != nil {
					return fmt.Errorf("journal line %d: %w", line, err)
				}
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	return nil
}
func (d *DB) apply(ev journalEvent) error {
	switch ev.Type {
	case "product":
		var x Product
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		d.data.Products[x.SKU] = x
	case "store":
		var x StoreInfo
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		d.data.Stores[x.Slug] = x
	case "url":
		var x URLRecord
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		updated := false
		for i := range d.data.URLs {
			if d.data.URLs[i].SKU == x.SKU && d.data.URLs[i].Store == x.Store {
				d.data.URLs[i] = x
				updated = true
				break
			}
		}
		if !updated {
			d.data.URLs = append(d.data.URLs, x)
		}
	case "observation":
		var x Observation
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		d.data.Observations = append(d.data.Observations, x)
	case "decision":
		var x Decision
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		d.data.Decisions[decisionKey(x.SKU, x.Store, x.URL)] = x
	case "alert":
		var x Alert
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		d.data.Alerts = append(d.data.Alerts, x)
	case "resolve_alerts":
		var t string
		if e := json.Unmarshal(ev.Data, &t); e != nil {
			return e
		}
		for i := range d.data.Alerts {
			if d.data.Alerts[i].ResolvedAt == "" {
				d.data.Alerts[i].ResolvedAt = t
			}
		}
	case "resolve_alert":
		var x struct {
			SKU, Store, Kind, ResolvedAt string
		}
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		for i := range d.data.Alerts {
			a := &d.data.Alerts[i]
			if a.SKU == x.SKU && a.Store == x.Store && a.Kind == x.Kind && a.ResolvedAt == "" {
				a.ResolvedAt = x.ResolvedAt
			}
		}
	case "run_start":
		var x Run
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		d.data.Runs = append(d.data.Runs, x)
		if x.ID >= d.data.NextRunID {
			d.data.NextRunID = x.ID + 1
		}
	case "run_end":
		var x Run
		if e := json.Unmarshal(ev.Data, &x); e != nil {
			return e
		}
		for i := range d.data.Runs {
			if d.data.Runs[i].ID == x.ID {
				d.data.Runs[i] = x
			}
		}
	}
	return nil
}
func (d *DB) appendLocked(events ...journalEvent) error {
	if len(events) == 0 {
		return nil
	}
	var b strings.Builder
	for _, ev := range events {
		raw, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		b.Write(raw)
		b.WriteByte('\n')
	}
	_, err := d.file.WriteString(b.String())
	return err
}
func makeEvent(kind string, v any) (journalEvent, error) {
	b, e := json.Marshal(v)
	return journalEvent{Type: kind, Data: b}, e
}
func (d *DB) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.file == nil {
		return nil
	}
	e1 := d.file.Sync()
	e2 := d.file.Close()
	d.file = nil
	if e1 != nil {
		return e1
	}
	return e2
}

func (d *DB) UpsertStore(slug, name, domain, engine, country, channel string, enabled bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	x := StoreInfo{slug, name, domain, engine, country, channel, enabled}
	ev, e := makeEvent("store", x)
	if e != nil {
		return e
	}
	if e = d.appendLocked(ev); e != nil {
		return e
	}
	d.data.Stores[slug] = x
	return nil
}
func (d *DB) ImportProducts(path string) (int, error) {
	ext := strings.ToLower(filepath.Ext(path))
	var rows [][]string
	var err error
	if ext == ".xlsx" || ext == ".xlsm" {
		rows, err = readXLSXRows(path)
	} else {
		rows, err = readCSVRows(path)
	}
	if err != nil {
		return 0, err
	}
	return d.importProductRows(rows)
}
func readCSVRows(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) > 0 && len(rows[0]) == 1 && strings.Contains(rows[0][0], ";") {
		return parseSemicolonCSV(path)
	}
	return rows, nil
}
func parseSemicolonCSV(path string) ([][]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.Comma = ';'
	r.TrimLeadingSpace = true
	return r.ReadAll()
}
func (d *DB) importProductRows(rows [][]string) (int, error) {
	if len(rows) < 2 {
		return 0, errors.New("product import has no data rows")
	}
	idx := headerIndex(rows[0])
	if _, ok := idx["sku"]; !ok {
		return 0, errors.New("products table requires a SKU/article-code column (e.g. SKU, MFR SKU, artikuls)")
	}
	if _, ok := idx["title"]; !ok {
		return 0, errors.New("products table requires a product title/name column")
	}
	get := func(row []string, key string) string {
		if i, ok := idx[key]; ok && i < len(row) {
			return strings.TrimSpace(row[i])
		}
		return ""
	}
	num := func(row []string, key string) float64 {
		v := strings.ReplaceAll(get(row, key), ",", ".")
		x, _ := strconv.ParseFloat(v, 64)
		return x
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	var events []journalEvent
	var products []Product
	for _, r := range rows[1:] {
		sku := get(r, "sku")
		if sku == "" {
			continue
		}
		p := Product{SKU: sku, Brand: get(r, "brand"), Family: get(r, "family"), BaseCode: get(r, "base_code"), EAN: get(r, "ean"), Title: get(r, "title"), Category: get(r, "category"), Language: get(r, "language"), Finish: get(r, "finish"), Cylinder: get(r, "cylinder"), Backset: get(r, "backset"), KitScope: get(r, "kit_scope"), ReferencePrice: num(r, "reference_price"), MFRPrice: num(r, "mfr_price"), Price4: num(r, "price_4"), Price4Net: num(r, "price_4_net"), Price4Gross: num(r, "price_4_gross"), Price5Net: num(r, "price_5_net"), Price5Gross: num(r, "price_5_gross")}
		// 4.cena is the default comparison price. Prefer the VAT-inclusive
		// value when a two-row workbook header exposes both net and gross.
		if p.Price4Gross > 0 {
			p.Price4 = p.Price4Gross
		} else if p.Price4 <= 0 && p.Price4Net > 0 {
			p.Price4 = p.Price4Net
		}
		ev, e := makeEvent("product", p)
		if e != nil {
			return len(products), e
		}
		events = append(events, ev)
		products = append(products, p)
	}
	if err := d.appendLocked(events...); err != nil {
		return 0, err
	}
	for _, p := range products {
		d.data.Products[p.SKU] = p
	}
	return len(products), nil
}
func headerIndex(headers []string) map[string]int {
	idx := map[string]int{}
	for i, h := range headers {
		n := normalizeHeader(h)
		key := ""
		switch n {
		case "mfr_sku", "product_code", "article_code", "artikuls", "kods", "mfr_kods", "prekes_kodas", "tootekood":
			key = "sku"
		case "name", "product_name", "nosaukums", "prece", "produkta_nosaukums", "prekes_pavadinimas", "toote_nimi", "tootenimi":
			key = "title"
		case "gtin", "gtin13", "ean_13":
			key = "ean"
		case "brand_name", "razotajs", "gamintojas", "tootja":
			key = "brand"
		case "family_code", "serija":
			key = "family"
		case "basecode", "base_article_code":
			key = "base_code"
		case "backset_center", "backset_centre", "centrs":
			key = "backset"
		case "4cena", "4_cena", "cena_4", "price4", "cena4", "price_4":
			key = "price_4"
		case "4_cena_ar_pvn", "4_cena_ar_pvn_21", "cena_4_ar_pvn", "cena_4_ar_pvn_21", "price_4_gross":
			key = "price_4_gross"
		case "4_cena_bez_pvn", "cena_4_bez_pvn", "price_4_net":
			key = "price_4_net"
		case "5_cena_ar_pvn", "5_cena_ar_pvn_21", "cena_5_ar_pvn", "cena_5_ar_pvn_21", "price_5_gross":
			key = "price_5_gross"
		case "5_cena_bez_pvn", "cena_5_bez_pvn", "price_5_net":
			key = "price_5_net"
		case "mfr_lv", "mfr_cena", "mfr_price_eur", "manufacturer_price", "mfr_lv_cena", "mfr_lv_price", "price_mfr_lv", "cena_mfr_lv", "mfrlv", "cena_mfrlv":
			key = "mfr_price"
		case "reference", "reference_eur", "salidzini_price":
			key = "reference_price"
		case "apdare", "pabeigimas", "finish_type":
			key = "finish"
		case "cilindra_komplektacija", "cilindra_mehanisms", "cylinder_config":
			key = "cylinder"
		case "komplekta_saturs", "scope":
			key = "kit_scope"
		default:
			key = n
		}
		if key != "" {
			idx[key] = i
		}
	}
	return idx
}

func normalizeHeader(s string) string {
	n := strings.ToLower(strings.TrimSpace(s))
	n = strings.NewReplacer("ā", "a", "ē", "e", "ī", "i", "ū", "u", "ļ", "l", "ķ", "k", "ģ", "g", "ņ", "n", "š", "s", "ž", "z", "ą", "a", "č", "c", "ę", "e", "ė", "e", "į", "i", "ų", "u", "õ", "o", "ä", "a", "ö", "o", "ü", "u").Replace(n)
	var b strings.Builder
	underscore := false
	for _, r := range n {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			underscore = false
		} else if !underscore && b.Len() > 0 {
			b.WriteByte('_')
			underscore = true
		}
	}
	return strings.Trim(b.String(), "_")
}

func (d *DB) Products() ([]Product, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Product, 0, len(d.data.Products))
	for _, p := range d.data.Products {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SKU < out[j].SKU })
	return out, nil
}
func (d *DB) ProductBySKU(sku string) (Product, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p, ok := d.data.Products[sku]
	if !ok {
		return Product{}, fmt.Errorf("SKU %q not found", sku)
	}
	return p, nil
}
func (d *DB) ProductByEAN(ean string) (Product, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, p := range d.data.Products {
		if p.EAN == ean {
			return p, nil
		}
	}
	return Product{}, fmt.Errorf("EAN %q not found", ean)
}
func (d *DB) AddURL(sku, store, url, status string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	x := URLRecord{SKU: sku, Store: store, URL: url, Status: status}
	for _, old := range d.data.URLs {
		if old.SKU == sku && old.Store == store {
			x.LastChecked = old.LastChecked
			break
		}
	}
	ev, e := makeEvent("url", x)
	if e != nil {
		return e
	}
	if e = d.appendLocked(ev); e != nil {
		return e
	}
	for i := range d.data.URLs {
		if d.data.URLs[i].SKU == sku && d.data.URLs[i].Store == store {
			d.data.URLs[i] = x
			return nil
		}
	}
	d.data.URLs = append(d.data.URLs, x)
	return nil
}
func (d *DB) URLs() ([]URLRecord, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]URLRecord(nil), d.data.URLs...), nil
}
func (d *DB) URLsForSKU(sku string) ([]URLRecord, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out []URLRecord
	for _, r := range d.data.URLs {
		if r.SKU == sku {
			out = append(out, r)
		}
	}
	return out, nil
}
func (d *DB) MarkChecked(sku, store, status string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for i := range d.data.URLs {
		if d.data.URLs[i].SKU == sku && d.data.URLs[i].Store == store {
			d.data.URLs[i].Status = status
			d.data.URLs[i].LastChecked = time.Now().UTC().Format(time.RFC3339)
			ev, e := makeEvent("url", d.data.URLs[i])
			if e == nil {
				_ = d.appendLocked(ev)
			}
		}
	}
}
func (d *DB) RecordObservation(o Observation) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if o.ObservedAt.IsZero() {
		o.ObservedAt = time.Now().UTC()
	}
	ev, e := makeEvent("observation", o)
	if e != nil {
		return e
	}
	if e = d.appendLocked(ev); e != nil {
		return e
	}
	d.data.Observations = append(d.data.Observations, o)
	return nil
}
func (d *DB) LatestObservations() ([]Observation, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	latest := map[string]Observation{}
	for _, o := range d.data.Observations {
		k := o.SKU + "\x00" + o.Store
		if v, ok := latest[k]; !ok || o.ObservedAt.After(v.ObservedAt) {
			latest[k] = o
		}
	}
	out := make([]Observation, 0, len(latest))
	for _, o := range latest {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].SKU == out[j].SKU {
			return out[i].Store < out[j].Store
		}
		return out[i].SKU < out[j].SKU
	})
	return out, nil
}
func (d *DB) History(limit int) ([]Observation, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := append([]Observation(nil), d.data.Observations...)
	sort.Slice(out, func(i, j int) bool { return out[i].ObservedAt.After(out[j].ObservedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func decisionKey(sku, store, url string) string { return sku + "\x00" + store + "\x00" + url }
func (d *DB) SaveDecision(x Decision) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	ev, e := makeEvent("decision", x)
	if e != nil {
		return e
	}
	if e = d.appendLocked(ev); e != nil {
		return e
	}
	d.data.Decisions[decisionKey(x.SKU, x.Store, x.URL)] = x
	return nil
}
func (d *DB) Decision(sku, store, url string) (bool, bool, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	x, ok := d.data.Decisions[decisionKey(sku, store, url)]
	return x.Accepted, ok, nil
}
func (d *DB) StartRun(mode string) (int64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	id := d.data.NextRunID
	d.data.NextRunID++
	x := Run{ID: id, Mode: mode, StartedAt: time.Now().UTC().Format(time.RFC3339), Status: "running"}
	ev, e := makeEvent("run_start", x)
	if e != nil {
		return 0, e
	}
	if e = d.appendLocked(ev); e != nil {
		return 0, e
	}
	d.data.Runs = append(d.data.Runs, x)
	return id, nil
}
func (d *DB) EndRun(id int64, status, summary string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var x Run
	for _, r := range d.data.Runs {
		if r.ID == id {
			x = r
			break
		}
	}
	if x.ID == 0 {
		return fmt.Errorf("run %d not found", id)
	}
	x.EndedAt = time.Now().UTC().Format(time.RFC3339)
	x.Status = status
	x.Summary = summary
	ev, e := makeEvent("run_end", x)
	if e != nil {
		return e
	}
	if e = d.appendLocked(ev); e != nil {
		return e
	}
	for i := range d.data.Runs {
		if d.data.Runs[i].ID == id {
			d.data.Runs[i] = x
		}
	}
	return nil
}
func (d *DB) AddAlert(sku, store, kind, message string, value float64) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, a := range d.data.Alerts {
		if a.SKU == sku && a.Store == store && a.Kind == kind && a.ResolvedAt == "" {
			return nil
		}
	}
	x := Alert{SKU: sku, Store: store, Kind: kind, Message: message, Value: value, CreatedAt: time.Now().UTC().Format(time.RFC3339)}
	ev, e := makeEvent("alert", x)
	if e != nil {
		return e
	}
	if e = d.appendLocked(ev); e != nil {
		return e
	}
	d.data.Alerts = append(d.data.Alerts, x)
	return nil
}
func (d *DB) OpenAlerts() ([][]string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	var out [][]string
	for _, a := range d.data.Alerts {
		if a.ResolvedAt == "" {
			out = append(out, []string{a.SKU, a.Store, a.Kind, a.Message, fmt.Sprintf("%.2f", a.Value), a.CreatedAt})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i][5] > out[j][5] })
	return out, nil
}
func (d *DB) ResolveAlert(sku, store, kind string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	open := false
	for _, a := range d.data.Alerts {
		if a.SKU == sku && a.Store == store && a.Kind == kind && a.ResolvedAt == "" {
			open = true
			break
		}
	}
	if !open {
		return nil
	}
	t := time.Now().UTC().Format(time.RFC3339)
	x := struct {
		SKU, Store, Kind, ResolvedAt string
	}{SKU: sku, Store: store, Kind: kind, ResolvedAt: t}
	ev, err := makeEvent("resolve_alert", x)
	if err != nil {
		return err
	}
	if err := d.appendLocked(ev); err != nil {
		return err
	}
	for i := range d.data.Alerts {
		a := &d.data.Alerts[i]
		if a.SKU == sku && a.Store == store && a.Kind == kind && a.ResolvedAt == "" {
			a.ResolvedAt = t
		}
	}
	return nil
}

func (d *DB) ResolveAlerts() {
	d.mu.Lock()
	defer d.mu.Unlock()
	t := time.Now().UTC().Format(time.RFC3339)
	ev, e := makeEvent("resolve_alerts", t)
	if e == nil {
		_ = d.appendLocked(ev)
	}
	for i := range d.data.Alerts {
		if d.data.Alerts[i].ResolvedAt == "" {
			d.data.Alerts[i].ResolvedAt = t
		}
	}
}
func (d *DB) Counts() (products, urls, observations int, err error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.data.Products), len(d.data.URLs), len(d.data.Observations), nil
}
func (d *DB) EnsureProductExists(sku string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.data.Products[sku]; !ok {
		return fmt.Errorf("unknown SKU %q; import the product catalogue first", sku)
	}
	return nil
}
