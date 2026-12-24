package checkmarx

import (
	"strconv"
	"strings"
	"time"

	"regia/internal/modules/devsecops/contract/result"
	"regia/internal/platform/xlsx"
)

// columns: come si chiamano le colonne nei fogli, in italiano e in inglese. Il foglio si riconosce da queste, non dal nome.
var columns = map[string][]string{
	"project":     {"progetto", "project", "project name"},
	"branch":      {"branch", "ramo"},
	"scanned":     {"data scansione", "scan date"},
	"severity":    {"severity", "gravità"},
	"state":       {"stato", "state"},
	"status":      {"status"},
	"description": {"descrizione", "description"},
	"id":          {"id risultato", "result id"},
	"image":       {"immagine", "image", "image name"},
	"tag":         {"tag", "image tag"},
	"imageFile":   {"file immagine", "image file"},
	"package":     {"pacchetto", "package", "package name"},
	"version":     {"versione", "version", "package version"},
	"cve":         {"cve", "cve id"},
	"fixed":       {"versione consigliata", "recommended version"},
	"references":  {"riferimenti", "references"},
	"query":       {"query", "query name"},
	"group":       {"gruppo", "group"},
	"platform":    {"piattaforma", "platform"},
	"file":        {"file", "file name"},
	"line":        {"riga", "line"},
	"expected":    {"valore atteso", "expected value"},
	"actual":      {"valore attuale", "actual value"},
	"docs":        {"documentazione", "documentation"},
	"rule":        {"regola", "rule", "rule name"},
	"validity":    {"validità", "validity"},
	"ruleText":    {"descrizione regola", "rule description"},
}

type header map[string]int

func readHeader(row []string) header {
	at := map[string]int{}
	for i, c := range row {
		k := strings.ToLower(strings.Join(strings.Fields(c), " "))
		if _, seen := at[k]; k != "" && !seen {
			at[k] = i
		}
	}
	h := header{}
	for field, names := range columns {
		for _, n := range names {
			if i, ok := at[n]; ok {
				h[field] = i
				break
			}
		}
	}
	return h
}

func (h header) has(fields ...string) bool {
	for _, f := range fields {
		if _, ok := h[f]; !ok {
			return false
		}
	}
	return true
}

// kind riconosce il tipo di foglio dalle colonne che ha solo lui. Vuoto se non è un foglio di risultati.
func (h header) kind() string {
	switch {
	case !h.has("project", "severity"):
		return ""
	case h.has("image", "package", "cve"):
		return Containers
	case h.has("package", "cve"):
		return Libraries
	case h.has("rule", "validity"):
		return Secrets
	case h.has("query", "expected"):
		return Config
	case h.has("query", "file"):
		return Code
	}
	return ""
}

type line struct {
	h     header
	cells []string
}

func (l line) get(field string) string {
	if i, ok := l.h[field]; ok && i < len(l.cells) {
		return strings.TrimSpace(l.cells[i])
	}
	return ""
}

func (l line) number(field string) int {
	n, _ := strconv.ParseFloat(l.get(field), 64)
	return int(n)
}

// Problem è un foglio, o una parte di foglio, che non si importa e perché.
type Problem struct {
	Sheet string `json:"sheet"`
	// Code: unknown_sheet (non è un foglio di risultati) o skipped_rows (righe senza progetto o senza ciò che serve).
	Code string `json:"code"`
	Rows int    `json:"rows"`
}

// Sheets legge i fogli Excel dei risultati e li raccoglie per progetto e ramo. Un foglio elenca solo i progetti con
// problemi: quelli che non ci sono restano come sono. now vale dove manca la data della scansione.
func Sheets(sheets []xlsx.Sheet, loc *time.Location, now time.Time) (out []*Delivery, problems []Problem) {
	byKey := map[string]*Delivery{}
	for _, s := range sheets {
		if len(s.Rows) == 0 {
			continue
		}
		h := readHeader(s.Rows[0])
		kind := h.kind()
		if kind == "" {
			problems = append(problems, Problem{Sheet: s.Name, Code: "unknown_sheet", Rows: len(s.Rows) - 1})
			continue
		}
		skipped := 0
		for _, cells := range s.Rows[1:] {
			l := line{h, cells}
			if l.get("project") == "" || l.get("severity") == "" {
				skipped++
				continue
			}
			key := l.get("project") + "\x00" + l.get("branch")
			d := byKey[key]
			if d == nil {
				d = newDelivery(l.get("project"), l.get("branch"))
				byKey[key] = d
				out = append(out, d)
			}
			if at, ok := scanDate(l.get("scanned"), loc); ok && at.After(d.ScannedAt) && !at.After(now) {
				d.ScannedAt = at
			}
			d.Covers(kind)
			if !fixed(l.get("status")) && !l.addTo(d, kind) {
				skipped++
			}
		}
		if skipped > 0 {
			problems = append(problems, Problem{Sheet: s.Name, Code: "skipped_rows", Rows: skipped})
		}
	}
	for _, d := range out {
		if d.ScannedAt.IsZero() {
			d.ScannedAt = now
		}
	}
	return out, problems
}

func scanDate(cell string, loc *time.Location) (time.Time, bool) {
	if t, ok := xlsx.Date(cell, loc); ok {
		return t, true
	}
	for _, f := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05", "2006-01-02", "02/01/2006 15:04", "02/01/2006"} {
		if t, err := time.ParseInLocation(f, cell, loc); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// addTo aggiunge la riga alla consegna; false se le manca ciò che la identifica.
func (l line) addTo(d *Delivery, kind string) bool {
	severity, tool := l.get("severity"), state(l.get("state"))
	switch kind {
	case Libraries:
		v := library(l.get("package"))
		v.ID, v.Severity, v.FixedIn, v.Summary, v.URL, v.ToolState = l.get("cve"), severity, l.get("fixed"), clean(l.get("description")), webAddress(l.get("references")), tool
		if v.ID == "" || v.Package == "" {
			return false
		}
		d.addVulnerability(kind, v)
	case Containers:
		v := result.Vulnerability{ID: l.get("cve"), Package: l.get("package"), Version: l.get("version"), Severity: severity, Summary: clean(l.get("description")),
			Layer: "image", Image: imageName(l.get("image"), l.get("tag")), ImageFile: l.get("imageFile"), ToolState: tool}
		if v.ID == "" || v.Package == "" {
			return false
		}
		d.addVulnerability(kind, v)
	case Secrets:
		if l.get("rule") == "" {
			return false
		}
		d.addFinding(kind, result.CodeFinding{Rule: l.get("rule"), Severity: severity, File: l.get("file"), Line: l.number("line"), Summary: clean(l.get("ruleText")),
			Validity: l.get("validity"), ToolState: tool, Fingerprint: l.get("id")})
	default:
		if l.get("query") == "" {
			return false
		}
		d.addFinding(kind, result.CodeFinding{Rule: l.get("query"), Severity: severity, File: l.get("file"), Line: l.number("line"), Summary: clean(l.get("description")),
			Expected: l.get("expected"), Actual: l.get("actual"), Platform: l.get("platform"), Group: l.get("group"), URL: webAddress(l.get("docs")), ToolState: tool, Fingerprint: l.get("id")})
	}
	return true
}
