//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// demandRegressionQuestion apre una richiesta con una domanda e restituisce gli indirizzi della domanda e dell'elenco.
func demandRegressionQuestion(o *demandRegressionOrg, title string) (one, list string) {
	_, id := demandRegressionNewRequest(o, "dm", demandRegressionName(title))
	list = "/api/v1/demand/requests/" + id + "/questions"
	o.u("dm").do("POST", list, map[string]any{"question": "Chi la segue?"}, http.StatusNoContent)
	return "/api/v1/demand/questions/" + o.u("dm").do("GET", list, nil, http.StatusOK)["items"].([]any)[0].(map[string]any)["id"].(string), list
}

var estimateProposal = map[string]any{"high_cents": 900_000, "reason": "Manca il servizio nuovo"}

// demandRegressionQuestionCases sono le rotte delle domande aperte e della verifica della stima.
func demandRegressionQuestionCases() []demandRegressionCase {
	onQuestion := func(route, suffix string, body any) demandRegressionCase {
		return demandRegressionCase{
			route: route, ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				one, list := demandRegressionQuestion(e.a, route)
				return demandRegressionTarget{path: one + suffix, body: body, okAt: http.StatusNoContent,
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), list) }}
			},
		}
	}
	onProposal := func(route, suffix, ok string, body any) demandRegressionCase {
		return demandRegressionCase{
			route: route, ok: ok, deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key, id := demandRegressionNewRequest(e.a, "dm", demandRegressionName("Stima che non torna"))
				e.a.u("dm").do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_high_cents": 500_000}, http.StatusNoContent)
				e.a.u("admin").do("PUT", "/api/v1/elements/"+id+"/stakeholders/it_contact", map[string]any{"member_id": e.a.u("editor").member}, http.StatusOK)
				path := "/api/v1/demand/requests/" + id + "/estimate-proposal"
				if suffix != "" || body == nil {
					e.a.u("editor").do("PUT", path, estimateProposal, http.StatusNoContent)
				}
				return demandRegressionTarget{path: path + suffix, okAt: http.StatusNoContent, body: body,
					probe: demandRegressionElementProbe(e.a, key, "/api/v1/elements/"+key+"/summary")}
			},
		}
	}
	return []demandRegressionCase{
		onProposal("PUT /api/v1/demand/requests/{ref}/estimate-proposal", "", "editor", estimateProposal),
		onProposal("DELETE /api/v1/demand/requests/{ref}/estimate-proposal", "", "editor", nil),
		onProposal("PUT /api/v1/demand/requests/{ref}/estimate-proposal/answer", "/answer", "dm", map[string]any{"accept": true, "high_cents": 900_000}),
		{
			route: "POST /api/v1/demand/requests/{ref}/questions", ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				_, list := demandRegressionQuestion(e.a, "Una domanda in più")
				return demandRegressionTarget{path: list, body: map[string]any{"question": "Quando serve?"}, okAt: http.StatusNoContent,
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), list) }}
			},
		},
		onQuestion("PATCH /api/v1/demand/questions/{id}", "", map[string]any{"question": "Chi la segue ogni giorno?"}),
		onQuestion("PUT /api/v1/demand/questions/{id}/answer", "/answer", map[string]any{"answer": "Gli acquisti"}),
		onQuestion("DELETE /api/v1/demand/questions/{id}", "", nil),
		{
			// Le motivazioni sono dell'organizzazione: chi è di un'altra scrive le sue e non tocca queste.
			route: "PUT /api/v1/demand/drivers", ok: "admin", deny: "dm", denyAt: http.StatusForbidden, isoAt: http.StatusOK,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				const path = "/api/v1/demand/drivers"
				e.a.u("admin").do("PUT", path, map[string]any{"items": []any{map[string]any{"key": "risk"}}}, http.StatusOK)
				return demandRegressionTarget{path: path, body: map[string]any{"items": []any{map[string]any{"key": "risk", "name": "Sicurezza"}}},
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), path) }}
			},
		},
		{
			route: "PUT /api/v1/demand/requests/{ref}/estimate-check", ok: "dm", deny: "editor", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key, id := demandRegressionNewRequest(e.a, "dm", demandRegressionName("Stima da verificare"))
				e.a.u("dm").do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_high_cents": 500_000}, http.StatusNoContent)
				e.a.u("admin").do("PUT", "/api/v1/elements/"+id+"/stakeholders/it_contact", map[string]any{"member_id": e.a.u("dm").member}, http.StatusOK)
				return demandRegressionTarget{path: "/api/v1/demand/requests/" + id + "/estimate-check", okAt: http.StatusNoContent,
					body:  map[string]any{"verified": true, "high_cents": 500_000},
					probe: demandRegressionElementProbe(e.a, key, "/api/v1/elements/"+key+"/summary")}
			},
		},
	}
}

// TestRegressionDemandQuestionsAllowed: chi può scrive davvero.
func TestRegressionDemandQuestionsAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, demandRegressionQuestionCases())
}

// TestRegressionDemandQuestionsDenied: chi non può riceve il rifiuto e i dati restano com'erano.
func TestRegressionDemandQuestionsDenied(t *testing.T) {
	demandRegressionRunDenied(t, demandRegressionQuestionCases())
}

// TestRegressionDemandQuestionsIsolated: chi sta in un'altra organizzazione non tocca niente.
func TestRegressionDemandQuestionsIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, demandRegressionQuestionCases())
}
