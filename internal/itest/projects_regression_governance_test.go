//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Prove di regressione delle rotte che scrivono sul governo del progetto: change request, tolleranze,
// cancelli di fase, dipendenze tra progetti, programmi e tranche di budget.

// projectsRegressionGatedPhase apre un progetto con una fase che ha il cancello acceso e uno sponsor, così il cancello si può chiedere.
func projectsRegressionGatedPhase(e *demandRegressionEnv) (project, phase string) {
	project, _ = projectsRegressionProject(e.a)
	admin := e.a.u("admin")
	phase = admin.do("POST", "/api/v1/projects/"+project+"/phases", map[string]any{"name": "Analisi"}, http.StatusCreated)["id"].(string)
	admin.do("PATCH", "/api/v1/plan-phases/"+phase, map[string]any{"gate_enabled": true}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+project+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": e.a.u("dm").member, "replace": true}, http.StatusOK)
	return project, phase
}

// projectsRegressionBaselined apre un progetto con una voce e la baseline fissata: senza, non si chiedono variazioni.
func projectsRegressionBaselined(e *demandRegressionEnv) string {
	project, _ := projectsRegressionProject(e.a)
	projectsRegressionItem(e.a, project, nil)
	e.a.u("admin").do("POST", "/api/v1/projects/"+project+"/baselines", map[string]any{"note": "Piano approvato"}, http.StatusCreated)
	return project
}

// projectsRegressionChangeRequest apre una change request in bozza sul progetto.
func projectsRegressionChangeRequest(e *demandRegressionEnv) (project, cr string) {
	project = projectsRegressionBaselined(e)
	cr = e.a.u("pm").do("POST", "/api/v1/projects/"+project+"/change-requests", map[string]any{"title": demandRegressionName("Nuovo canale"), "reason": "Aggiunta dell'app"},
		http.StatusCreated)["id"].(string)
	return project, cr
}

func projectsRegressionGovernanceCases() []demandRegressionCase {
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	return []demandRegressionCase{
		{
			route: "POST /api/v1/projects/{ref}/change-requests", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project := projectsRegressionBaselined(e)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/change-requests", okAt: http.StatusCreated,
					body:  map[string]any{"title": "Nuovo canale", "reason": "Aggiunta dell'app"},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/projects/"+project+"/change-requests")}
			},
		},
		{
			route: "POST /api/v1/change-requests/{id}/submit", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, cr := projectsRegressionChangeRequest(e)
				// Con uno sponsor sul progetto la change request manuale parte da sola: lo si indica dopo averla aperta.
				e.a.u("admin").do("PUT", "/api/v1/elements/"+project+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": e.a.u("viewer").member, "replace": true}, http.StatusOK)
				return demandRegressionTarget{path: "/api/v1/change-requests/" + cr + "/submit", body: map[string]any{"reason": "Il fornitore consegna più tardi"},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/change-requests/"+cr)}
			},
		},
		{
			route: "POST /api/v1/change-requests/{id}/withdraw", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, cr := projectsRegressionChangeRequest(e)
				return demandRegressionTarget{path: "/api/v1/change-requests/" + cr + "/withdraw",
					probe: projectsRegressionProbe(e.a, project, "/api/v1/change-requests/"+cr)}
			},
		},
		{
			route: "PUT /api/v1/projects/{ref}/tolerance", ok: "pf", deny: "pm", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/tolerance", body: map[string]any{"days": 3},
					probe: projectsRegressionProbe(e.a, project)}
			},
		},
		{
			route: "POST /api/v1/plan-phases/{id}/gate", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, phase := projectsRegressionGatedPhase(e)
				return demandRegressionTarget{path: "/api/v1/plan-phases/" + phase + "/gate", probe: projectsRegressionProbe(e.a, project)}
			},
		},
		{
			route: "POST /api/v1/plan-phases/{id}/waiver", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, phase := projectsRegressionGatedPhase(e)
				return demandRegressionTarget{path: "/api/v1/plan-phases/" + phase + "/waiver", body: map[string]any{"reason": "Documento in arrivo, impatto nullo sul piano"},
					probe: projectsRegressionProbe(e.a, project)}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/dependencies", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				other, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, project, nil)
				ms := e.a.u("admin").do("POST", "/api/v1/projects/"+other+"/items", map[string]any{"kind": "milestone", "title": "Collaudo", "date": "2027-03-15"}, http.StatusCreated)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/dependencies", okAt: http.StatusCreated,
					body:  map[string]any{"milestone_id": ms["id"], "item_id": item, "need_by": "2027-03-31", "note": "serve il collaudo"},
					probe: projectsRegressionProbe(e.a, project)}
			},
		},
		{
			route: "DELETE /api/v1/projects/{ref}/dependencies/{id}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				other, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, project, nil)
				ms := e.a.u("admin").do("POST", "/api/v1/projects/"+other+"/items", map[string]any{"kind": "milestone", "title": "Collaudo", "date": "2027-03-15"}, http.StatusCreated)
				plan := e.a.u("admin").do("POST", "/api/v1/projects/"+project+"/dependencies",
					map[string]any{"milestone_id": ms["id"], "item_id": item, "need_by": "2027-03-31"}, http.StatusCreated)
				dep := plan["external"].([]any)[0].(map[string]any)["id"].(string)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/dependencies/" + dep, probe: projectsRegressionProbe(e.a, project)}
			},
		},
		{
			route: "POST /api/v1/programs", ok: "dm", deny: "viewer", denyAt: forbidden, isoAt: http.StatusCreated,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				return demandRegressionTarget{path: "/api/v1/programs", okAt: http.StatusCreated, body: map[string]any{"title": demandRegressionName("Sicurezza dei canali")},
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), "/api/v1/programs") }}
			},
		},
		{
			route: "PUT /api/v1/projects/{ref}/program", ok: "pm", deny: "viewer", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				// Chi può scrivere sul programma (anche un editor senza ruolo sul progetto) può collegarvi un progetto: resta fuori chi sola legge.
				program := e.a.u("admin").do("POST", "/api/v1/programs", map[string]any{"title": demandRegressionName("Programma")}, http.StatusCreated)["id"].(string)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/program", body: map[string]any{"program": program},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/programs/"+program)}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/tranches", ok: "finance", deny: "pm", denyAt: forbidden, isoAt: notFound, isoWho: "finance",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				e.a.u("admin").do("PUT", "/api/v1/projects/settings", map[string]any{"budget_tranches": true}, http.StatusOK)
				project, _ := projectsRegressionProject(e.a)
				budgetApprovato(t, project)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/tranches", okAt: http.StatusCreated, body: map[string]any{"amount_cents": 400000, "note": "prima tranche"},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/projects/"+project+"/tranches")}
			},
		},
		{
			route: "PUT /api/v1/projects/{ref}/money/{year}", ok: "finance", deny: "pm", denyAt: forbidden, isoAt: notFound, isoWho: "finance",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				path, probe := projectsRegressionMoney(t, e.a)
				return demandRegressionTarget{path: path, probe: probe,
					body: map[string]any{"installments": []map[string]any{{"position": 1, "amount_cents": 1000}}}}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/money/{year}/release", ok: "finance", deny: "pm", denyAt: forbidden, isoAt: notFound, isoWho: "finance",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				path, probe := projectsRegressionMoney(t, e.a)
				return demandRegressionTarget{path: path + "/release", probe: probe, body: map[string]any{"position": 1}}
			},
		},
	}
}

