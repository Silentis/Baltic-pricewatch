package report

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baltic-pricewatch/baltic-pricewatch/internal/db"
)

type Brief struct {
	Undercuts, Drift, Moves        int
	Alerts                         int
	Generated                      string
	UnderRows, DriftRows, MoveRows []string
}

type sheetData struct {
	Name string
	Rows [][]string
}

func Generate(d *db.DB, outDir string) (string, string, error) {
	if err := os.MkdirAll(outDir, 0755); err != nil {
		return "", "", err
	}
	products, err := d.Products()
	if err != nil {
		return "", "", err
	}
	pmap := map[string]db.Product{}
	for _, p := range products {
		pmap[p.SKU] = p
	}
	latest, err := d.LatestObservations()
	if err != nil {
		return "", "", err
	}
	history, err := d.History(5000)
	if err != nil {
		return "", "", err
	}
	alerts, err := d.OpenAlerts()
	if err != nil {
		return "", "", err
	}
	brief := buildBrief(latest, history, pmap, len(alerts))
	stamp := time.Now().Format("20060102-150405")
	xlsxPath := filepath.Join(outDir, "baltic-pricewatch-"+stamp+".xlsx")
	htmlPath := filepath.Join(outDir, "morning-briefing-"+stamp+".html")
	if err := writeExcel(xlsxPath, products, latest, history, alerts, brief); err != nil {
		return "", "", err
	}
	if err := writeHTML(htmlPath, brief); err != nil {
		return "", "", err
	}
	return xlsxPath, htmlPath, nil
}

func buildBrief(latest, history []db.Observation, pmap map[string]db.Product, alertCount int) Brief {
	b := Brief{Alerts: alertCount, Generated: time.Now().Format("2006-01-02 15:04")}
	for _, o := range latest {
		p, ok := pmap[o.SKU]
		if !ok || o.Status != "ok" || o.Price <= 0 {
			continue
		}
		threshold := 0.0
		label := ""
		if p.Price4 > 0 && o.Price < p.Price4 {
			threshold = p.Price4
			label = "4.cena"
		} else if p.MFRPrice > 0 && o.Price < p.MFRPrice {
			threshold = p.MFRPrice
			label = "mfr.lv"
		}
		if threshold > 0 {
			b.Undercuts++
			b.UnderRows = append(b.UnderRows, fmt.Sprintf("%s at %s: %.2f %s (below %s %.2f)", o.SKU, o.Store, o.Price, o.Currency, label, threshold))
		}
		if strings.Contains(strings.ToLower(o.Store), "mfr") && p.MFRPrice > 0 && abs(o.Price-p.MFRPrice) > 0.01 {
			b.Drift++
			b.DriftRows = append(b.DriftRows, fmt.Sprintf("%s on %s: observed %.2f, master %.2f", o.SKU, o.Store, o.Price, p.MFRPrice))
		}
	}
	type key struct{ sku, store string }
	groups := map[key][]db.Observation{}
	for _, o := range history {
		k := key{o.SKU, o.Store}
		if len(groups[k]) < 2 {
			groups[k] = append(groups[k], o)
		}
	}
	for k, rows := range groups {
		if len(rows) < 2 {
			continue
		}
		a, bv := rows[0], rows[1]
		if a.Price <= 0 || bv.Price <= 0 {
			continue
		}
		if abs(a.Price-bv.Price) >= 0.01 || a.Availability != bv.Availability {
			b.Moves++
			b.MoveRows = append(b.MoveRows, fmt.Sprintf("%s at %s: %.2f -> %.2f %s; stock %s -> %s", k.sku, k.store, bv.Price, a.Price, a.Currency, bv.Availability, a.Availability))
		}
	}
	sort.Strings(b.UnderRows)
	sort.Strings(b.DriftRows)
	sort.Strings(b.MoveRows)
	return b
}
func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

