package db

import (
	"archive/zip"
	"encoding/xml"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type xlsxCell struct {
	Ref    string `xml:"r,attr"`
	Type   string `xml:"t,attr"`
	Value  string `xml:"v"`
	Inline struct {
		Text string `xml:"t"`
	} `xml:"is"`
}
type xlsxRow struct {
	Index int        `xml:"r,attr"`
	Cells []xlsxCell `xml:"c"`
}
type xlsxMerge struct {
	Ref string `xml:"ref,attr"`
}
type xlsxSheet struct {
	Rows   []xlsxRow   `xml:"sheetData>row"`
	Merges []xlsxMerge `xml:"mergeCells>mergeCell"`
}

// readXLSXRows supports both ordinary one-row column headers and the common
// two-row manufacturer layout where e.g. "4.cena" is merged above "bez PVN"
// and "ar PVN 21%". It returns a normalized logical header as row zero.
func readXLSXRows(path string) ([][]string, error) {
	z, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	files := map[string]*zip.File{}
	for _, f := range z.File {
		files[filepath.ToSlash(f.Name)] = f
	}
	shared, err := readSharedStrings(files["xl/sharedStrings.xml"])
	if err != nil {
		return nil, err
	}
	var sheetPaths []string
	for name := range files {
		if strings.HasPrefix(name, "xl/worksheets/sheet") && strings.HasSuffix(name, ".xml") {
			sheetPaths = append(sheetPaths, name)
		}
	}
	if len(sheetPaths) == 0 {
		return nil, fmt.Errorf("XLSX has no worksheets")
	}
	sort.Strings(sheetPaths)
	var bestRows [][]string
	bestScore := -1
	for _, name := range sheetPaths {
		f, e := files[name].Open()
		if e != nil {
			continue
		}
		var sh xlsxSheet
		e = xml.NewDecoder(f).Decode(&sh)
		_ = f.Close()
		if e != nil {
			continue
		}
		maxRow := len(sh.Rows)
		for ri, row := range sh.Rows {
			if row.Index > maxRow {
				maxRow = row.Index
			}
			_ = ri
		}
		rows := make([][]string, maxRow)
		for ri, row := range sh.Rows {
			rowIndex := ri
			if row.Index > 0 {
				rowIndex = row.Index - 1
			}
			max := -1
			cols := map[int]string{}
			for _, c := range row.Cells {
				col := columnIndex(c.Ref)
				if col < 0 {
					continue
				}
				v := c.Value
				switch c.Type {
				case "s":
					if n, x := strconv.Atoi(v); x == nil && n >= 0 && n < len(shared) {
						v = shared[n]
					}
				case "inlineStr":
					v = c.Inline.Text
				}
				cols[col] = v
				if col > max {
					max = col
				}
			}
			if max < 0 {
				rows[rowIndex] = []string{}
				continue
			}
			vals := make([]string, max+1)
			for i, v := range cols {
				vals[i] = v
			}
			rows[rowIndex] = vals
		}
		fillMergedHeaderCells(rows, sh.Merges)
		header, headerRows, score := detectHeader(rows)
		if score > bestScore {
			bestScore = score
			bestRows = append([][]string{header}, rows[headerRows:]...)
		}
	}
	if bestScore < 4 || len(bestRows) < 2 {
		return nil, fmt.Errorf("could not find a product master table in XLSX (requires SKU and title headers)")
	}
	return bestRows, nil
}

func readSharedStrings(f *zip.File) ([]string, error) {
	if f == nil {
		return nil, nil
	}
	r, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	dec := xml.NewDecoder(r)
	var shared []string
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		if st, ok := tok.(xml.StartElement); ok && st.Name.Local == "si" {
			var v struct {
				T    string `xml:"t"`
				Runs []struct {
					T string `xml:"t"`
				} `xml:"r"`
			}
			if e := dec.DecodeElement(&v, &st); e != nil {
				return nil, e
			}
			txt := v.T
			for _, run := range v.Runs {
				txt += run.T
			}
			shared = append(shared, txt)
		}
	}
	return shared, nil
}

