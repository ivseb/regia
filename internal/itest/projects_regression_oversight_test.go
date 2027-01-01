//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"
)

const oversightPath = "/api/v1/projects/oversight"

// projectsRegressionOversightCases sono le rotte che scrivono del governo dei progetti. Non nominano una risorsa nel
// percorso: chi governa un'altra organizzazione non trova la voce, oppure fa il punto sui progetti suoi.
func projectsRegressionOversightCases() []demandRegressionCase {
	forbidden, notFound := http.StatusForbidden, http.StatusNotFound
	probe := func(e *demandRegressionEnv) func(t *testing.T) string {
		return func(t *testing.T) string { return demandRegressionSnapshot(t, e.a.u("admin"), oversightPath) }
	}
	return []demandRegressionCase{
		{
			route: "POST /api/v1/projects/oversight/point", ok: "pf", deny: "pm", denyAt: forbidden, isoAt: http.StatusNoContent,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				projectsRegressionProject(e.a)
				return demandRegressionTarget{path: oversightPath + "/point", okAt: http.StatusNoContent, probe: probe(e)}
			},
		},
		{
			route: "POST /api/v1/projects/oversight/read", ok: "pf", deny: "pm", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				return demandRegressionTarget{path: oversightPath + "/read", okAt: http.StatusNoContent, probe: probe(e),
					body: map[string]any{"kind": "passage", "id": projectsRegressionSkipped(t, e.a)}}
			},
		},
		{
			route: "POST /api/v1/projects/oversight/remind", ok: "pf", deny: "pm", denyAt: forbidden, isoAt: notFound,
			setup: func(t *testing.T, e *demandRegressionEnv) demandRegressionTarget {
				return demandRegressionTarget{path: oversightPath + "/remind", okAt: http.StatusNoContent, probe: probe(e),
					body: map[string]any{"kind": "passage", "id": projectsRegressionLate(t, e.a)}}
			},
		},
	}
}

// projectsRegressionSkipped manda avanti un progetto senza budget, che è un avviso e non un blocco, e dà il passaggio saltato.
func projectsRegressionSkipped(t *testing.T, o *demandRegressionOrg) string {
	t.Helper()
	project, _ := projectsRegressionProject(o)
	o.u("admin").do("POST", "/api/v1/elements/"+project+"/transitions", map[string]any{"to": "In esecuzione", "comment": "scade per legge"}, http.StatusOK)
	for _, x := range asList(o.u("pf").do("GET", oversightPath, nil, http.StatusOK)["skips"]) {
		if k := asObj(x); k["project_id"] == project {
			return k["id"].(string)
		}
	}
	t.Fatal("il passaggio senza budget non risulta saltato")
	return ""
}

// projectsRegressionLate dà un progetto rimasto nella sua fase più del massimo previsto dal processo.
func projectsRegressionLate(t *testing.T, o *demandRegressionOrg) string {
	t.Helper()
	admin := o.u("admin")
	def := asObj(admin.do("GET", "/api/v1/processes/project_standard", nil, http.StatusOK)["current"])
	for _, ph := range asList(def["phases"]) {
		if p := asObj(ph); !slices.Contains([]any{"done", "cancelled"}, p["category"]) {
			p["max_days"] = 2
		}
	}
	admin.do("PUT", "/api/v1/processes/project_standard/draft", map[string]any{"definition": def}, http.StatusOK)
	admin.do("POST", "/api/v1/processes/project_standard/publish", map[string]any{"notes": ""}, http.StatusOK)
	project, _ := projectsRegressionProject(o)
	if _, err := needDB(t).Owner.Exec(t.Context(), `update elements set created_at = created_at - interval '30 days' where id = $1`, project); err != nil {
		t.Fatal(err)
	}
	return project
}

func TestRegressionProjectsOversightAllowed(t *testing.T) {
	demandRegressionRunAllowed(t, projectsRegressionOversightCases())
}

func TestRegressionProjectsOversightDenied(t *testing.T) {
	demandRegressionRunDenied(t, projectsRegressionOversightCases())
}

func TestRegressionProjectsOversightIsolated(t *testing.T) {
	demandRegressionRunIsolated(t, projectsRegressionOversightCases())
}