func writeExcel(path string, products []db.Product, latest, history []db.Observation, alerts [][]string, b Brief) error {
	briefRows := [][]string{{"Metric", "Count"}, {"Undercuts", strconv.Itoa(b.Undercuts)}, {"Website drift", strconv.Itoa(b.Drift)}, {"Market moves", strconv.Itoa(b.Moves)}, {"Open alerts", strconv.Itoa(b.Alerts)}, {"Generated", b.Generated}}
	latestRows := [][]string{{"SKU", "Store", "Title", "Price", "Currency", "Availability", "Status", "URL", "Observed at"}}
	for _, o := range latest {
		latestRows = append(latestRows, []string{o.SKU, o.Store, o.Title, fmt.Sprintf("%.2f", o.Price), o.Currency, o.Availability, o.Status, o.URL, o.ObservedAt.Format(time.RFC3339)})
	}
	historyRows := [][]string{{"SKU", "Store", "Title", "Price", "Currency", "Availability", "Status", "Source", "URL", "Observed at"}}
	for _, o := range history {
		historyRows = append(historyRows, []string{o.SKU, o.Store, o.Title, fmt.Sprintf("%.2f", o.Price), o.Currency, o.Availability, o.Status, o.Source, o.URL, o.ObservedAt.Format(time.RFC3339)})
	}
	alertRows := [][]string{{"SKU", "Store", "Type", "Message", "Value", "Created at"}}
	for _, a := range alerts {
		alertRows = append(alertRows, a)
	}
	productRows := [][]string{{"SKU", "Brand", "Family", "Base code", "EAN", "Title", "Finish", "Cylinder", "Backset", "Kit scope", "Reference price", "MFR price", "4.cena net", "4.cena gross", "4.cena comparison", "5.cena net", "5.cena gross"}}
	for _, p := range products {
		productRows = append(productRows, []string{p.SKU, p.Brand, p.Family, p.BaseCode, p.EAN, p.Title, p.Finish, p.Cylinder, p.Backset, p.KitScope, fmt.Sprintf("%.2f", p.ReferencePrice), fmt.Sprintf("%.2f", p.MFRPrice), fmt.Sprintf("%.2f", p.Price4Net), fmt.Sprintf("%.2f", p.Price4Gross), fmt.Sprintf("%.2f", p.Price4), fmt.Sprintf("%.2f", p.Price5Net), fmt.Sprintf("%.2f", p.Price5Gross)})
	}
	return writeXLSX(path, []sheetData{{"Morning Brief", briefRows}, {"Latest Prices", latestRows}, {"History", historyRows}, {"Alerts", alertRows}, {"Product Master", productRows}})
}

