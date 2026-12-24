// Package checkmarx traduce i risultati di Checkmarx One nelle consegne che Regia riceve da ogni pipeline: analisi delle
// librerie e delle immagini, e rilievi del codice. Legge il file JSON scritto dal suo programma e i fogli Excel che una
// persona scarica. Non parla con Checkmarx: chi chiama porta il file, e da lì in poi il percorso è quello di tutti.
//
// Lo usa anche regia-ci, che gira nelle pipeline: qui niente database.
package checkmarx

import (
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"regia/internal/modules/devsecops/contract/result"
)

// I tipi di analisi. Il nome è anche quello che si scrive nei comandi.
const (
	Libraries  = "sca"
	Containers = "containers"
	Config     = "config"
	Secrets    = "secrets"
	Code       = "code"
)

// Kinds sono i tipi di analisi, nell'ordine in cui si mostrano.
var Kinds = []string{Libraries, Containers, Config, Secrets, Code}

// Scanner dà il nome della fonte per un tipo: ogni tipo ha la sua, perché ciascun invio è il quadro completo della sua
// fonte e un foglio con le sole librerie non deve chiudere i problemi delle immagini.
func Scanner(kind string) string {
	if kind == Libraries || kind == Containers {
		return "checkmarx-" + kind
	}
	return "checkmarx"
}

var categories = map[string]string{Config: "config", Secrets: "secret", Code: "code"}

// Delivery sono i risultati di un progetto e di un ramo.
type Delivery struct {
	Project   string
	Branch    string
	ScannedAt time.Time
	// Kinds: i tipi analizzati, anche se senza risultati.
	Kinds           []string
	Vulnerabilities map[string][]result.Vulnerability // per tipo: librerie, immagini
	Findings        map[string][]result.CodeFinding   // per tipo: configurazioni, segreti, codice
}

func newDelivery(project, branch string) *Delivery {
	return &Delivery{Project: project, Branch: branch, Vulnerabilities: map[string][]result.Vulnerability{}, Findings: map[string][]result.CodeFinding{}}
}

// Covers segna un tipo come analizzato: se non ha risultati, vuol dire che non c'è niente.
func (d *Delivery) Covers(kind string) {
	if !slices.Contains(d.Kinds, kind) {
		d.Kinds = append(d.Kinds, kind)
		slices.SortFunc(d.Kinds, func(a, b string) int { return slices.Index(Kinds, a) - slices.Index(Kinds, b) })
	}
}

// Count dice quanti risultati ci sono di un tipo.
func (d *Delivery) Count(kind string) int {
	return len(d.Vulnerabilities[kind]) + len(d.Findings[kind])
}

// Report sono le vulnerabilità di un'analisi: librerie o immagini.
type Report struct {
	Scanner         string
	Vulnerabilities []result.Vulnerability
}

// Scan sono i rilievi di un'analisi: configurazioni, segreti o errori nel codice.
type Scan struct {
	Category string
	Scanner  string
	Findings []result.CodeFinding
}

// Reports sono le consegne di librerie e immagini, senza servizio né versione: li mette chi le invia.
func (d *Delivery) Reports() []Report {
	out := []Report{}
	for _, k := range d.Kinds {
		if k == Libraries || k == Containers {
			out = append(out, Report{Scanner: Scanner(k), Vulnerabilities: d.Vulnerabilities[k]})
		}
	}
	return out
}

// Scans sono le consegne di configurazioni, segreti ed errori nel codice, come in Reports.
func (d *Delivery) Scans() []Scan {
	out := []Scan{}
	for _, k := range d.Kinds {
		if c := categories[k]; c != "" {
			out = append(out, Scan{Category: c, Scanner: Scanner(k), Findings: d.Findings[k]})
		}
	}
	return out
}

func (d *Delivery) addVulnerability(kind string, v result.Vulnerability) {
	d.Covers(kind)
	d.Vulnerabilities[kind] = append(d.Vulnerabilities[kind], v)
}

