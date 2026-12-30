//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// demandRegressionCited apre una richiesta che cita un'applicazione nuova e restituisce l'indirizzo della voce e
// quello dell'analisi della richiesta.
func demandRegressionCited(t *testing.T, e *demandRegressionEnv, title string) (one, analysis string) {
	t.Helper()
	_, id := demandRegressionNewRequest(e.a, "dm", demandRegressionName(title))
	var cited string
	if err := testDB.Owner.QueryRow(context.Background(), `insert into request_applications (tenant_id, request_id, name, effect, note)
		values ($1, $2, 'App per i clienti', 'new', 'Si costruisce da zero') returning id::text`, e.a.tenantID, id).Scan(&cited); err != nil {
		t.Fatal(err)
	}
	return "/api/v1/demand/cited-applications/" + cited, "/api/v1/demand/requests/" + id + "/analysis"
}

// demandRegressionCitedCases sono le rotte delle applicazioni citate e della sintesi delle modifiche.
func demandRegressionCitedCases() []demandRegressionCase {
	changes := func(route string, body any) demandRegressionCase {
		return demandRegressionCase{
			route: route, ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				base := "/api/v1/demand/requests/" + demandRegressionAIRequest(t, e) + "/ai-impacts"
				props := e.a.u("dm").do("POST", base, nil, http.StatusOK)["proposals"].([]any)
				if len(props) == 0 {
					t.Fatal("nessuna proposta")
				}
				return demandRegressionTarget{path: base + "/" + props[0].(map[string]any)["id"].(string) + "/changes", body: body, noEffect: body == nil,
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("dm"), base) }}
			},
		}
	}
	return []demandRegressionCase{
		{
			route: "PATCH /api/v1/demand/cited-applications/{id}", ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				one, analysis := demandRegressionCited(t, e, "Collegare un'applicazione citata")
				app := e.a.u("admin").do("POST", "/api/v1/architecture/applications", map[string]any{"name": demandRegressionName("App clienti")}, http.StatusCreated)
				return demandRegressionTarget{path: one, body: map[string]any{"application_id": app["id"]}, okAt: http.StatusNoContent,
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), analysis) }}
			},
		},
		{
			route: "DELETE /api/v1/demand/cited-applications/{id}", ok: "dm", deny: "viewer", denyAt: http.StatusForbidden, isoAt: http.StatusNotFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				one, analysis := demandRegressionCited(t, e, "Togliere un'applicazione citata")
				return demandRegressionTarget{path: one, okAt: http.StatusNoContent,
					probe: func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), analysis) }}
			},
		},
		changes("PUT /api/v1/demand/requests/{ref}/ai-impacts/{id}/changes", map[string]any{"changes": "- Mostrare le pratiche anche nell'app"}),
		// La richiesta di prova non ha requisiti: il modello risponde con un elenco vuoto e la proposta resta com'era.
		changes("POST /api/v1/demand/requests/{ref}/ai-impacts/{id}/changes", nil),
	}
}

// TestRegressionDemandCitedAppsAllowed: chi può scrive davvero.
func TestRegressionDemandCitedAppsAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, demandRegressionCitedCases())
}

// TestRegressionDemandCitedAppsDenied: chi non può riceve il rifiuto e i dati restano com'erano.
func TestRegressionDemandCitedAppsDenied(t *testing.T) {
	demandRegressionRunDenied(t, demandRegressionCitedCases())
}

// TestRegressionDemandCitedAppsIsolated: chi sta in un'altra organizzazione non tocca niente.
func TestRegressionDemandCitedAppsIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, demandRegressionCitedCases())
}
