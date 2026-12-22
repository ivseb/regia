//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// Prove di regressione delle rotte che collegano il progetto ad altro: la richiesta da cui nasce, le epic
// dei work package agili, le tracce dagli impatti, la scheda di documentazione, la proposta importata da un
// documento e le simulazioni del piano.

var projectsRegressionTeamSeq int

// projectsRegressionTeamApp crea un team con la sua applicazione e restituisce gli identificativi.
func projectsRegressionTeamApp(e *demandRegressionEnv) (team, app string) {
	projectsRegressionTeamSeq++
	admin := e.a.u("admin")
	name, code := fmt.Sprintf("Team progetti %d", projectsRegressionTeamSeq), fmt.Sprintf("PRG%d", projectsRegressionTeamSeq)
	team = demandRegressionTeam(e.a, name, "dm")
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team\n" + code + ",Applicazione " + code + "," + name + "\n"}, http.StatusOK)
	for _, a := range admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := a.(map[string]any); m["code"] == code {
			app = m["id"].(string)
		}
	}
	return team, app
}

// projectsRegressionApprovedRequest crea una richiesta (con l'impatto sull'applicazione, se indicata) e la porta
// nella fase approvata con una scrittura diretta: l'approvazione vera farebbe nascere subito il progetto, mentre qui serve
// una richiesta approvata che un progetto non ha ancora. Restituisce chiave e identificativo.
func projectsRegressionApprovedRequest(t *testing.T, e *demandRegressionEnv, app string) (key, id string) {
	t.Helper()
	admin := e.a.u("admin")
	r := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": demandRegressionName("Richiesta approvata")}, http.StatusCreated)
	key, id = r["key"].(string), r["id"].(string)
	if app != "" {
		admin.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": app, "estimate_effort_days": 5}, http.StatusCreated)
	}
	if _, err := needDB(t).Owner.Exec(context.Background(), `update elements e set state_id = o.id from element_types t
		join options o on o.tenant_id = t.tenant_id and o.option_set_id = t.state_set_id and o.name = 'Pianificazione'
		where e.id = $1 and t.tenant_id = e.tenant_id and t.id = e.type_id`, id); err != nil {
		t.Fatal(err)
	}
	return key, id
}

// projectsRegressionWithRequest apre dal basso un progetto da una richiesta con un impatto e restituisce progetto,
// e work package nato dall'impatto.
func projectsRegressionWithRequest(t *testing.T, e *demandRegressionEnv) (project, pkg string) {
	t.Helper()
	_, app := projectsRegressionTeamApp(e)
	_, request := projectsRegressionApprovedRequest(t, e, app)
	got := e.a.u("admin").do("POST", "/api/v1/demand/requests/"+request+"/project", nil, http.StatusOK)
	project = got["project"].(map[string]any)["id"].(string)
	for _, it := range e.a.u("admin").do("GET", "/api/v1/projects/"+project+"/plan", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["impact"] != nil {
			pkg = m["id"].(string)
		}
	}
	if pkg == "" {
		t.Fatalf("nessun work package nato dall'impatto: %v", got)
	}
	return project, pkg
}

// projectsRegressionEpic crea un'epic senza genitore sulla board di un team nuovo.
func projectsRegressionEpic(e *demandRegressionEnv) string {
	team, _ := projectsRegressionTeamApp(e)
	admin := e.a.u("admin")
	space := admin.do("POST", "/api/v1/work/spaces", map[string]any{"team_id": team, "model": "scrum"}, http.StatusCreated)["key"].(string)
	return admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "epic", "title": demandRegressionName("Epic di prova")}, http.StatusCreated)["id"].(string)
}

