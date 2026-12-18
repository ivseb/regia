package devsecops

import (
	"regexp"
	"slices"
	"strings"
)

// Famiglie dei controlli osservati (/devsecops/adherence): i nomi dei job arrivano dalle pipeline
// così come sono («e2e (2/4)», «ci / test (push)», «goreleaser (archives, sbom, image)»), a
// decine. Per dire a colpo d'occhio cosa fa la pipeline di un servizio ogni controllo si mette
// in una famiglia (build, test, qualità, vulnerabilità, SBOM, rilascio, aggiornamenti) letta dal
// nome o, se il catalogo della politica lo riconosce, dal suo controllo. È solo lettura: la
// politica e la sua aderenza restano sui controlli del catalogo.

// Famiglie, nell'ordine delle colonne.
const (
	FamilyBuild   = "build"
	FamilyTest    = "test"
	FamilyQuality = "quality"
	FamilyVuln    = "vuln"
	FamilySBOM    = "sbom"
	FamilyDeploy  = "deploy"
	FamilyUpdates = "updates"
	FamilyOther   = "other"
)

// observedFamilies: le famiglie mostrate in colonna («other» non ha colonna).
var observedFamilies = []string{FamilyBuild, FamilyTest, FamilyQuality, FamilyVuln, FamilySBOM, FamilyDeploy, FamilyUpdates}

// catalogFamily: la famiglia dei controlli del catalogo di partenza.
var catalogFamily = map[string]string{
	"test": FamilyTest, "lint": FamilyQuality, "secrets": FamilyQuality, "sast": FamilyQuality,
	"dependencies": FamilyVuln, "image": FamilyVuln,
}

var familyTokens = []struct {
	family string
	tokens []string
}{
	{FamilyVuln, []string{"vulnerabilita", "vulnerabilit", "vulnerabilities", "vulnerability", "vuln", "grype", "trivy", "osv", "cve", "cves", "sca", "snyk"}},
	{FamilySBOM, []string{"sbom", "cyclonedx", "spdx"}},
	{FamilyUpdates, []string{"dependabot", "renovate", "updates"}},
	{FamilyTest, []string{"test", "tests", "testing", "e2e", "unit", "integration", "smoke", "perf", "benchmark", "race"}},
	{FamilyQuality, []string{"lint", "linter", "fmt", "format", "actionlint", "sonar", "sonarqube", "codeql", "semgrep", "sast", "gitleaks", "secrets", "vet"}},
	{FamilyDeploy, []string{"deploy", "release", "publish", "goreleaser", "pages", "maven", "npm", "nuget", "pypi", "packagist", "provenance"}},
	{FamilyBuild, []string{"build", "builds", "compile", "docker", "image", "immagine", "helm", "packaging", "package"}},
}

// serviceTokens: job di servizio della pipeline (decidono cosa eseguire, riportano uno stato):
// non sono controlli, restano tra gli altri.
var serviceTokens = []string{"report", "status", "changed", "changes", "resolve", "detect", "verify"}

var (
	tokenRe = regexp.MustCompile(`[a-z0-9]+`)
	parenRe = regexp.MustCompile(`\s*\([^()]*\)\s*$`)
)

// templateName: un nome con un segnaposto della matrice non risolto («sdk-node (node ${{ matrix.node }})»):
// è la definizione del job, non una sua esecuzione.
func templateName(name string) bool { return strings.Contains(name, "${{") }

// checkGroup: il nome senza la variante tra parentesi in fondo («e2e (2/4)» → «e2e»).
func checkGroup(name string) string {
	g := strings.TrimSpace(parenRe.ReplaceAllString(name, ""))
	if g == "" {
		return strings.TrimSpace(name)
	}
	return g
}

func tokenFamily(s string) string {
	toks := tokenRe.FindAllString(strings.ToLower(s), -1)
	if strings.Contains(strings.ToLower(s), "end-to-end") {
		toks = append(toks, "e2e")
	}
	for _, f := range familyTokens {
		for _, t := range f.tokens {
			if slices.Contains(toks, t) {
				return f.family
			}
		}
	}
	return FamilyOther
}

// checkFamily: la famiglia di un controllo. control è la chiave del catalogo, se riconosciuto.
// Si guarda prima il nome senza la variante, poi il nome intero («go (fmt, vet, build, test)»).
func checkFamily(name, control string) string {
	if f := catalogFamily[control]; f != "" {
		return f
	}
	head := checkGroup(name)
	if toks := tokenRe.FindAllString(strings.ToLower(head), -1); slices.ContainsFunc(serviceTokens, func(t string) bool { return slices.Contains(toks, t) }) {
		return FamilyOther
	}
	if f := tokenFamily(head); f != FamilyOther {
		return f
	}
	return tokenFamily(name)
}

// ObservedFamily è l'esito di una famiglia di controlli per un servizio.
type ObservedFamily struct {
	Key string `json:"key"`
	// Outcome: failed se un controllo della famiglia è fallito, passed se almeno uno è passato,
	// skipped se sono tutti saltati; vuoto se la pipeline non ne riporta.
	Outcome string `json:"outcome"`
	// Checks: quanti controlli della famiglia la pipeline riporta.
	Checks int `json:"checks"`
	// Artifact: l'esito viene dal dato arrivato a Regia (analisi, SBOM, rilascio), non da un controllo.
	Artifact bool `json:"artifact,omitempty"`
}

// serviceFamilies riassume i controlli di un servizio per famiglia, nell'ordine delle colonne.
func serviceFamilies(s *ObservedService) []ObservedFamily {
	by := map[string]*ObservedFamily{}
	out := make([]ObservedFamily, len(observedFamilies))
	for i, k := range observedFamilies {
		out[i].Key = k
		by[k] = &out[i]
	}
	rank := map[string]int{"": 0, "skipped": 1, "passed": 2, "failed": 3}
	for _, c := range s.Checks {
		f := by[c.Family]
		if f == nil || c.Outcome == "not_run" {
			continue
		}
		f.Checks++
		if rank[c.Outcome] > rank[f.Outcome] {
			f.Outcome = c.Outcome
		}
	}
	// Quello che è arrivato a Regia vale più del nome di un job.
	artifact := func(key string, a *ObservedArtifact) {
		if f := by[key]; a != nil && rank[f.Outcome] < rank["passed"] {
			f.Outcome, f.Artifact = "passed", true
		}
	}
	artifact(FamilyVuln, s.Vuln)
	artifact(FamilySBOM, s.SBOM)
	artifact(FamilyDeploy, s.Release)
	return out
}
