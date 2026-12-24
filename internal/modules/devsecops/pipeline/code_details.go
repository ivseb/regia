package pipeline

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
)

// Il dettaglio di un rilievo del codice: ciò che serve a chi corregge, senza mai portarsi dietro un segreto.

const maxDetail = 300

// codeFindingDetails è il dettaglio salvato con un rilievo del codice (colonna details).
type codeFindingDetails struct {
	File string `json:"file"`
	Line int    `json:"line"`
	// Expected e Actual: che cosa ci dovrebbe essere e che cosa c'è, per una configurazione.
	Expected string `json:"expected,omitempty"`
	Actual   string `json:"actual,omitempty"`
	Platform string `json:"platform,omitempty"` // Dockerfile, Terraform, Kubernetes…
	Group    string `json:"group,omitempty"`    // l'argomento della regola, detto dallo strumento
	// Test: il file serve solo alle prove. Un segreto lì dentro di solito è finto, ma lo decide una persona.
	Test bool `json:"test,omitempty"`
	// Tool: che cosa ne dice lo strumento (not_exploitable…): si mostra, non decide al posto di chi risponde.
	Tool string `json:"tool_state,omitempty"`
}

func detailsOf(category string, f contract.CodeFinding) codeFindingDetails {
	d := codeFindingDetails{File: f.File, Line: f.Line, Platform: core.Clip(strings.TrimSpace(f.Platform), 60), Group: core.Clip(strings.TrimSpace(f.Group), 120),
		Test: isTestFile(f.File), Tool: core.Clip(strings.ToLower(strings.TrimSpace(f.ToolState)), 40)}
	if category == "config" && !aboutSecrets(f) {
		d.Expected, d.Actual = maskSecrets(f.Expected), maskSecrets(f.Actual)
	}
	return d
}

// aboutSecrets: la regola cerca password nelle configurazioni; il valore trovato è proprio il segreto.
func aboutSecrets(f contract.CodeFinding) bool {
	s := strings.ToLower(f.Rule + " " + f.Summary + " " + f.Group)
	return strings.Contains(s, "secret") || strings.Contains(s, "password")
}

var (
	urlCredentials = regexp.MustCompile(`(://[^/\s:@]*:)[^@\s/]+@`)
	namedSecret    = regexp.MustCompile(`(?i)((?:password|passwd|pwd|secret|token|api[_-]?key|access[_-]?key|credential|authorization|bearer)[\w-]*["']?\s*[=: ]\s*["']?)[^\s"',;&]{4,}`)
	longToken      = regexp.MustCompile(`[A-Za-z0-9+/_=-]{24,}`)
)

// maskSecrets copre ciò che in una riga di configurazione può essere un segreto: credenziali negli indirizzi, valori di
// campi che si chiamano come un segreto, parole lunghe che mescolano lettere e cifre.
func maskSecrets(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	s = urlCredentials.ReplaceAllString(s, "${1}***@")
	s = namedSecret.ReplaceAllString(s, "${1}***")
	s = longToken.ReplaceAllStringFunc(s, func(w string) string {
		if strings.ContainsAny(w, "0123456789") && strings.ContainsAny(strings.ToLower(w), "abcdefghijklmnopqrstuvwxyz") && !strings.Contains(w, "/") {
			return "***"
		}
		return w
	})
	return core.Clip(s, maxDetail)
}

var testFolders = []string{"test", "tests", "__tests__", "spec", "specs", "testdata", "fixtures", "__fixtures__", "mocks", "__mocks__", "e2e"}

// isTestFile riconosce i file che servono solo alle prove, dal nome o dalla cartella.
func isTestFile(file string) bool {
	parts := strings.Split(strings.ToLower(strings.Trim(file, "/")), "/")
	name := parts[len(parts)-1]
	base := strings.TrimSuffix(name, path.Ext(name))
	for _, end := range []string{".test", ".spec", "_test", "-test"} {
		if strings.HasSuffix(base, end) {
			return true
		}
	}
	return slices.ContainsFunc(parts[:len(parts)-1], func(p string) bool { return slices.Contains(testFolders, p) }) || base == "test"
}

// codeValidity normalizza ciò che uno strumento dice di un segreto: vale ancora, non vale più, non si sa. Vuoto per ciò
// che non è un segreto e per chi non lo controlla.
func codeValidity(category, given string) string {
	if category != "secret" {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(given)) {
	case "valid", "active", "verified", "live":
		return "valid"
	case "invalid", "inactive", "revoked", "expired":
		return "invalid"
	case "unknown", "unverified":
		return "unknown"
	}
	return ""
}
