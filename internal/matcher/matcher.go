package matcher

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/baltic-pricewatch/baltic-pricewatch/internal/db"
	"github.com/baltic-pricewatch/baltic-pricewatch/internal/engine"
)

type Result struct {
	Score        int
	Accepted     bool
	Reasons      []string
	HardMismatch bool
}
type specs struct{ code, backset, cylinder, finish, family, kit string }

var backsetRE = regexp.MustCompile(`(?i)\b(\d{2})\s*[/x×-]\s*(\d{2})\b`)
var codeRE = regexp.MustCompile(`(?i)\b(\d{3,5}[a-z]{0,2}(?:-\d{3,8}(?:/\d+)?)?)\b`)
var categoryTerms = map[string][]string{"lock": {"iemontējamā slēdzene", "ieliekamā slēdzene", "durvju slēdzene", "mortise lock", "įleidžiama spyna", "įleidžiamoji spyna", "süvislukk", "süvistatav lukk", "ukselukk", "lock body"}, "cylinder": {"cilindra mehānisms", "cilindrs", "cilindras", "silinder", "cylinder"}, "handle": {"durvju rokturis", "durų rankena", "uksekäepide", "door handle"}}
var finishTerms = map[string][]string{"zinc": {"zinc", "cink", "cinkuot", "galvaniz", "tsink"}, "chrome": {"chrome", "hrom", "chrom", "kroom"}, "white": {"white", "balts", "balta", "valge"}, "brown": {"brown", "brūns", "rudas", "pruun"}, "black": {"black", "melns", "juodas", "must"}, "brass": {"brass", "misiņ", "žalvar", "messing"}}