func projectsRegressionLinkCases() []demandRegressionCase {
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	return []demandRegressionCase{
		{
			route: "POST /api/v1/demand/requests/{ref}/project", ok: "admin", deny: "viewer", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				_, request := projectsRegressionApprovedRequest(t, e, "")
				return demandRegressionTarget{path: "/api/v1/demand/requests/" + request + "/project",
					probe: demandRegressionElementProbe(e.a, request, "/api/v1/demand/requests/"+request+"/project", "/api/v1/projects")}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/requests", ok: "admin", deny: "pm", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, request := projectsRegressionApprovedRequest(t, e, "")
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/requests", body: map[string]any{"request": request},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/demand/requests/"+request+"/project")}
			},
		},
		{
			route: "DELETE /api/v1/projects/{ref}/requests/{request}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				// La prima richiesta collegata è l'origine e non si toglie: si stacca la seconda.
				var request string
				for range 2 {
					_, request = projectsRegressionApprovedRequest(t, e, "")
					e.a.u("admin").do("POST", "/api/v1/projects/"+project+"/requests", map[string]any{"request": request}, http.StatusOK)
				}
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/requests/" + request, okAt: http.StatusNoContent,
					probe: projectsRegressionProbe(e.a, project, "/api/v1/demand/requests/"+request+"/project")}
			},
		},
		{
			route: "PUT /api/v1/projects/{ref}/impact-links", ok: "admin", deny: "dm", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, pkg := projectsRegressionWithRequest(t, e)
				// Il legame d'origine non si tocca: si aggiunge l'impatto a un secondo work package.
				_, other := projectsRegressionItem(e.a, project, nil)
				impact := e.a.u("admin").do("GET", "/api/v1/projects/"+project+"/impact-links", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string)
				_ = pkg
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/impact-links", body: map[string]any{"package": other, "impact": impact},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/projects/"+project+"/impact-links")}
			},
		},
		{
			route: "POST /api/v1/plan-items/{id}/epic", ok: "admin", deny: "viewer", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				team, app := projectsRegressionTeamApp(e)
				_, item := projectsRegressionItem(e.a, project, map[string]any{"delivery_mode": "agile", "team_id": team, "application_id": app})
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item + "/epic", probe: projectsRegressionProbe(e.a, project, "/api/v1/plan-items/"+item)}
			},
		},
		{
			route: "POST /api/v1/plan-items/{id}/epics", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, project, map[string]any{"delivery_mode": "agile"})
				epic := projectsRegressionEpic(e)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item + "/epics", body: map[string]any{"epic": epic},
					probe: projectsRegressionProbe(e.a, project, "/api/v1/plan-items/"+item)}
			},
		},
		{
			route: "DELETE /api/v1/plan-items/{id}/epics/{epic}", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, project, map[string]any{"delivery_mode": "agile"})
				epic := projectsRegressionEpic(e)
				e.a.u("pm").do("POST", "/api/v1/plan-items/"+item+"/epics", map[string]any{"epic": epic}, http.StatusOK)
				return demandRegressionTarget{path: "/api/v1/plan-items/" + item + "/epics/" + epic, probe: projectsRegressionProbe(e.a, project, "/api/v1/plan-items/"+item)}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/documentation-sheet", ok: "admin", deny: "viewer", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				space := fmt.Sprintf("D%d", demandRegressionCounter)
				e.a.u("admin").do("POST", "/api/v1/kb/spaces", map[string]any{"key": space, "name": "Documentazione " + space}, http.StatusCreated)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/documentation-sheet", okAt: http.StatusCreated, body: map[string]any{"space": space},
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("admin"), "/api/v1/kb/spaces/"+space)
					}}
			},
		},
		{
			route: "POST /api/v1/projects/brief", ok: "dm", deny: "viewer", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				doc := map[string]any{"title": demandRegressionName("Progetto da documento"), "kind": "br", "summary": "Sintesi della proposta",
					"sources": []map[string]any{{"id": 1, "text": "Dettagli della richiesta"}}}
				_, request := projectsRegressionApprovedRequest(t, e, "")
				return demandRegressionTarget{path: "/api/v1/projects/brief",
					body:    map[string]any{"tenant": e.a.tenantID, "mode": "save", "document": doc},
					isoBody: map[string]any{"tenant": e.b.tenantID, "mode": "save", "request_id": request, "document": doc},
					probe:   func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), "/api/v1/projects") }}
			},
		},
		{
			route: "POST /api/v1/projects/{ref}/plan/scenario", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				project, _ := projectsRegressionProject(e.a)
				_, item := projectsRegressionItem(e.a, project, nil)
				scenario := map[string]any{"move": item, "days": 5}
				preview := e.a.u("admin").do("POST", "/api/v1/projects/"+project+"/plan/scenario", map[string]any{"scenario": scenario}, http.StatusOK)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/plan/scenario",
					body:  map[string]any{"scenario": scenario, "confirm": preview["fingerprint"]},
					probe: projectsRegressionProbe(e.a, project)}
			},
		},
		{
			// La proposta non scrive sul progetto: passa dal fornitore AI e restituisce soltanto lo schema suggerito.
			route: "POST /api/v1/projects/{ref}/plan/suggest", ok: "pm", deny: "dm", denyAt: forbidden, isoAt: notFound, isoWho: "admin",
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				demandRegressionEnableAI(t, e.a)
				project, _ := projectsRegressionProject(e.a)
				return demandRegressionTarget{path: "/api/v1/projects/" + project + "/plan/suggest", noEffect: true,
					body:  map[string]any{"goal": "Allestire il canale", "consent": true, "scenario": map[string]any{"from": "2027-03-01"}},
					probe: projectsRegressionProbe(e.a, project)}
			},
		},
	}
}

func TestRegressionProjectsLinksAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, projectsRegressionLinkCases())
}

func TestRegressionProjectsLinksDenied(t *testing.T) {
	demandRegressionRunDenied(t, projectsRegressionLinkCases())
}

func TestRegressionProjectsLinksIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, projectsRegressionLinkCases())
}
