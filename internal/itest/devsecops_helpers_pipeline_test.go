//go:build devtools

// Tabelle e aiuti condivisi dalle prove di regressione delle pipeline DevSecOps.

package itest

import (
	"net/http"
	"strings"
	"testing"
)

type dsoPipelineIDs struct {
	svc, svc2, env, installation, release, finding, proof string
	change, vendorA, vendorB                              string
	// act è un'azione del catalogo delle operazioni non ancora approvata, op una richiesta in corso.
	act, op string
}

type dsoPipelineConfigCase struct {
	route string
	path  func(i dsoPipelineIDs) string
	body  func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) any
	// status è lo stato di una richiesta riuscita; foreign quello dell'altra organizzazione.
	status, foreign int
	// allowed sono i ruoli che riescono (il primo è quello delle prove); denied quelli che ricevono 403.
	allowed, denied []string
	// state legge ciò che la rotta scrive; mutates dice se una richiesta riuscita lo cambia.
	state   func(w *dsoPipelineRegressionWorld, x *dsoPipelineRegressionTenant, i dsoPipelineIDs) string
	mutates bool
}

func dsoPipelineStaticBody(b any) func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) any {
	return func(*dsoPipelineRegressionWorld, *dsoPipelineRegressionTenant, dsoPipelineIDs) any { return b }
}

func (c dsoPipelineConfigCase) method() string {
	m, _, _ := strings.Cut(c.route, " ")
	return m
}

// dsoPipelineRunAllowed prova ogni rotta con il primo dei ruoli che riescono e rilegge l'effetto.
func dsoPipelineRunAllowed(t *testing.T, w *dsoPipelineRegressionWorld, cases []dsoPipelineConfigCase, seed dsoPipelineSeed) {
	ids := seed(w.a)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			before := c.state(w, w.a, ids)
			w.a.role(c.allowed[0]).doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, c.status)
			after := c.state(w, w.a, ids)
			if c.mutates && after == before {
				t.Fatalf("la richiesta riuscita non ha cambiato nulla: %s", before)
			}
			if !c.mutates && after != before {
				t.Fatalf("la richiesta non doveva cambiare nulla: prima %s, dopo %s", before, after)
			}
		})
	}
}

// dsoPipelineRunDenied prova che chi non ha il permesso (e chi non si è autenticato) non cambia nulla.
func dsoPipelineRunDenied(t *testing.T, w *dsoPipelineRegressionWorld, cases []dsoPipelineConfigCase, seed dsoPipelineSeed) {
	ids := seed(w.a)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			before := c.state(w, w.a, ids)
			for _, name := range c.denied {
				w.a.role(name).doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, http.StatusForbidden)
			}
			w.anon().doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, http.StatusUnauthorized)
			if after := c.state(w, w.a, ids); after != before {
				t.Fatalf("una richiesta senza permesso ha cambiato il dato: prima %s, dopo %s", before, after)
			}
		})
	}
}

// dsoPipelineRunIsolated: chi ha lo stesso ruolo nell'altra organizzazione usa gli identificativi della
// prima e non deve cambiarne il dato.
func dsoPipelineRunIsolated(t *testing.T, w *dsoPipelineRegressionWorld, cases []dsoPipelineConfigCase, seed dsoPipelineSeed) {
	ids := seed(w.a)
	for _, c := range cases {
		t.Run(c.route, func(t *testing.T) {
			before := c.state(w, w.a, ids)
			w.b.role(c.allowed[0]).doRaw(c.method(), c.path(ids), c.body(w, w.a, ids)).expect(t, c.foreign)
			if after := c.state(w, w.a, ids); after != before {
				t.Fatalf("una persona dell'altra organizzazione ha cambiato il dato della prima: prima %s, dopo %s", before, after)
			}
		})
	}
}

const dsoPipelineFormat = "regia.devsecops/v1"

type dsoPipelineSeed func(x *dsoPipelineRegressionTenant) dsoPipelineIDs