func Match(p db.Product, c engine.Candidate) Result {
	var r Result
	pt, ct := normalize(p.Title+" "+p.Category), normalize(c.Title)
	cs := parseSpecs(c.Title)
	// Exact identifiers outrank descriptive similarity and kit-scope hints.
	// A conflicting EAN is a hard stop when both sides provide one.
	if p.EAN != "" && c.EAN != "" {
		if normalize(p.EAN) == normalize(c.EAN) {
			r.Score += 150
			r.Reasons = append(r.Reasons, "exact EAN")
		} else {
			r.HardMismatch = true
			r.Reasons = append(r.Reasons, "EAN mismatch")
			r.Accepted = false
			return r
		}
	}
	if c.SKU != "" && normalize(c.SKU) == normalize(p.SKU) {
		r.Score += 100
		r.Reasons = append(r.Reasons, "exact manufacturer SKU")
	}
	if p.BaseCode != "" {
		want, got := normalizeCode(p.BaseCode), normalizeCode(cs.code)
		if got == want && got != "" {
			r.Score += 70
			r.Reasons = append(r.Reasons, "exact base code")
		} else if got != "" && got != want {
			r.Score -= 100
			r.HardMismatch = true
			r.Reasons = append(r.Reasons, "base-code mismatch: expected "+p.BaseCode+", found "+cs.code)
		}
	}
	if p.Family != "" && strings.Contains(ct, normalize(p.Family)) {
		r.Score += 22
		r.Reasons = append(r.Reasons, "family code")
	}
	if p.Brand != "" && strings.Contains(ct, normalize(p.Brand)) {
		r.Score += 10
		r.Reasons = append(r.Reasons, "brand")
	}
	if p.Backset != "" {
		want, got := normalize(p.Backset), normalize(cs.backset)
		if got == want {
			r.Score += 16
			r.Reasons = append(r.Reasons, "matching backset/centre")
		} else if got != "" && got != want {
			r.Score -= 24
			r.HardMismatch = true
			r.Reasons = append(r.Reasons, "backset/centre mismatch")
		}
	}
	if p.Cylinder != "" {
		want, got := normalizeCylinder(p.Cylinder), normalizeCylinder(cs.cylinder)
		if got == want && got != "" {
			r.Score += 12
			r.Reasons = append(r.Reasons, "cylinder configuration")
		} else if got != "" && want != "" && got != want {
			r.Score -= 16
			r.HardMismatch = true
			r.Reasons = append(r.Reasons, "cylinder configuration mismatch")
		}
	}
	if p.Finish != "" {
		want, got := canonicalFinish(p.Finish), canonicalFinish(cs.finish)
		if got == want && got != "" {
			r.Score += 8
			r.Reasons = append(r.Reasons, "finish")
		} else if got != "" && want != "" && got != want {
			r.Score -= 8
			r.Reasons = append(r.Reasons, "finish differs")
		}
	}
	if p.KitScope != "" {
		want, got := normalize(p.KitScope), normalize(cs.kit)
		if want == got && got != "" {
			r.Score += 5
			r.Reasons = append(r.Reasons, "kit scope")
		} else if got != "" && want != got {
			r.Score -= 6
			r.Reasons = append(r.Reasons, "kit scope may differ")
		}
	}
	if containsAny(pt+" "+ct, categoryTerms["lock"]) {
		r.Score += 5
		r.Reasons = append(r.Reasons, "lock terminology (LV/LT/EE)")
	}
	common := 0
	for _, w := range strings.Fields(pt) {
		if len(w) >= 4 && strings.Contains(ct, w) {
			common++
		}
	}
	if common > 4 {
		common = 4
	}
	r.Score += common * 2
	r.Accepted = !r.HardMismatch && r.Score >= 35
	return r
}
func normalizeCode(s string) string {
	// Preserve every digit and letter in the full article code. Removing only
	// separators means 406C and 406C-35802/2 remain different identifiers.
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(s)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parseSpecs(s string) specs {
	n := normalize(s)
	var x specs
	if m := codeRE.FindStringSubmatch(s); len(m) > 1 {
		x.code = strings.ToUpper(m[1])
	}
	if m := backsetRE.FindStringSubmatch(s); len(m) > 2 {
		x.backset = m[1] + "/" + m[2]
	}
	up := strings.ToUpper(s)
	for _, v := range []string{"CMH", "CMP"} {
		if strings.Contains(up, v) {
			x.cylinder = v
			break
		}
	}
	if containsAny(n, []string{"bez cil meh", "bez cilindra", "without cylinder", "be cil", "be cilindro"}) {
		x.cylinder = "no-cylinder"
	}
	for k, terms := range finishTerms {
		if containsAny(n, terms) {
			x.finish = k
			break
		}
	}
	for _, v := range []string{"ZV45", "ZV", "AGRA", "VALNE"} {
		if strings.Contains(up, v) {
			x.family = v
			break
		}
	}
	if containsAny(n, []string{"komplekts", "komplektas", "komplekt", "kit", "set"}) {
		x.kit = "kit"
	} else if containsAny(n, []string{"tikai slēdzene", "lock only", "be ranken", "bez roktura"}) {
		x.kit = "lock_only"
	}
	return x
}
func canonicalFinish(s string) string {
	n := normalize(s)
	for k, terms := range finishTerms {
		if n == k || containsAny(n, terms) {
			return k
		}
	}
	return n
}
func containsAny(s string, terms []string) bool {
	for _, t := range terms {
		if t != "" && strings.Contains(s, normalize(t)) {
			return true
		}
	}
	return false
}
func normalize(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	space := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	return strings.TrimSpace(b.String())
}

func normalizeCylinder(s string) string {
	n := normalize(s)
	if containsAny(n, []string{"bez cil meh", "bez cilindra", "without cylinder", "be cil", "be cilindro", "no cylinder"}) {
		return "no-cylinder"
	}
	if strings.Contains(strings.ToUpper(s), "CMH") {
		return "CMH"
	}
	if strings.Contains(strings.ToUpper(s), "CMP") {
		return "CMP"
	}
	return n
}
