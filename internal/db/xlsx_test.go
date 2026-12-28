package db

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func TestReadXLSXTwoRowMergedHeaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.xlsx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	sheet := `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
<row r="1"><c r="A1" t="inlineStr"><is><t>MFR SKU</t></is></c><c r="B1" t="inlineStr"><is><t>Nosaukums</t></is></c><c r="C1" t="inlineStr"><is><t>4.cena</t></is></c><c r="E1" t="inlineStr"><is><t>5.cena</t></is></c><c r="G1" t="inlineStr"><is><t>MFR LV</t></is></c></row>
<row r="2"><c r="C2" t="inlineStr"><is><t>bez PVN</t></is></c><c r="D2" t="inlineStr"><is><t>ar PVN 21%</t></is></c><c r="E2" t="inlineStr"><is><t>bez PVN</t></is></c><c r="F2" t="inlineStr"><is><t>ar PVN 21%</t></is></c></row>
<row r="3"><c r="A3" t="inlineStr"><is><t>406Z</t></is></c><c r="B3" t="inlineStr"><is><t>Iemontējamā slēdzene 406Z</t></is></c><c r="C3"><v>20</v></c><c r="D3"><v>24.2</v></c><c r="E3"><v>30</v></c><c r="F3"><v>36.3</v></c><c r="G3"><v>25</v></c></row>
</sheetData><mergeCells count="5"><mergeCell ref="A1:A2"/><mergeCell ref="B1:B2"/><mergeCell ref="C1:D1"/><mergeCell ref="E1:F1"/><mergeCell ref="G1:G2"/></mergeCells></worksheet>`
	w, err := z.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = w.Write([]byte(sheet)); err != nil {
		t.Fatal(err)
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(t.TempDir(), "pricewatch.jsonl")
	d, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	count, err := d.ImportProducts(path)
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("expected one imported product, got %d", count)
	}
	p, err := d.ProductBySKU("406Z")
	if err != nil {
		t.Fatal(err)
	}
	if p.Price4 != 24.2 || p.Price4Net != 20 || p.Price4Gross != 24.2 || p.Price5Net != 30 || p.Price5Gross != 36.3 || p.MFRPrice != 25 {
		t.Fatalf("unexpected imported price columns: %+v", p)
	}
}
