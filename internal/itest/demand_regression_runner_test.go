//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

// demandRegressionCase descrive una rotta che scrive: come si prepara un dato nuovo nella prima
// organizzazione, chi riesce, chi no e che cosa si legge per vedere se qualcosa è cambiato.
type demandRegressionCase struct {
	route  string // schema registrato sul mux, per esempio "POST /api/v1/demand/requests"
	ok     string // persona che riesce (chiave di demandRegressionRoles, oppure "admin")
	deny   string // persona della stessa organizzazione senza il permesso
	denyAt int    // 403, oppure 404 se la risorsa le è nascosta
	// isoAt: stato per la persona di un'altra organizzazione con lo stesso ruolo di chi riesce.
	isoAt int
	// isoWho: la persona dell'altra organizzazione, se non è quella con lo stesso ruolo di chi riesce
	// (per i progetti si usa l'amministratore: il ruolo sul progetto esiste solo nella prima organizzazione).
	isoWho string
	setup  func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget
}

type demandRegressionTarget struct {
	path    string
	body    any
	isoBody any // se diverso, il corpo usato dalla persona dell'altra organizzazione
	okAt    int // stato atteso per chi riesce (default 200)
	// probe legge ciò che deve cambiare (o restare com'è) come chi può leggere.
	probe func(t *testing.T) string
	// noEffect: la rotta riuscita non deve cambiare ciò che probe legge (anteprime e prove di misura).
	noEffect bool
	// check controlla la risposta di chi riesce.
	check func(t *testing.T, r rawResp)
}

func (c demandRegressionCase) method() string { return strings.SplitN(c.route, " ", 2)[0] }

// demandRegressionRoutesOf elenca le rotte di una tabella di casi.
func demandRegressionRoutesOf(groups ...[]demandRegressionCase) map[string]bool {
	out := map[string]bool{}
	for _, g := range groups {
		for _, c := range g {
			out[c.route] = true
		}
	}
	return out
}

func demandRegressionRunAllowed(t *testing.T, cases []demandRegressionCase) {
	e := newDemandRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			e.bind(t)
			tg := c.setup(t, e)
			want := tg.okAt
			if want == 0 {
				want = http.StatusOK
			}
			before := tg.probe(t)
			r := e.a.u(c.ok).doRaw(c.method(), tg.path, tg.body)
			r.expect(t, want)
			if tg.check != nil {
				tg.check(t, r)
			}
			after := tg.probe(t)
			switch {
			case tg.noEffect && before != after:
				t.Errorf("la rotta non doveva scrivere, ma i dati sono cambiati")
			case !tg.noEffect && before == after:
				t.Errorf("la rotta è riuscita ma i dati letti sono identici: nessun effetto visibile")
			}
		})
	}
	// Dopo aver scritto da ogni rotta, l'organizzazione si elimina senza lasciare righe e senza toccare l'altra.
	t.Run("delete organization", func(t *testing.T) {
		expectTenantPurged(t, e.a.tenantID, e.b.tenantID)
	})
}

func demandRegressionRunDenied(t *testing.T, cases []demandRegressionCase) {
	e := newDemandRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			e.bind(t)
			tg := c.setup(t, e)
			before := tg.probe(t)
			r := e.a.u(c.deny).doRaw(c.method(), tg.path, tg.body)
			r.expect(t, c.denyAt)
			if after := tg.probe(t); after != before {
				t.Errorf("il diniego (%d) ha lasciato un effetto: i dati letti sono cambiati", r.status)
			}
		})
	}
}

func demandRegressionRunIsolated(t *testing.T, cases []demandRegressionCase) {
	e := newDemandRegressionEnv(t)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			e.bind(t)
			tg := c.setup(t, e)
			body := tg.body
			if tg.isoBody != nil {
				body = tg.isoBody
			}
			before := tg.probe(t)
			who := c.isoWho
			if who == "" {
				who = c.ok
			}
			r := e.b.u(who).doRaw(c.method(), tg.path, body)
			r.expect(t, c.isoAt)
			if after := tg.probe(t); after != before {
				t.Errorf("la richiesta dell'altra organizzazione (%d) ha cambiato i dati della prima", r.status)
			}
		})
	}
}
