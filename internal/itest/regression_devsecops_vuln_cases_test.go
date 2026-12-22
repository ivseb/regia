//go:build devtools

package itest

import (
	"sort"
	"testing"
)

// dsoVulnRegressionCase è una rotta che scrive con le sue tre prove: chi può riesce e l'effetto si rilegge,
// chi non può riceve il diniego e niente cambia, chi sta in un'altra organizzazione non tocca i dati della prima.
type dsoVulnRegressionCase struct {
	route    string
	allowed  func(e *dsoVulnRegressionEnv)
	denied   func(e *dsoVulnRegressionEnv)
	isolated func(e *dsoVulnRegressionEnv)
}

// dsoVulnRegressionPartial elenca le rotte a cui manca una delle tre prove, con il motivo.
var dsoVulnRegressionPartial = map[string]string{
	"POST /api/v1/devsecops/renovate/services/{id}/read": "la prova positiva richiede un connettore GitHub o Gitea collegato al repository, che qui non c'è: " +
		"chi può arriva fino alla risposta «nessun connettore» (409) senza cambiare niente",
	"POST /api/v1/devsecops/renovate/services/{id}/propose": "la prova positiva richiede un connettore GitHub o Gitea collegato al repository, che qui non c'è: " +
		"chi può arriva fino alla risposta «nessun connettore» (409) senza cambiare niente",
}

func dsoVulnRegressionCases() []dsoVulnRegressionCase {
	cases := dsoVulnRegressionLifecycleCases()
	cases = append(cases, dsoVulnRegressionExceptionCases()...)
	cases = append(cases, dsoVulnRegressionConfigCases()...)
	cases = append(cases, dsoVulnRegressionCampaignCases()...)
	cases = append(cases, dsoVulnRegressionFixCases()...)
	return cases
}

func dsoVulnRegressionRun(t *testing.T, which string, pick func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv)) {
	e := newDsoVulnRegressionEnv(t)
	cases := dsoVulnRegressionCases()
	sort.Slice(cases, func(i, j int) bool { return cases[i].route < cases[j].route })
	for _, c := range cases {
		f := pick(c)
		if f == nil {
			if _, ok := dsoVulnRegressionPartial[c.route]; !ok {
				t.Errorf("%s: manca la prova «%s» e la rotta non è tra le parziali motivate", c.route, which)
			}
			continue
		}
		t.Run(c.route, func(t *testing.T) { f(e.sub(t)) })
	}
}

func TestRegressionDevSecOpsVulnAllowed(t *testing.T) {
	dsoVulnRegressionRun(t, "allowed", func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv) { return c.allowed })
}

func TestRegressionDevSecOpsVulnDenied(t *testing.T) {
	dsoVulnRegressionRun(t, "denied", func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv) { return c.denied })
}

func TestRegressionDevSecOpsVulnIsolated(t *testing.T) {
	dsoVulnRegressionRun(t, "isolated", func(c dsoVulnRegressionCase) func(e *dsoVulnRegressionEnv) { return c.isolated })
}

// dsoVulnRegressionDeniedBy prova che ognuno degli utenti indicati riceve lo stato atteso e che i dati di A restano uguali.
func dsoVulnRegressionDeniedBy(e *dsoVulnRegressionEnv, want int, method, path string, body any, users ...string) {
	e.t.Helper()
	for _, name := range users {
		e.unchanged(e.a, func() {
			if got := dsoVulnRegressionStatus(e.u(name), method, path, body); got != want {
				e.t.Fatalf("%s %s come %s: stato %d, atteso %d", method, path, name, got, want)
			}
		})
	}
}

// dsoVulnRegressionIsolatedBy: l'utente di B usa gli identificativi di A, riceve lo stato atteso e A non cambia.
func dsoVulnRegressionIsolatedBy(e *dsoVulnRegressionEnv, want int, name, method, path string, body any) {
	e.t.Helper()
	e.unchanged(e.a, func() {
		if got := dsoVulnRegressionStatus(e.ub(name), method, path, body); got != want {
			e.t.Fatalf("%s %s come %s di un'altra organizzazione: stato %d, atteso %d", method, path, name, got, want)
		}
	})
}
