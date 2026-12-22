//go:build devtools

package itest

import (
	"strings"
	"testing"
)

// Prove di regressione del portale: chi apre richieste dal portale ha il permesso più basso
// (portal.submit), quindi qui contano i dinieghi. Il banco prepara due organizzazioni sullo stesso
// server; per ogni rotta che scrive si prova che chi ha il permesso riesce, che chi non lo ha (o non è
// il proprietario del dato) riceve un diniego senza cambiare nulla, e che una persona dell'altra
// organizzazione, con lo stesso ruolo di chi riesce, non tocca niente della prima.

// portalRegressionRoutes elenca le rotte che scrivono e portano «portal» nel percorso, come sono registrate.
func portalRegressionRoutes(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, rt := range apiRoutes(t) {
		if rt.method != "GET" && strings.Contains(rt.path, "portal") {
			out = append(out, rt.method+" "+rt.path)
		}
	}
	return out
}

// portalRegressionExceptions: rotte con «portal» nel percorso provate altrove o che non si possono provare qui.
var portalRegressionExceptions = map[string]string{
	"POST /api/v1/supplier-portal/ops/requests": "vive nel gestore DevSecOps (api/devsecops): la prova spetta a chi ha quell'area",
}

func TestRegressionPortalCoversWritingRoutes(t *testing.T) {
	covered := map[string]bool{portalRegressionSupplierRoute: true}
	for _, set := range [][]portalRegressionCase{portalRegressionDraftCases(), portalRegressionRequestCases(), portalRegressionCatalogCases()} {
		for _, c := range set {
			covered[c.route] = true
		}
	}
	routes := portalRegressionRoutes(t)
	if len(routes) < 20 {
		t.Fatalf("trovate solo %d rotte che scrivono: la scansione non funziona più", len(routes))
	}
	var missing []string
	for _, r := range routes {
		if !covered[r] && portalRegressionExceptions[r] == "" {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		t.Fatalf("rotte che scrivono senza prova di regressione né eccezione motivata:\n  %s", strings.Join(missing, "\n  "))
	}
	for r := range portalRegressionExceptions {
		found := false
		for _, x := range routes {
			found = found || x == r
		}
		if !found {
			t.Errorf("l'eccezione %q non corrisponde più a nessuna rotta", r)
		}
	}
}