func detectHeader(rows [][]string) ([]string, int, int) {
	bestScore := -1
	var bestHeader []string
	bestStart := 0
	for i := 0; i < len(rows); i++ {
		// Prefer a normal one-row header when it already identifies SKU/title.
		idx := headerIndex(rows[i])
		score := headerScore(idx)
		if score > bestScore && score >= 4 {
			bestScore, bestHeader, bestStart = score, rows[i], i+1
		}
		// Otherwise join adjacent rows. This resolves merged group headings.
		if i+1 < len(rows) {
			combined := combineHeaderRows(rows[i], rows[i+1])
			pairScore := headerScore(headerIndex(combined))
			if pairScore > bestScore && pairScore >= 4 {
				bestScore, bestHeader, bestStart = pairScore, combined, i+2
			}
		}
	}
	if bestScore < 0 {
		return nil, 0, -1
	}
	return bestHeader, bestStart, bestScore
}

func headerScore(idx map[string]int) int {
	score := 0
	if _, ok := idx["sku"]; ok {
		score += 2
	}
	if _, ok := idx["title"]; ok {
		score += 2
	}
	for _, key := range []string{"ean", "price_4", "price_4_gross", "price_4_net", "price_5_gross", "price_5_net", "mfr_price", "base_code"} {
		if _, ok := idx[key]; ok {
			score++
		}
	}
	return score
}

func combineHeaderRows(top, bottom []string) []string {
	n := len(top)
	if len(bottom) > n {
		n = len(bottom)
	}
	out := make([]string, n)
	for i := 0; i < n; i++ {
		var parts []string
		topValue := ""
		if i < len(top) {
			topValue = strings.TrimSpace(top[i])
		}
		bottomValue := ""
		if i < len(bottom) {
			bottomValue = strings.TrimSpace(bottom[i])
		}
		if topValue != "" {
			parts = append(parts, topValue)
		}
		if bottomValue != "" && !strings.EqualFold(bottomValue, topValue) {
			parts = append(parts, bottomValue)
		}
		out[i] = strings.Join(parts, " ")
	}
	return out
}

func fillMergedHeaderCells(rows [][]string, merges []xlsxMerge) {
	// Header merges are usually horizontal. Handle rectangular merges as well,
	// but only copy values from the top-left cell and only across early rows.
	for _, merge := range merges {
		parts := strings.Split(merge.Ref, ":")
		if len(parts) != 2 {
			continue
		}
		c1, r1 := cellCoordinates(parts[0])
		c2, r2 := cellCoordinates(parts[1])
		if c1 < 0 || c2 < c1 || r1 < 0 || r2 < r1 || r1 >= 8 {
			continue
		}
		if r1 >= len(rows) || c1 >= len(rows[r1]) {
			continue
		}
		value := rows[r1][c1]
		if value == "" {
			continue
		}
		for r := r1; r <= r2 && r < len(rows) && r < 8; r++ {
			if len(rows[r]) <= c2 {
				rows[r] = append(rows[r], make([]string, c2+1-len(rows[r]))...)
			}
			for c := c1; c <= c2; c++ {
				if rows[r][c] == "" {
					rows[r][c] = value
				}
			}
		}
	}
}

var cellRefRE = regexp.MustCompile(`^([A-Z]+)([0-9]+)$`)

func cellCoordinates(ref string) (int, int) {
	m := cellRefRE.FindStringSubmatch(strings.ToUpper(ref))
	if len(m) < 3 {
		return -1, -1
	}
	col := columnIndex(m[1])
	row, err := strconv.Atoi(m[2])
	if err != nil {
		return -1, -1
	}
	return col, row - 1
}

func columnIndex(ref string) int {
	m := regexp.MustCompile(`^([A-Z]+)`).FindStringSubmatch(strings.ToUpper(ref))
	if len(m) < 2 {
		return -1
	}
	n := 0
	for _, r := range m[1] {
		n = n*26 + int(r-'A'+1)
	}
	return n - 1
}

func sortStrings(v []string) { sort.Strings(v) }
