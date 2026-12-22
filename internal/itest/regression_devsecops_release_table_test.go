//go:build devtools

package itest

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// dsoReleaseRegressionCases è la tabella: tutte le rotte che scrivono di rilasci, cancelli e calendario dei change.
func dsoReleaseRegressionCases() []dsoReleaseRegressionCase {
	var all []dsoReleaseRegressionCase
	all = append(all, dsoReleaseRegressionPlanCases()...)
	all = append(all, dsoReleaseRegressionGateCases()...)
	all = append(all, dsoReleaseRegressionCalendarCases()...)
	return all
}

// dsoReleaseRegressionExceptions sono le rotte che scrivono senza passare da queste tre prove, con il motivo.
var dsoReleaseRegressionExceptions = map[string]string{
	"POST /api/v1/ai/release-notes": "non scrive nulla (legge il rilascio e chiede il testo al fornitore AI, che nei test non c'è): diniego e isolamento sono in TestRegressionDevSecOpsReleaseAINotesReadsOnly",
}

func dsoReleaseRegressionEach(t *testing.T, mode string) {
	e := dsoReleaseRegressionNew(t)
	for _, c := range dsoReleaseRegressionCases() {
		t.Run(c.route+"/"+mode, func(t *testing.T) {
			e.retarget(t)
			call := c.prepare(e)
			switch mode {
			case "allowed":
				r := call.run(e, call.allowed)
				r.expect(t, call.wantOK)
				if call.effect == nil {
					t.Fatal("manca la rilettura dell'effetto")
				}
				call.effect(t, r)
			case "denied":
				before := call.snapshot(e)
				r := call.run(e, call.denied)
				r.expect(t, call.wantDenied)
				dsoReleaseRegressionUnchanged(t, e, call, before, r)
			case "isolated":
				before := call.snapshot(e)
				var other string
				if call.foreignOwnOrg {
					other = e.tableDump(e.b, call.tables...)
				}
				r := call.run(e, call.foreign)
				r.expect(t, call.wantForeign)
				dsoReleaseRegressionUnchanged(t, e, call, before, r)
				if call.foreignOwnOrg && e.tableDump(e.b, call.tables...) == other {
					t.Fatalf("la chiamata dell'altra organizzazione non ha scritto nemmeno a casa sua: la prova non dimostra niente")
				}
			}
		})
	}
}

func dsoReleaseRegressionUnchanged(t *testing.T, e *dsoReleaseRegressionEnv, call dsoReleaseRegressionCall, before string, r rawResp) {
	t.Helper()
	if after := call.snapshot(e); after != before {
		t.Fatalf("la chiamata respinta ha cambiato dei dati:\nprima:\n%s\ndopo:\n%s", before, after)
	}
	for _, s := range call.noLeak {
		if strings.Contains(r.body, s) {
			t.Fatalf("la risposta a chi non deve vedere contiene %q: %s", s, r.body)
		}
	}
}

// Chi ha il permesso riesce e l'effetto si rilegge.
func TestRegressionDevSecOpsReleaseWritesAllowed(t *testing.T) {
	dsoReleaseRegressionEach(t, "allowed")
}

// Chi è della stessa organizzazione ma non ha il permesso non cambia niente.
func TestRegressionDevSecOpsReleaseWritesDenied(t *testing.T) { dsoReleaseRegressionEach(t, "denied") }

// Chi ha lo stesso ruolo in un'altra organizzazione non tocca i dati della prima.
func TestRegressionDevSecOpsReleaseWritesIsolated(t *testing.T) {
	dsoReleaseRegressionEach(t, "isolated")
}

var dsoReleaseRegressionRoute = regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /[^"]+)"`)

// Una rotta che scrive e non compare nella tabella né tra le eccezioni fa fallire la suite: così una rotta nuova
// non resta senza le tre prove.
func TestRegressionDevSecOpsReleaseCoversWritingRoutes(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range dsoReleaseRegressionCases() {
		covered[c.route] = true
	}
	for r := range dsoReleaseRegressionExceptions {
		if covered[r] {
			t.Errorf("%s è nella tabella e anche tra le eccezioni", r)
		}
	}
	found := map[string]bool{}
	for _, f := range []string{"releases.go", "devsecops_gate.go", "change_calendar.go"} {
		raw, err := os.ReadFile("../api/devsecops/" + f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range dsoReleaseRegressionRoute.FindAllStringSubmatch(string(raw), -1) {
			found[m[1]] = true
		}
	}
	var missing []string
	for r := range found {
		if !covered[r] && dsoReleaseRegressionExceptions[r] == "" {
			missing = append(missing, r)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("rotte che scrivono senza le tre prove né un'eccezione motivata:\n%s", strings.Join(missing, "\n"))
	}
	for r := range covered {
		if !found[r] {
			t.Errorf("la tabella ha %s ma nessun gestore la registra più", r)
		}
	}
}
