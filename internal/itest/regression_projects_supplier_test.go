//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
)

// Prove di regressione delle rotte del fornitore di un work package: contratto, SAL, deliverable e invito
// del contatto. Dichiara e consegna il contatto del fornitore; decide, annulla e modifica chi pianifica il progetto.

// projectsRegressionClaim porta un SAL dichiarato dal fornitore (da accettare) e restituisce il work package e l'identificativo del SAL.
func projectsRegressionClaim(e *demandRegressionEnv, accepted bool) (project, wp, claim string) {
	project, _ = projectsRegressionProject(e.a)
	_, wp = projectsRegressionSupplierItem(e.a, project)
	who, body := "vendor", map[string]any{"percent": 40, "amount_cents": 2000000}
	if accepted {
		who, body = "pm", map[string]any{"percent": 25, "amount_cents": 1000000, "accept": true}
	}
	sv := e.a.u(who).do("POST", "/api/v1/plan-items/"+wp+"/claims", body, http.StatusCreated)
	claims := sv["claims"].([]any)
	return project, wp, claims[len(claims)-1].(map[string]any)["id"].(string)
}

// projectsRegressionDeliverable crea un deliverable da consegnare; con delivered lo fa consegnare, con accepted anche accettare.
func projectsRegressionDeliverable(e *demandRegressionEnv, delivered, accepted bool) (project, wp, deliverable string) {
	project, _ = projectsRegressionProject(e.a)
	_, wp = projectsRegressionSupplierItem(e.a, project)
	sv := e.a.u("pm").do("POST", "/api/v1/plan-items/"+wp+"/deliverables", map[string]any{"title": demandRegressionName("Manuale"), "due": "2027-03-15"}, http.StatusCreated)
	deliverable = sv["deliverables"].([]any)[0].(map[string]any)["id"].(string)
	if delivered {
		e.a.u("vendor").do("POST", "/api/v1/deliverables/"+deliverable+"/deliver", map[string]any{"note": "versione 1"}, http.StatusOK)
	}
	if accepted {
		e.a.u("pm").do("POST", "/api/v1/deliverables/"+deliverable+"/decision", map[string]any{"outcome": "accepted"}, http.StatusOK)
	}
	return project, wp, deliverable
}

func projectsRegressionSupplierCases() []demandRegressionCase {
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	return []demandRegressionCase{
		{
			route: "PUT /api/v1/plan-items/{id}/supplier", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, wp := projectsRegressionSupplierItem(e.a, project)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + wp + "/supplier", body: map[string]any{"contract_ref": "Ordine 2027/14"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/plan-items/{id}/claims", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, wp := projectsRegressionSupplierItem(e.a, project)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + wp + "/claims", okAt: http.StatusCreated,
					body:  map[string]any{"percent": 25, "amount_cents": 1000000, "accept": true},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/progress-claims/{id}/decision", ok: "pm", deny: "vendor", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, wp, claim := projectsRegressionClaim(e, false)
				return demandRegressionTarget{path: "/api/v1/progress-claims/" + claim + "/decision", body: map[string]any{"outcome": "accepted", "note": "ok"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/progress-claims/{id}/revoke", ok: "pm", deny: "vendor", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, wp, claim := projectsRegressionClaim(e, true)
				return demandRegressionTarget{path: "/api/v1/progress-claims/" + claim + "/revoke", body: map[string]any{"note": "importo sbagliato"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/plan-items/{id}/deliverables", ok: "pm", deny: "vendor", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, wp := projectsRegressionSupplierItem(e.a, project)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + wp + "/deliverables", okAt: http.StatusCreated, body: map[string]any{"title": "Manuale d'uso"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "PATCH /api/v1/deliverables/{id}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, wp, del := projectsRegressionDeliverable(e, false, false)
				return demandRegressionTarget{path: "/api/v1/deliverables/" + del, body: map[string]any{"title": "Manuale riveduto", "due": "2027-04-15"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/deliverables/{id}/deliver", ok: "vendor", deny: "dm", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, wp, del := projectsRegressionDeliverable(e, false, false)
				return demandRegressionTarget{path: "/api/v1/deliverables/" + del + "/deliver", body: map[string]any{"note": "in allegato"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/deliverables/{id}/decision", ok: "pm", deny: "vendor", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, wp, del := projectsRegressionDeliverable(e, true, false)
				return demandRegressionTarget{path: "/api/v1/deliverables/" + del + "/decision", body: map[string]any{"outcome": "accepted"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/deliverables/{id}/revoke", ok: "pm", deny: "vendor", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, wp, del := projectsRegressionDeliverable(e, true, true)
				return demandRegressionTarget{path: "/api/v1/deliverables/" + del + "/revoke", body: map[string]any{"note": "manca il capitolo 3"},
					probe: projectsRegressionSupplierProbe(e.a, project, wp)}
			},
		},
		{
			route: "POST /api/v1/plan-items/{id}/supplier/contact-invite", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, wp := projectsRegressionSupplierItem(e.a, project)
				email := fmt.Sprintf("esterna%d@%s.test", demandRegressionCounter, e.a.slug)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + wp + "/supplier/contact-invite", body: map[string]any{"email": email, "display_name": "Giulia Esterna"},
					probe: func(t *testing.T) string {
						return projectsRegressionSupplierProbe(e.a, project, wp)(t) +
							fmt.Sprint(demandRegressionCount(t, `select count(*) from members where tenant_id = $1`, e.a.tenantID))
					}}
			},
		},
	}
}

func TestRegressionProjectsSupplierAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, projectsRegressionSupplierCases())
}

func TestRegressionProjectsSupplierDenied(t *testing.T) {
	demandRegressionRunDenied(t, projectsRegressionSupplierCases())
}

func TestRegressionProjectsSupplierIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, projectsRegressionSupplierCases())
}
