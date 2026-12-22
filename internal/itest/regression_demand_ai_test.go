//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"regia/internal/ai"
	"regia/internal/devtools/fakeai"
)

// Prove di regressione delle rotte AI della richiesta: la proposta e la decisione sugli impatti
// (solo per chi può creare gli impatti della richiesta) e la prova all'indietro, riservata a chi
// amministra l'organizzazione.

var (
	demandRegressionAIReady    = map[string]bool{}
	demandRegressionAIProvider = map[string]any{} // fornitore finto per organizzazione
)

// demandRegressionEnableAI accende l'AI con il fornitore finto nell'organizzazione e le dà un catalogo con una sola applicazione.
func demandRegressionEnableAI(t *testing.T, o *demandRegressionOrg) {
	t.Helper()
	if demandRegressionAIReady[o.tenantID] {
		return
	}
	admin := o.u("admin")
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}}, http.StatusOK)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{
		"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\nCRM;Anagrafica clienti CRM;media;no;personali;Dati;\n"}, http.StatusOK)
	demandRegressionAIProvider[o.tenantID] = fake["id"]
	demandRegressionAIReady[o.tenantID] = true
}

// demandRegressionAIRequest apre una richiesta il cui testo cita l'applicazione del catalogo.
func demandRegressionAIRequest(t *testing.T, e *demandRegressionEnv) string {
	t.Helper()
	demandRegressionEnableAI(t, e.a)
	demandRegressionEnableAI(t, e.b)
	r := e.a.u("dm").do("POST", "/api/v1/demand/requests", map[string]any{"title": demandRegressionName("Rifare l'anagrafica"),
		"description": "Serve aggiornare l'anagrafica dei clienti."}, http.StatusCreated)
	return r["id"].(string)
}

func demandRegressionAICases() []demandRegressionCase {
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	return []demandRegressionCase{
		{
			route: "POST /api/v1/ai/backtest/impacts", ok: "admin", deny: "dm", denyAt: forbidden, isoAt: http.StatusOK,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				demandRegressionEnableAI(t, e.a)
				demandRegressionEnableAI(t, e.b)
				demandRegressionAIRequest(t, e)
				return demandRegressionTarget{
					path: "/api/v1/ai/backtest/impacts", body: map[string]any{"limit": 5}, noEffect: true,
					probe: func(t *testing.T) string {
						return fmt.Sprint(demandRegressionCount(t, `select count(*) from impact_ai_proposals where tenant_id = $1`, e.a.tenantID))
					},
					check: func(t *testing.T, r rawResp) {
						if _, ok := demandRegressionJSON(r.body)["requests"]; !ok {
							t.Errorf("la prova all'indietro non riporta le richieste misurate: %s", r.body)
						}
					},
				}
			},
		},
		{
			route: "POST /api/v1/demand/requests/{ref}/ai-impacts", ok: "dm", deny: "viewer", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key := demandRegressionAIRequest(t, e)
				return demandRegressionTarget{
					path: "/api/v1/demand/requests/" + key + "/ai-impacts",
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("dm"), "/api/v1/demand/requests/"+key+"/ai-impacts") +
							fmt.Sprint(demandRegressionCount(t, `select count(*) from ai_calls where tenant_id = $1`, e.a.tenantID))
					},
				}
			},
		},
		{
			route: "POST /api/v1/demand/requests/{ref}/ai-impacts/decide", ok: "dm", deny: "viewer", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key := demandRegressionAIRequest(t, e)
				base := "/api/v1/demand/requests/" + key + "/ai-impacts"
				props := e.a.u("dm").do("POST", base, nil, http.StatusOK)["proposals"].([]any)
				if len(props) == 0 {
					t.Fatalf("nessuna proposta da decidere per %s", key)
				}
				return demandRegressionTarget{
					path: base + "/decide", body: map[string]any{"discard": []string{props[0].(map[string]any)["id"].(string)}},
					probe: func(t *testing.T) string {
						return demandRegressionSnapshot(t, e.a.u("dm"), base)
					},
				}
			},
		},
		{
			route: "POST /api/v1/demand/requests/{ref}/ai-intake/risk", ok: "dm", deny: "requester", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				key := demandRegressionIntake(t, e)
				return demandRegressionTarget{
					path: "/api/v1/demand/requests/" + key + "/ai-intake/risk", body: map[string]any{"accept": true},
					probe: demandRegressionElementProbe(e.a, key, "/api/v1/demand/requests/"+key+"/ai-intake"),
				}
			},
		},
	}
}

// demandRegressionIntake porta una richiesta del portale al punto in cui l'analisi all'invio ha proposto la
// categoria di rischio. Accende l'analisi all'invio nell'organizzazione: va usata per ultima nella tabella,
// perché da lì ogni richiesta nuova avvia una chiamata in background.
func demandRegressionIntake(t *testing.T, e *demandRegressionEnv) string {
	t.Helper()
	o := e.a
	demandRegressionEnableAI(t, o)
	admin := o.u("admin")
	if !demandRegressionAIReady[o.tenantID+"/intake"] {
		fake := demandRegressionAIProvider[o.tenantID]
		admin.do("POST", "/api/v1/fields", map[string]any{"key": ai.RiskCategoryField, "name": "Categoria di rischio", "data_type": "enum",
			"options": []map[string]any{{"name": "Sicurezza informatica"}, {"name": "Continuità operativa"}}}, http.StatusCreated)
		admin.do("PUT", "/api/v1/fields/"+ai.RiskCategoryField+"/types/business_request", map[string]any{}, http.StatusOK)
		admin.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "submit_analysis": true,
			"fast": map[string]any{"provider_id": fake, "model": fakeai.ModelFast},
			"deep": map[string]any{"provider_id": fake, "model": fakeai.ModelDeep}}, http.StatusOK)
		demandRegressionAIReady[o.tenantID+"/intake"] = true
	}
	dr := o.u("requester").do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": demandRegressionName("Pagamenti più sicuri"),
		"data": map[string]any{"description": "Vogliamo alzare la sicurezza informatica del modulo pagamenti contro le frodi."}}, http.StatusCreated)
	el := o.u("requester").do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
	key, id := el["key"].(string), el["id"].(string)
	for deadline := time.Now().Add(15 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		a, _ := o.u("dm").do("GET", "/api/v1/demand/requests/"+key+"/ai-intake", nil, http.StatusOK)["analysis"].(map[string]any)
		if a != nil && a["state"] == "done" {
			return id
		}
		if time.Now().After(deadline) {
			t.Fatalf("analisi all'invio di %s non finita: %v", key, a)
		}
	}
}

func TestRegressionDemandAIAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, demandRegressionAICases())
}

func TestRegressionDemandAIDenied(t *testing.T) {
	demandRegressionRunDenied(t, demandRegressionAICases())
}

func TestRegressionDemandAIIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, demandRegressionAICases())
}
