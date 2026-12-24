package gate

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"regia/internal/modules/devsecops/metrics"
	"regia/internal/modules/devsecops/pipeline"
	"regia/internal/modules/requirements"
	"regia/internal/platform/i18n"
)

// Ogni frase che il gate e la lista della pipeline compongono deve avere l'inglese: le frasi si leggono
// dal codice, così una nuova senza traduzione si vede qui.
func TestFrasiInglesi(t *testing.T) {
	verb := regexp.MustCompile(`%(\d*)[a-z]`)
	skip := map[string]bool{ // pezzi di frase, provati sotto interi
		"%s: il gate è in modalità avviso e non blocca.": true, ": nessun requisito da verificare.": true, "%s: nessuna CVE %s oltre la soglia.": true,
	}
	n := 0
	for _, file := range []string{"gate_eval.go", "gate_rules.go", "gate_rule_change.go", "gate_rule_window.go", "gate_decide.go", "gate_quality.go", "gate_code_findings.go", "../release/gate_tests.go", "../pipeline/pipeline_view.go"} {
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || (file == "../pipeline/pipeline_view.go" && fn.Name.Name != "checklist") {
				continue
			}
			ast.Inspect(fn, func(x ast.Node) bool {
				lit, ok := x.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING || strings.HasPrefix(lit.Value, "`") {
					return true
				}
				s, _ := strconv.Unquote(lit.Value)
				// Solo le frasi intere: con la maiuscola in testa o un segnaposto, e il punto in fondo.
				if !strings.HasSuffix(s, ".") || !strings.Contains(s, " ") || skip[s] || strings.HasPrefix(s, " ") || strings.HasPrefix(s, "select") {
					return true
				}
				n++
				it := strings.ReplaceAll(verb.ReplaceAllStringFunc(s, func(v string) string {
					if v == "%d" {
						return "7"
					}
					return "X-1"
				}), "%%", "%")
				if en := i18n.Phrase(i18n.En, it); en == it {
					t.Errorf("%s: manca l'inglese di %q", file, s)
				}
				return true
			})
		}
	}
	if n < 30 {
		t.Fatalf("frasi trovate nel codice: %d, troppo poche: la prova non guarda più nel posto giusto", n)
	}
	for _, k := range []string{RuleRequirements, RuleVulnerabilities, RuleChangeApproved, RuleWindow, RuleChecks, RuleTests, RuleCodeQuality, RuleCondition} {
		if l := RuleLabel(k); i18n.Phrase(i18n.En, l) == l {
			t.Errorf("manca l'inglese della regola %q", l)
		}
	}
	for _, m := range metrics.Metrics {
		for _, x := range []string{m.Name, m.Hint} {
			if i18n.Phrase(i18n.En, x) == x {
				t.Errorf("manca l'inglese di %q", x)
			}
		}
	}
	missing := func(n int, label string) requirements.GateImpact {
		im := requirements.GateImpact{Request: "DEM-3", RequestTtl: "Portale: seconda fase", Impact: "IMP-3", ImpactTtl: "Area"}
		for range n {
			im.Summary.Missing = append(im.Summary.Missing, requirements.MissingItem{Key: "REQ-1", Title: "Log", StatusLabel: label})
		}
		return im
	}
	three := missing(2, "Da accettare")
	three.Summary.Missing = append(three.Summary.Missing, missing(1, "Da verificare").Summary.Missing...)
	for it, en := range map[string]string{
		missingRequirements(three):                       "Portale: seconda fase: 3 requirements are missing (2 to accept, 1 to verify).",
		missingRequirements(missing(1, "Da realizzare")): "Portale: seconda fase: one requirement is missing, to build.",
		missingRequirements(missing(4, "Da accettare")):  "Portale: seconda fase: 4 requirements are missing, to accept.",
		summarize(&GateOutcome{Result: "fail", Reasons: []GateReason{{Status: "fail"}, {Status: "fail"}}}, "block"):                                                                                                                  "The release is blocked: 2 rules not met.",
		summarize(&GateOutcome{Result: "warn", RawResult: "fail", Reasons: []GateReason{{Status: "fail"}}}, "warn"):                                                                                                                  "1 rule not met: the gate is in warning mode and does not block.",
		summarize(&GateOutcome{Overridden: true, Reasons: []GateReason{{Status: "fail"}}}, "block"):                                                                                                                                  "Passed with an approved override (1 rule not met).",
		"api 1.4.0: " + cveDescr(1, "high", true) + ".":                                                                                                                                                                              "api 1.4.0: 1 critical or high CVE with a fix available.",
		"api 1.4.0: " + cveDescr(2, "medium", true) + ".":                                                                                                                                                                            "api 1.4.0: 2 critical, high or medium CVEs with a fix available.",
		"api 1.4.0: " + cveDescr(3, "critical", false) + " (se ne tollerano 2).":                                                                                                                                                     "api 1.4.0: 3 critical CVEs (2 tolerated).",
		"api 1.4.0: la correzione FX-3 (rossa, respinta), FX-4 (gialla, aspetta la firma).":                                                                                                                                          "api 1.4.0: the fix FX-3 (red, rejected), FX-4 (yellow, waiting for sign-off).",
		"Dentro la finestra di rilascio (" + windowText(WindowParams{Days: []int{1, 2, 3, 4, 5}, From: "07:00", To: "20:00", Timezone: "Europe/Rome"}) + ").":                                                                        "Inside the release window (Mon–Fri 07:00–20:00, Europe/Rome).",
		"Fuori dalla finestra di rilascio (lun, gio 07:00–20:00, Europe/Rome): oggi è sab.":                                                                                                                                          "Outside the release window (Mon, Thu 07:00–20:00, Europe/Rome): today is Sat.",
		"Il change CHG-1 non è noto a Regia e non è collegato a nessuna richiesta. " + (*snChange)(nil).why("CHG-1"):                                                                                                                 "Change CHG-1 is not known to Regia and is not linked to any request. Change CHG-1 is not among those read from ServiceNow: check the number or the connector sync.",
		"Il change CHG-7 è autorizzato (modello standard: MCS-2, il 12/12/2026).":                                                                                                                                                    "Change CHG-7 is authorized (standard model: MCS-2, on 12/12/2026).",
		"Il change CHG-8 è autorizzato (CAB ristretto, il 12/12/2026).":                                                                                                                                                              "Change CHG-8 is authorized (emergency CAB, on 12/12/2026).",
		"Il change CHG-9 non è ancora autorizzato. In alternativa serve una richiesta collegata in fase «Approvata».":                                                                                                                "Change CHG-9 is not authorized yet. Alternatively it needs a linked request in stage «Approvata».",
		"Portale · DEM-3, impatto «Area riservata» · DEM-8: requisiti non verificati né in deroga: REQ-1 «Log» (da verificare), REQ-2 «MFA» (da realizzare) e altri 2":                                                               "Portale · DEM-3, impact “Area riservata” · DEM-8: requirements neither verified nor under exception: REQ-1 «Log» (to verify), REQ-2 «MFA» (to build) and 2 more",
		"Change CHG-1: 10 test in 2 test set, eseguiti 8 (80%), superati 7, falliti 1, bloccati 0, non eseguiti 2, difetti aperti critici o alti 3. Non va: 1 falliti (tollerati 0); 3 difetti aperti critici o alti (tollerati 0).": "Change CHG-1: 10 tests in 2 test sets, run 8 (80%), passed 7, failed 1, blocked 0, not run 2, open critical or high defects 3. Not good: 1 failed (0 tolerated); 3 open critical or high defects (0 tolerated).",
		"Mancano o sono troppo deboli: Segreti nel codice (bloccante), Test automatici (avviso).":                                                                                                                                    "Missing or too weak: Secrets in code (blocking), Automated tests (warning).",
		"L'applicazione non ha impatti in DEM-3: nessun requisito da verificare.":                                                                                                                                                    "The application has no impacts in DEM-3: no requirement to check.",
		"api 1.4.0: nessuna CVE critica o alta con correzione disponibile oltre la soglia.":                                                                                                                                          "api 1.4.0: no critical or high CVE with a fix available over the threshold.",
		"Una frase scritta dall'organizzazione.":                                                                                                                                                                                     "Una frase scritta dall'organizzazione.",
	} {
		if got := i18n.Phrase(i18n.En, it); got != en {
			t.Errorf("%q\n  esce   %q\n  attesa %q", it, got, en)
		}
		if got := i18n.Phrase(i18n.It, it); got != it {
			t.Errorf("in italiano cambia: %q", got)
		}
	}
}

