//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
)

// Prove di regressione delle rotte che scrivono sulla richiesta: creazione e modifica, controllo del
// budget, percorso e correzione di fase, proposte di processo, solleciti delle stime e procedura
// «Coinvolgi un team».

const demandRegressionProcess = "/api/v1/processes/demand_standard"

var demandRegressionCounter int

func demandRegressionName(prefix string) string {
	demandRegressionCounter++
	return fmt.Sprintf("%s %d", prefix, demandRegressionCounter)
}

// demandRegressionNewRequest apre una richiesta come la persona indicata e restituisce chiave e identificativo.
func demandRegressionNewRequest(o *demandRegressionOrg, who, title string) (key, id string) {
	r := o.u(who).do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
	return r["key"].(string), r["id"].(string)
}

func demandRegressionMove(o *demandRegressionOrg, who, id string, to ...string) {
	for _, s := range to {
		o.u(who).do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": s, "comment": "passaggio della prova"}, http.StatusOK)
	}
}

// demandRegressionPublish pubblica una nuova versione del processo delle richieste dopo aver
// applicato la modifica indicata, come fa l'editor dei processi.
func demandRegressionPublish(o *demandRegressionOrg, change func(def map[string]any)) {
	admin := o.u("admin")
	def := admin.do("GET", demandRegressionProcess, nil, http.StatusOK)["current"].(map[string]any)
	change(def)
	admin.do("PUT", demandRegressionProcess+"/draft", map[string]any{"definition": def, "notes": "prova"}, http.StatusOK)
	admin.do("POST", demandRegressionProcess+"/publish", map[string]any{"notes": "prova"}, http.StatusOK)
}

// demandRegressionTransitionsFrom applica f alle transizioni che partono dalla fase indicata.
func demandRegressionTransitionsFrom(def map[string]any, phase string, f func(tr map[string]any)) (kept []any) {
	for _, x := range def["transitions"].([]any) {
		tr := x.(map[string]any)
		from := false
		for _, p := range tr["from"].([]any) {
			from = from || p == phase
		}
		if from {
			f(tr)
		}
		kept = append(kept, tr)
	}
	return kept
}

func demandRegressionElementProbe(o *demandRegressionOrg, key string, extra ...string) func(t *testing.T) string {
	paths := append([]string{"/api/v1/elements/" + key}, extra...)
	return func(t *testing.T) string { return demandRegressionSnapshot(t, o.u("admin"), paths...) }
}

// demandRegressionTeam crea un team con il referente indicato e restituisce l'identificativo.
func demandRegressionTeam(o *demandRegressionOrg, name, lead string) string {
	body := map[string]any{"name": name}
	if lead != "" {
		body["lead_id"] = o.u(lead).member
	}
	return o.u("admin").do("POST", "/api/v1/teams", body, http.StatusCreated)["id"].(string)
}