func (d *Delivery) addFinding(kind string, f result.CodeFinding) {
	d.Covers(kind)
	f.File = strings.TrimPrefix(strings.TrimSpace(f.File), "/")
	switch {
	case kind == Secrets:
		f.Expected, f.Actual = "", ""
	case mentionsSecret.MatchString(f.Rule): // il valore trovato è la password stessa
		f.Expected, f.Actual = "", ""
	}
	// Lo stesso identificativo può stare su più righe dello stesso file: sono punti diversi da correggere.
	if f.Fingerprint != "" {
		n := 0
		for _, x := range d.Findings[kind] {
			if x.Rule == f.Rule && x.File == f.File && (x.Fingerprint == f.Fingerprint || strings.HasPrefix(x.Fingerprint, f.Fingerprint+"#")) {
				n++
			}
		}
		if n > 0 {
			f.Fingerprint += "#" + strconv.Itoa(n+1)
		}
	}
	d.Findings[kind] = append(d.Findings[kind], f)
}

var mentionsSecret = regexp.MustCompile(`(?i)password|secret|token|credential|api.?key`)

// library costruisce una libreria vulnerabile dal suo identificativo («Npm-lodash-4.17.20»).
func library(identifier string) result.Vulnerability {
	kind, rest, ok := strings.Cut(strings.TrimSpace(identifier), "-")
	if !ok {
		return result.Vulnerability{Package: identifier, Layer: "app"}
	}
	name, version := splitVersion(rest)
	return result.Vulnerability{Package: name, Version: version, PURL: purl(strings.ToLower(kind), name, version), Layer: "app"}
}

// Il primo trattino seguito da un numero con un punto apre la versione: «es6-promise-4.2.8», «core-2.0.0-beta.1».
var versionStart = regexp.MustCompile(`-v?\d+\.`)

func splitVersion(s string) (name, version string) {
	if m := versionStart.FindStringIndex(s); m != nil && m[0] > 0 {
		return s[:m[0]], s[m[0]+1:]
	}
	if i := strings.LastIndex(s, "-"); i > 0 {
		return s[:i], s[i+1:]
	}
	return s, ""
}

var purlTypes = map[string]string{"npm": "npm", "maven": "maven", "python": "pypi", "pypi": "pypi", "nuget": "nuget", "php": "composer", "composer": "composer",
	"packagist": "composer", "go": "golang", "golang": "golang", "ruby": "gem", "gem": "gem", "cargo": "cargo", "rust": "cargo"}

// purl scrive l'indirizzo universale del pacchetto, lo stesso che scrivono gli altri strumenti: così un problema trovato
// da due analisi è uno solo. Vuoto per i gestori che non si conoscono.
func purl(manager, name, version string) string {
	t := purlTypes[manager]
	if t == "" || name == "" {
		return ""
	}
	if t == "maven" {
		name = strings.Replace(name, ":", "/", 1)
	}
	parts := strings.Split(name, "/")
	for i, p := range parts {
		parts[i] = strings.ReplaceAll(url.PathEscape(p), "@", "%40")
	}
	out := "pkg:" + t + "/" + strings.Join(parts, "/")
	if version != "" {
		out += "@" + url.PathEscape(version)
	}
	return out
}

// state è la decisione presa in Checkmarx, se una c'è: «da verificare» non lo è.
func state(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "to_verify" {
		return ""
	}
	return s
}

func fixed(status string) bool { return strings.EqualFold(strings.TrimSpace(status), "FIXED") }

var takenFrom = regexp.MustCompile(`\s*\[Taken from[^\]]*\]\s*$`)

// clean toglie la firma dello strumento in fondo ai testi delle regole.
func clean(s string) string { return strings.TrimSpace(takenFrom.ReplaceAllString(s, "")) }

func imageName(name, tag string) string {
	name, tag = strings.TrimSpace(name), strings.TrimSpace(tag)
	if name == "" || tag == "" || strings.Contains(name[strings.LastIndex(name, "/")+1:], ":") {
		return name
	}
	if strings.HasPrefix(tag, "sha256:") {
		return name + "@" + tag
	}
	return name + ":" + tag
}

func webAddress(s string) string {
	for f := range strings.FieldsFuncSeq(s, func(r rune) bool { return r == ' ' || r == ',' || r == ';' || r == '\n' }) {
		if strings.HasPrefix(f, "https://") || strings.HasPrefix(f, "http://") {
			return f
		}
	}
	return ""
}
