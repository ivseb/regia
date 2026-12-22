//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Prove di regressione delle rotte che scrivono sul piano del progetto: creazione e impostazioni,
// voci, fasi, avanzamento, baseline e scadenza. Pianifica chi ha un ruolo che pianifica sul progetto
// (qui il project manager «pm»); chi legge soltanto o scrive altrove no.

func projectsRegressionPlanCases() []demandRegressionCase {
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	return []demandRegressionCase{
		{
			route: "POST /api/v1/projects", ok: "dm", deny: "viewer", denyAt: forbidden, isoAt: http.StatusCreated,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				return demandRegressionTarget{
					path: "/api/v1/projects", okAt: http.StatusCreated,
					body:  map[string]any{"title": demandRegressionName("Nuovo progetto"), "template": "contract", "no_phases": true},
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), "/api/v1/projects") },
				}
			},
		},
		{
			route: "PUT /api/v1/projects/settings", ok: "admin", deny: "pf", denyAt: forbidden, isoAt: http.StatusOK,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				return demandRegressionTarget{
					path: "/api/v1/projects/settings", body: map[string]any{"tolerance_days": 9},
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("admin"), "/api/v1/projects/settings")
					},
				}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/items", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				return demandRegressionTarget{path: "/api/v1/projects/" + pk + "/items", okAt: http.StatusCreated,
					body:  map[string]any{"kind": "work_package", "title": "Voce nuova", "delivery_mode": "waterfall"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "PATCH /api/v1/plan-items/{id}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item, body: map[string]any{"title": "Titolo cambiato dalla prova"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "DELETE /api/v1/plan-items/{id}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item, okAt: http.StatusNoContent, probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "PUT /api/v1/plan-items/{id}/schedule", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item + "/schedule", body: map[string]any{"start": "2027-04-01", "end": "2027-04-30"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "PUT /api/v1/plan-items/{id}/dependencies", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				first, _ := projectsRegressionItem(e.a, pk, nil)
				_, second := projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + second + "/dependencies",
					body:  map[string]any{"depends_on": []map[string]any{{"ref": first, "kind": "fs"}}},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "PUT /api/v1/plan-items/{id}/part", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item + "/part", body: map[string]any{"estimate_cost_cents": 250000},
					probe: projectsRegressionProbe(e.a, pk, "/api/v1/plan-items/"+item+"/part")}
			},
		},
		{
			route: "POST /api/v1/plan-items/{id}/progress", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item + "/progress", body: map[string]any{"percent": 40, "note": "avanzamento della prova"},
					probe: projectsRegressionProbe(e.a, pk, "/api/v1/plan-items/"+item+"/progress")}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/phases", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				return demandRegressionTarget{path: "/api/v1/projects/" + pk + "/phases", okAt: http.StatusCreated, body: map[string]any{"name": "Analisi"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "PATCH /api/v1/plan-phases/{id}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				ph := e.a.u("admin").do("POST", "/api/v1/projects/"+pk+"/phases", map[string]any{"name": "Analisi"}, http.StatusCreated)
				return demandRegressionTarget{path: "/api/v1/plan-phases/" + ph["id"].(string), body: map[string]any{"name": "Analisi dettagliata"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "DELETE /api/v1/plan-phases/{id}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				ph := e.a.u("admin").do("POST", "/api/v1/projects/"+pk+"/phases", map[string]any{"name": "Da togliere"}, http.StatusCreated)
				return demandRegressionTarget{path: "/api/v1/plan-phases/" + ph["id"].(string), okAt: http.StatusNoContent, probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/baselines", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				projectsRegressionItem(e.a, pk, nil)
				return demandRegressionTarget{path: "/api/v1/projects/" + pk + "/baselines", okAt: http.StatusCreated, body: map[string]any{"note": "Piano approvato"},
					probe: projectsRegressionProbe(e.a, pk, "/api/v1/projects/"+pk+"/baselines")}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/plan/auto", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				first, _ := projectsRegressionItem(e.a, pk, map[string]any{"start": "2027-02-01", "end": "2027-02-12"})
				_, second := projectsRegressionItem(e.a, pk, map[string]any{"start": "2027-02-01", "end": "2027-02-12"})
				e.a.u("admin").do("PUT", "/api/v1/plan-items/"+second+"/dependencies", map[string]any{"depends_on": []map[string]any{{"ref": first, "kind": "fs"}}}, http.StatusOK)
				return demandRegressionTarget{path: "/api/v1/projects/" + pk + "/plan/auto", body: map[string]any{"replan": true, "from": "2027-03-01"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
		{
			route: "PUT /api/v1/projects/{ref}/deadline", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				pk, _ := projectsRegressionProject(e.a)
				return demandRegressionTarget{path: "/api/v1/projects/" + pk + "/deadline", body: map[string]any{"deadline": "2027-06-30"},
					probe: projectsRegressionProbe(e.a, pk)}
			},
		},
	}
}

func TestRegressionProjectsPlanAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, projectsRegressionPlanCases())
}

func TestRegressionProjectsPlanDenied(t *testing.T) {
	demandRegressionRunDenied(t, projectsRegressionPlanCases())
}

func TestRegressionProjectsPlanIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, projectsRegressionPlanCases())
}