func demandRegressionRequestCases() []demandRegressionCase {
	return []demandRegressionCase{
		{
			route: "POST /api/v1/demand/requests", ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusUnprocessableEntity,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				return demandRegressionTarget{
					path: "/api/v1/demand/requests", okAt: http.StatusCreated,
					body: map[string]any{"title": demandRegressionName("Nuova richiesta")},
					// L'altra organizzazione cita il sponsor di questa: la persona non esiste per lei.
					isoBody: map[string]any{"title": demandRegressionName("Richiesta straniera"), "sponsor_id": e.a.u("admin").member},
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("admin"), "/api/v1/elements?q=tipo:business_request")
					},
				}
			},
		},
		{
			route: "PATCH /api/v1/demand/requests/{id}", ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key, id := demandRegressionNewRequest(e.a, "dm", demandRegressionName("Da modificare"))
				return demandRegressionTarget{
					path: "/api/v1/demand/requests/" + id, okAt: http.StatusNoContent,
					body:  map[string]any{"estimate_effort_days": 12},
					probe: demandRegressionElementProbe(e.a, key),
				}
			},
		},
		{
			route: "POST /api/v1/elements/{ref}/budget-check", ok: "pa", deny: "dm", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key, id := demandRegressionNewRequest(e.a, "dm", demandRegressionName("Controllo del budget"))
				// Il processo è condiviso: si riporta il controllo al modo rigido, così il cambio a «soft» è sempre un effetto.
				e.a.u("admin").do("POST", "/api/v1/elements/"+key+"/budget-check", map[string]any{"mode": "strict"}, http.StatusOK)
				return demandRegressionTarget{
					path: "/api/v1/elements/" + id + "/budget-check", body: map[string]any{"mode": "soft"},
					probe: demandRegressionElementProbe(e.a, key, "/api/v1/elements/"+key+"/summary", demandRegressionProcess),
				}
			},
		},
		{
			route: "POST /api/v1/elements/{ref}/correct-phase", ok: "pa", deny: "requester", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key, id := demandRegressionNewRequest(e.a, "requester", demandRegressionName("Ritirata per errore"))
				demandRegressionMove(e.a, "requester", id, "Inviata", "Ritirata")
				return demandRegressionTarget{
					path: "/api/v1/elements/" + id + "/correct-phase", body: map[string]any{"to": "Inviata", "reason": "ritirata per errore"},
					probe: demandRegressionElementProbe(e.a, key),
				}
			},
		},
		{
			route: "POST /api/v1/elements/{ref}/resume/enable", ok: "pa", deny: "dm", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				// Un processo di prima: dalla fase «Ritirata» non si esce.
				demandRegressionPublish(e.a, func(def map[string]any) {
					var kept []any
					for _, x := range def["transitions"].([]any) {
						from := false
						for _, p := range x.(map[string]any)["from"].([]any) {
							from = from || p == "Ritirata"
						}
						if !from {
							kept = append(kept, x)
						}
					}
					def["transitions"] = kept
				})
				key, id := demandRegressionNewRequest(e.a, "requester", demandRegressionName("Ritirata senza uscita"))
				demandRegressionMove(e.a, "requester", id, "Ritirata")
				return demandRegressionTarget{
					path:  "/api/v1/elements/" + id + "/resume/enable",
					probe: demandRegressionElementProbe(e.a, key, "/api/v1/elements/"+key+"/path", demandRegressionProcess),
				}
			},
		},
		{
			route: "POST /api/v1/elements/{ref}/process-proposals/{key}", ok: "pa", deny: "dm", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				// Il processo di prima: «Riprendi» dalla fase sospesa porta in Triage invece di tornare dov'era.
				demandRegressionPublish(e.a, func(def map[string]any) {
					demandRegressionTransitionsFrom(def, "Sospesa", func(tr map[string]any) {
						delete(tr, "back")
						tr["label"] = "Riprendi"
						tr["roles"] = []string{"demand_manager"}
					})
				})
				key, id := demandRegressionNewRequest(e.a, "requester", demandRegressionName("Sospesa sul processo di prima"))
				demandRegressionMove(e.a, "requester", id, "Inviata")
				demandRegressionMove(e.a, "dm", id, "Triage", "Valutazione", "Sospesa")
				return demandRegressionTarget{
					path:  "/api/v1/elements/" + id + "/process-proposals/resume_where_left",
					probe: demandRegressionElementProbe(e.a, key, "/api/v1/elements/"+key+"/process-proposals", demandRegressionProcess),
				}
			},
		},
		{
			route: "POST /api/v1/elements/{ref}/estimates-awaited/{impact}/nudge", ok: "dm", deny: "editor", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				admin := e.a.u("admin")
				team, code := demandRegressionName("Team stime"), fmt.Sprintf("NDG%d", demandRegressionCounter)
				demandRegressionTeam(e.a, team, "editor")
				admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team\n" + code + ",Applicazione " + code + "," + team + "\n"}, http.StatusOK)
				var appID string
				for _, a := range admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
					if m := a.(map[string]any); m["code"] == code {
						appID = m["id"].(string)
					}
				}
				key, id := demandRegressionNewRequest(e.a, "dm", demandRegressionName("Stima attesa"))
				admin.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": appID}, http.StatusCreated)
				awaited := admin.do("GET", "/api/v1/elements/"+key+"/estimates-awaited", nil, http.StatusOK)["items"].([]any)
				if len(awaited) != 1 {
					t.Fatalf("stime attese: %v", awaited)
				}
				return demandRegressionTarget{
					path: "/api/v1/elements/" + id + "/estimates-awaited/" + awaited[0].(map[string]any)["key"].(string) + "/nudge",
					probe: func(t *testing.T) string {
						return fmt.Sprint(demandRegressionCount(t, `select count(*) from notifications where tenant_id = $1 and member_id = $2`, e.a.tenantID, e.a.u("editor").member))
					},
				}
			},
		},
		{
			route: "POST /api/v1/involve/preview", ok: "pa", deny: "dm", denyAt: http.StatusForbidden, isoAt: http.StatusUnprocessableEntity,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				team := demandRegressionTeam(e.a, demandRegressionName("Team coinvolto"), "")
				return demandRegressionTarget{
					path:     "/api/v1/involve/preview",
					body:     map[string]any{"team_id": team, "process": "demand_standard", "phase": "Valutazione", "work": true},
					noEffect: true,
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("admin"), demandRegressionProcess, "/api/v1/review-config")
					},
					check: func(t *testing.T, r rawResp) {
						if demandRegressionJSON(r.body)["applied"] != false {
							t.Errorf("l'anteprima dice di aver scritto: %s", r.body)
						}
					},
				}
			},
		},
		{
			route: "POST /api/v1/involve", ok: "pa", deny: "dm", denyAt: http.StatusForbidden, isoAt: http.StatusUnprocessableEntity,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				team := demandRegressionTeam(e.a, demandRegressionName("Team coinvolto"), "")
				return demandRegressionTarget{
					path: "/api/v1/involve",
					body: map[string]any{"team_id": team, "process": "demand_standard", "phase": "Valutazione", "work": true},
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("admin"), demandRegressionProcess, "/api/v1/review-config")
					},
				}
			},
		},
	}
}

func TestRegressionDemandRequestsAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, demandRegressionRequestCases())
}

func TestRegressionDemandRequestsDenied(t *testing.T) {
	demandRegressionRunDenied(t, demandRegressionRequestCases())
}

func TestRegressionDemandRequestsIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, demandRegressionRequestCases())
}