// L'elenco delle modifiche alle regole si legge per intero in inglese.
func TestRuleChangesInEnglish(t *testing.T) {
	from := &pipeline.PolicyDef{Controls: []pipeline.Control{{Key: "a", Name: "Licenze"}, {Key: "b", Name: "Firma"}}, ExposureField: "x",
		Classes:  []pipeline.Class{{Key: "k", Name: "Critiche", Criticality: []string{"Alta"}, Modes: map[string]string{"a": "off"}}, {Key: "v", Name: "Vecchia"}},
		Fallback: pipeline.Class{Key: "z", Name: "Altre"}}
	to := &pipeline.PolicyDef{Controls: []pipeline.Control{{Key: "a", Name: "Licenze"}, {Key: "c", Name: "Segreti"}}, ExposureField: "y",
		Classes:  []pipeline.Class{{Key: "k", Name: "Critiche", Criticality: []string{"Alta", "Media"}, CriticalFunction: "yes", Modes: map[string]string{"a": "block", "c": "warn"}}},
		Fallback: pipeline.Class{Key: "z", Name: "Altre"}}
	var got []string
	for _, c := range pipeline.ChangesIn(i18n.En, pipeline.DiffPolicy(from, to)) {
		got = append(got, c.Text)
	}
	want := []string{"New check: Segreti", "Check removed: Firma",
		`Class "Critiche": from criticality Alta to criticality Alta or Media, DORA critical function`,
		`Class "Critiche", Licenze: from off to blocking`, `Class "Critiche", Segreti: warning`, `Class removed: "Vecchia"`, `Exposure field: "x" → "y"`}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("modifiche in inglese:\n%s", strings.Join(got, "\n"))
	}
}

// Le decisioni già registrate tenevano nome, codici ed elenco in una riga: si leggono come le nuove, con i codici nel dettaglio.
func TestShortenRecordedReasons(t *testing.T) {
	rs := []GateReason{
		{Kind: RuleRequirements, Message: "Portale clienti B2B · seconda fase · DEM-3, impatto «Frontend · Portale» · IMP-3: requisiti non verificati né in deroga: REQ-42 «Fornitori» (da accettare), R…"},
		{Kind: RuleRequirements, Message: "Il modulo dei requisiti non è attivo."},
		{Kind: RuleVulnerabilities, Message: "api 1.0: 1 CVE critica."},
	}
	localizeReasons(i18n.Default, rs)
	if rs[0].Message != "Portale clienti B2B · seconda fase: ci sono requisiti da completare." || !strings.HasPrefix(rs[0].Detail, "DEM-3, impatto «Frontend") {
		t.Errorf("motivo registrato: %q / %q", rs[0].Message, rs[0].Detail)
	}
	if rs[1].Detail != "" || rs[2].Detail != "" || rs[2].Message != "api 1.0: 1 CVE critica." {
		t.Errorf("gli altri motivi non si toccano: %+v", rs[1:])
	}
}
