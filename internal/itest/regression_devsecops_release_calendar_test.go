//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

func dsoReleaseRegressionBlackouts(o *dsoReleaseRegressionOrg) string {
	return jsonString(o.dso.do("GET", "/api/v1/change-blackouts", nil, http.StatusOK)["items"])
}

// dsoReleaseRegressionBlackout crea un blocco condiviso come responsabile DevSecOps e ne restituisce l'identificativo.
func dsoReleaseRegressionBlackout(o *dsoReleaseRegressionOrg, label string) string {
	return o.dso.do("POST", "/api/v1/change-blackouts", map[string]any{"from": "2026-12-24", "to": "2026-12-26", "label": label}, http.StatusCreated)["id"].(string)
}

func dsoReleaseRegressionCalendarCases() []dsoReleaseRegressionCase {
	tables := []string{"change_blackouts"}
	return []dsoReleaseRegressionCase{
		{route: "POST /api/v1/change-blackouts", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			label := "Chiusura contabile " + o.version()
			return dsoReleaseRegressionCall{method: "POST", path: "/api/v1/change-blackouts", body: map[string]any{"from": "2026-12-24", "to": "2026-12-26", "label": label},
				allowed: o.dso, denied: o.rm, foreign: e.b.dso, wantOK: http.StatusCreated, wantDenied: http.StatusForbidden, wantForeign: http.StatusCreated,
				tables: tables, foreignOwnOrg: true,
				observe: func() string { return dsoReleaseRegressionBlackouts(o) },
				effect: func(t *testing.T, r rawResp) {
					if l := dsoReleaseRegressionBlackouts(o); !strings.Contains(l, label) {
						t.Fatalf("blocco non nell'elenco: %s", l)
					}
				}}
		}},
		{route: "PUT /api/v1/change-blackouts/{id}", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			id := dsoReleaseRegressionBlackout(o, "Ponte natalizio")
			return dsoReleaseRegressionCall{method: "PUT", path: "/api/v1/change-blackouts/" + id, body: map[string]any{"from": "2026-12-27", "to": "2026-12-28", "label": "Inventario"},
				allowed: o.dso, denied: o.rm, foreign: e.b.dso, wantOK: http.StatusOK, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: tables, noLeak: []string{id},
				observe: func() string { return dsoReleaseRegressionBlackouts(o) },
				effect: func(t *testing.T, r rawResp) {
					if l := dsoReleaseRegressionBlackouts(o); !strings.Contains(l, "Inventario") || strings.Contains(l, "Ponte natalizio") {
						t.Fatalf("blocco non modificato: %s", l)
					}
				}}
		}},
		{route: "DELETE /api/v1/change-blackouts/{id}", prepare: func(e *dsoReleaseRegressionEnv) dsoReleaseRegressionCall {
			o := e.a
			id := dsoReleaseRegressionBlackout(o, "Ponte natalizio")
			return dsoReleaseRegressionCall{method: "DELETE", path: "/api/v1/change-blackouts/" + id,
				allowed: o.dso, denied: o.rm, foreign: e.b.dso, wantOK: http.StatusNoContent, wantDenied: http.StatusForbidden, wantForeign: http.StatusNotFound,
				tables: tables, noLeak: []string{id},
				observe: func() string { return dsoReleaseRegressionBlackouts(o) },
				effect: func(t *testing.T, r rawResp) {
					if l := dsoReleaseRegressionBlackouts(o); strings.Contains(l, id) {
						t.Fatalf("blocco ancora nell'elenco: %s", l)
					}
				}}
		}},
	}
}