// projectsRegressionMoney prepara un progetto con un budget approvato da ricevere in due rate; i periodi di sblocco
// valgono per tutta l'organizzazione, quindi a fine prova si tolgono.
func projectsRegressionMoney(t *testing.T, o *demandRegressionOrg) (string, func(t *testing.T) string) {
	t.Helper()
	project, _ := projectsRegressionProject(o)
	budgetApprovato(t, project)
	money := "/api/v1/projects/" + project + "/money"
	year := asObj(asList(o.u("finance").do("GET", money, nil, http.StatusOK)["years"])[0])["year_id"].(string)
	var start, end string
	if err := testDB.Owner.QueryRow(t.Context(), `select start_date::text, end_date::text from fiscal_years where id = $1`, year).Scan(&start, &end); err != nil {
		t.Fatal(err)
	}
	periods := func(list ...map[string]any) {
		o.u("finance").do("PUT", "/api/v1/budget/fiscal-years/"+year+"/release-periods", map[string]any{"periods": append([]map[string]any{}, list...)}, http.StatusOK)
	}
	periods(map[string]any{"starts_on": start, "ends_on": start}, map[string]any{"starts_on": end, "ends_on": end})
	t.Cleanup(func() { periods() })
	return money + "/" + year, projectsRegressionProbe(o, project, money)
}

func TestRegressionProjectsGovernanceAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, projectsRegressionGovernanceCases())
}

func TestRegressionProjectsGovernanceDenied(t *testing.T) {
	demandRegressionRunDenied(t, projectsRegressionGovernanceCases())
}

func TestRegressionProjectsGovernanceIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, projectsRegressionGovernanceCases())
}