func writeXLSX(path string, sheets []sheetData) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	z := zip.NewWriter(f)
	files := map[string]string{"[Content_Types].xml": contentTypes(len(sheets)), "_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`, "xl/workbook.xml": workbookXML(sheets), "xl/_rels/workbook.xml.rels": workbookRels(len(sheets))}
	for i, s := range sheets {
		files[fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1)] = sheetXML(s.Rows)
	}
	for name, content := range files {
		w, e := z.Create(name)
		if e != nil {
			z.Close()
			return e
		}
		if _, e = w.Write([]byte(content)); e != nil {
			z.Close()
			return e
		}
	}
	return z.Close()
}
func contentTypes(n int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>`)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>`, i)
	}
	b.WriteString(`</Types>`)
	return b.String()
}
func workbookXML(sheets []sheetData) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`)
	for i, s := range sheets {
		fmt.Fprintf(&b, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, xmlEsc(s.Name), i+1, i+1)
	}
	b.WriteString(`</sheets></workbook>`)
	return b.String()
}
func workbookRels(n int) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i := 1; i <= n; i++ {
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet%d.xml"/>`, i, i)
	}
	b.WriteString(`</Relationships>`)
	return b.String()
}
func sheetXML(rows [][]string) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)
	for ri, row := range rows {
		fmt.Fprintf(&b, `<row r="%d">`, ri+1)
		for ci, v := range row {
			ref := cellRef(ci+1, ri+1)
			if n, e := strconv.ParseFloat(strings.ReplaceAll(v, ",", "."), 64); e == nil && strings.TrimSpace(v) != "" {
				fmt.Fprintf(&b, `<c r="%s"><v>%s</v></c>`, ref, strconv.FormatFloat(n, 'f', -1, 64))
			} else {
				fmt.Fprintf(&b, `<c r="%s" t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, ref, xmlEsc(v))
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</sheetData></worksheet>`)
	return b.String()
}
func cellRef(col, row int) string {
	var s string
	for col > 0 {
		r := (col - 1) % 26
		s = string(rune('A'+r)) + s
		col = (col - 1) / 26
	}
	return fmt.Sprintf("%s%d", s, row)
}
func xmlEsc(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func writeHTML(path string, b Brief) error {
	const page = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Baltic PriceWatch · Morning briefing</title><style>:root{color-scheme:light;--ink:#20282b;--muted:#697477;--paper:#f4f2ec;--card:#fff;--line:#deded7;--accent:#b85f3e}*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:15px/1.5 system-ui,-apple-system,Segoe UI,sans-serif}.wrap{max-width:1100px;margin:0 auto;padding:42px 24px}.eyebrow{text-transform:uppercase;letter-spacing:.14em;color:var(--muted);font-size:11px;font-weight:700}.head{display:flex;justify-content:space-between;align-items:end;gap:20px;margin-bottom:28px}h1{font-size:clamp(30px,5vw,48px);letter-spacing:-.04em;margin:8px 0 0}.date{color:var(--muted)}.cards{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:14px}.card{background:var(--card);border:1px solid var(--line);border-radius:14px;padding:22px;min-height:180px}.num{font-size:44px;line-height:1;font-weight:700;letter-spacing:-.05em;margin:18px 0 8px}.card p{color:var(--muted);margin:0}.detail{margin-top:30px;background:var(--card);border:1px solid var(--line);border-radius:14px;padding:22px}.detail h2{margin:0 0 12px;font-size:19px}.detail li{padding:7px 0;border-bottom:1px solid var(--line);overflow-wrap:anywhere}.foot{margin-top:20px;color:var(--muted);font-size:12px}@media(max-width:700px){.cards{grid-template-columns:1fr}.head{display:block}.date{margin-top:10px}}</style></head><body><main class="wrap"><div class="head"><div><div class="eyebrow">Baltic PriceWatch / Market intelligence</div><h1>Morning briefing</h1></div><div class="date">{{.Generated}}</div></div><section class="cards"><article class="card"><div class="eyebrow">Undercuts</div><div class="num">{{.Undercuts}}</div><p>Tracked prices below the 4.cena or manufacturer reference.</p></article><article class="card"><div class="eyebrow">Website drift</div><div class="num">{{.Drift}}</div><p>Manufacturer-site prices differing from the master data.</p></article><article class="card"><div class="eyebrow">Market moves</div><div class="num">{{.Moves}}</div><p>Price or availability changes against the previous observation.</p></article></section><section class="detail"><h2>Undercuts</h2>{{list .UnderRows}}</section><section class="detail"><h2>Website drift</h2>{{list .DriftRows}}</section><section class="detail"><h2>Market moves</h2>{{list .MoveRows}}</section><div class="foot">Generated locally by Baltic PriceWatch. Verify unusual prices with the retailer before acting.</div></main></body></html>`
	funcs := template.FuncMap{"list": func(items []string) template.HTML {
		if len(items) == 0 {
			return template.HTML("<p>No items detected.</p>")
		}
		var out strings.Builder
		out.WriteString("<ul>")
		for _, v := range items {
			out.WriteString("<li>")
			out.WriteString(template.HTMLEscapeString(v))
			out.WriteString("</li>")
		}
		out.WriteString("</ul>")
		return template.HTML(out.String())
	}}
	t, err := template.New("brief").Funcs(funcs).Parse(page)
	if err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return t.Execute(f, b)
}
